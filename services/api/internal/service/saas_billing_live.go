package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
)

const stripeSignatureWindow = 5 * time.Minute

type stripeEvent struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Data struct {
		Object map[string]any `json:"object"`
	} `json:"data"`
}

func (o *Organizations) StripeConfigured() bool {
	return o.StripeSecretKey != "" && o.StripeWebhookSecret != ""
}

func (o *Organizations) CreateCheckout(
	ctx context.Context, identifier, userID, plan string,
) (string, error) {
	org, role, err := o.Get(ctx, identifier, userID)
	if err != nil {
		return "", err
	}
	if role != "owner" && role != "billing" {
		return "", apperr.Forbidden("forbidden", "只有组织所有者和财务可以发起订阅。")
	}
	plan = strings.ToLower(strings.TrimSpace(plan))
	price := ""
	switch plan {
	case "team":
		price = o.PriceTeam
	case "enterprise":
		price = o.PriceEnterprise
	default:
		return "", apperr.Validation(map[string]string{"plan": "plan 只能是 team 或 enterprise。"})
	}
	if o.StripeSecretKey == "" || price == "" {
		return "", apperr.New(503, "billing_not_configured", "Stripe 结账未配置。")
	}
	form := url.Values{}
	form.Set("mode", "subscription")
	form.Set("line_items[0][price]", price)
	form.Set("line_items[0][quantity]", "1")
	form.Set("client_reference_id", org.ID)
	form.Set("metadata[org_id]", org.ID)
	form.Set("metadata[plan]", plan)
	form.Set("subscription_data[metadata][org_id]", org.ID)
	form.Set("subscription_data[metadata][plan]", plan)
	form.Set("success_url", o.WebOrigin+"/orgs/"+org.Slug+"/billing?checkout=success")
	form.Set("cancel_url", o.WebOrigin+"/orgs/"+org.Slug+"/billing?checkout=cancelled")
	base := strings.TrimRight(o.StripeAPIBase, "/")
	if base == "" {
		base = "https://api.stripe.com"
	}
	req, err := http.NewRequestWithContext(
		ctx, http.MethodPost, base+"/v1/checkout/sessions",
		strings.NewReader(form.Encode()),
	)
	if err != nil {
		return "", apperr.Internal()
	}
	req.Header.Set("Authorization", "Bearer "+o.StripeSecretKey)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := o.Client.Do(req)
	if err != nil {
		return "", apperr.New(502, "billing_unavailable", "无法连接 Stripe。")
	}
	defer res.Body.Close()
	var parsed struct {
		URL   string `json:"url"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&parsed); err != nil {
		return "", apperr.New(502, "billing_unavailable", "Stripe 返回了无法识别的响应。")
	}
	if res.StatusCode >= 400 || parsed.Error != nil {
		message := "Stripe 拒绝了结账请求。"
		if parsed.Error != nil && parsed.Error.Message != "" {
			message = parsed.Error.Message
		}
		return "", apperr.New(502, "billing_unavailable", message)
	}
	return parsed.URL, nil
}

func (o *Organizations) StripeWebhook(
	ctx context.Context, signature string, rawBody []byte,
) error {
	secret := o.StripeWebhookSecret
	if secret == "" {
		return apperr.New(503, "billing_not_configured", "Stripe webhook 未配置。")
	}
	if err := verifyStripeSignature(secret, signature, rawBody); err != nil {
		return err
	}
	var event stripeEvent
	if err := json.Unmarshal(rawBody, &event); err != nil {
		return apperr.BadRequest("invalid_json", "Stripe webhook 负载无效。")
	}
	if event.ID == "" || event.Type == "" {
		return apperr.BadRequest("invalid_event", "Stripe webhook 缺少事件标识。")
	}
	inserted, err := o.Store.InsertBillingEvent(ctx, o.Store.Pool, "stripe:"+event.ID)
	if err != nil {
		return apperr.Cause(err)
	}
	if !inserted {
		return nil
	}
	object := event.Data.Object
	switch event.Type {
	case "checkout.session.completed":
		orgID := firstString(object, "client_reference_id")
		if orgID == "" {
			orgID = nestedString(object, "metadata", "org_id")
		}
		if orgID == "" {
			return apperr.Validation(map[string]string{"org_id": "Stripe 事件缺少组织。"})
		}
		plan := nestedString(object, "metadata", "plan")
		if !validPlan(plan) {
			plan = "team"
		}
		subscriptionID := firstString(object, "subscription")
		customerID := firstString(object, "customer")
		if subscriptionID == "" {
			return apperr.Validation(map[string]string{"subscription": "缺少订阅 id。"})
		}
		return o.Store.UpsertStripeSubscription(
			ctx, o.Store.Pool, orgID, plan, "active",
			subscriptionID, customerID, nil, nil,
		)
	case "customer.subscription.created", "customer.subscription.updated",
		"customer.subscription.deleted":
		orgID := nestedString(object, "metadata", "org_id")
		if orgID == "" {
			subscriptionID := firstString(object, "id")
			if subscriptionID != "" {
				org, found, err := o.Store.OrganizationByExternalSubscription(
					ctx, o.Store.Pool, "stripe", subscriptionID,
				)
				if err != nil {
					return apperr.Cause(err)
				}
				if found {
					orgID = org.ID
				}
			}
		}
		if orgID == "" {
			return nil
		}
		subscriptionID := firstString(object, "id")
		customerID := firstString(object, "customer")
		plan := nestedString(object, "metadata", "plan")
		if !validPlan(plan) {
			plan = o.planForPrice(object)
		}
		if !validPlan(plan) {
			current, err := o.Store.OrganizationSubscription(ctx, o.Store.Pool, orgID)
			if err == nil && validPlan(current.Plan) {
				plan = current.Plan
			} else {
				plan = "team"
			}
		}
		status := stripeStatus(firstString(object, "status"))
		periodEnd := unixTime(object, "current_period_end")
		var grace *time.Time
		if status == "past_due" {
			until := time.Now().Add(7 * 24 * time.Hour)
			grace = &until
		}
		if event.Type == "customer.subscription.deleted" {
			status = "canceled"
			grace = nil
		}
		return o.Store.UpsertStripeSubscription(
			ctx, o.Store.Pool, orgID, plan, status,
			subscriptionID, customerID, periodEnd, grace,
		)
	case "invoice.paid", "invoice.payment_failed":
		subscriptionID := firstString(object, "subscription")
		org, found, err := o.Store.OrganizationByExternalSubscription(
			ctx, o.Store.Pool, "stripe", subscriptionID,
		)
		if err != nil {
			return apperr.Cause(err)
		}
		if !found {
			return nil
		}
		current, err := o.Store.OrganizationSubscription(ctx, o.Store.Pool, org.ID)
		if err != nil {
			return apperr.Cause(err)
		}
		status := "active"
		var grace *time.Time
		if event.Type == "invoice.payment_failed" {
			status = "past_due"
			until := time.Now().Add(7 * 24 * time.Hour)
			grace = &until
		}
		return o.Store.UpsertStripeSubscription(
			ctx, o.Store.Pool, org.ID, current.Plan, status,
			subscriptionID, firstString(object, "customer"),
			current.CurrentPeriodEnd, grace,
		)
	default:
		return nil
	}
}

func (o *Organizations) planForPrice(object map[string]any) string {
	for _, priceID := range stripePriceIDs(object) {
		if priceID == o.PriceTeam {
			return "team"
		}
		if priceID == o.PriceEnterprise {
			return "enterprise"
		}
	}
	return ""
}

func stripePriceIDs(object map[string]any) []string {
	items, _ := object["items"].(map[string]any)
	data, _ := items["data"].([]any)
	ids := []string{}
	for _, raw := range data {
		item, _ := raw.(map[string]any)
		price, _ := item["price"].(map[string]any)
		if id, ok := price["id"].(string); ok && id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

func verifyStripeSignature(secret, header string, body []byte) error {
	timestamp := ""
	signatures := []string{}
	for _, part := range strings.Split(header, ",") {
		key, value, found := strings.Cut(strings.TrimSpace(part), "=")
		if !found {
			continue
		}
		if key == "t" {
			timestamp = value
		}
		if key == "v1" {
			signatures = append(signatures, value)
		}
	}
	if timestamp == "" || len(signatures) == 0 {
		return apperr.New(401, "webhook_signature_invalid", "Stripe 签名缺失。")
	}
	parsed, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || time.Since(time.Unix(parsed, 0)).Abs() > stripeSignatureWindow {
		return apperr.New(401, "webhook_expired", "Stripe webhook 时间戳超出允许窗口。")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	for _, signature := range signatures {
		if hmac.Equal([]byte(expected), []byte(signature)) {
			return nil
		}
	}
	return apperr.New(401, "webhook_signature_invalid", "Stripe 签名无效。")
}

func (o *Organizations) CheckWorkspaceEntitlement(
	ctx context.Context, workspaceID, kind string,
) error {
	org, bound, err := o.Store.OrganizationForWorkspace(
		ctx, o.Store.Pool, workspaceID,
	)
	if err != nil {
		return apperr.Cause(err)
	}
	if !bound {
		return nil
	}
	subscription, err := o.Store.OrganizationSubscription(ctx, o.Store.Pool, org.ID)
	if err != nil {
		return apperr.Cause(err)
	}
	entitlements := entitlementsForPlan(subscription.Plan)
	if subscriptionReadOnly(subscription) {
		return apperr.Forbidden(
			"entitlement_read_only",
			"组织订阅已欠费或取消，当前只允许读取和导出。",
		)
	}
	usage, err := o.Store.OrganizationUsage(ctx, o.Store.Pool, org.ID)
	if err != nil {
		return apperr.Cause(err)
	}
	exceeded := false
	switch kind {
	case "member":
		exceeded = entitlements.Members >= 0 && usage.Members >= entitlements.Members
	case "workspace":
		exceeded = entitlements.Workspaces >= 0 && usage.Workspaces >= entitlements.Workspaces
	case "run":
		exceeded = entitlements.RunsPerMonth >= 0 && usage.Runs >= entitlements.RunsPerMonth
	}
	if exceeded {
		return apperr.Forbidden(
			"entitlement_exceeded",
			fmt.Sprintf("当前 %s 套餐的这个资源额度已经用完，请升级或联系组织所有者。", entitlements.Plan),
		)
	}
	return nil
}

func subscriptionReadOnly(subscription domain.OrgSubscription) bool {
	switch subscription.Status {
	case "canceled":
		return true
	case "past_due":
		return subscription.GraceUntil == nil || time.Now().After(*subscription.GraceUntil)
	default:
		return false
	}
}

func validPlan(plan string) bool {
	return plan == "team" || plan == "enterprise"
}

func stripeStatus(status string) string {
	switch status {
	case "trialing":
		return "trialing"
	case "past_due", "unpaid", "incomplete", "incomplete_expired":
		return "past_due"
	case "canceled":
		return "canceled"
	default:
		return "active"
	}
}

func firstString(object map[string]any, key string) string {
	if value, ok := object[key].(string); ok {
		return value
	}
	return ""
}

func nestedString(object map[string]any, outer, inner string) string {
	value, _ := object[outer].(map[string]any)
	return firstString(value, inner)
}

func unixTime(object map[string]any, key string) *time.Time {
	raw, ok := object[key]
	if !ok {
		return nil
	}
	var seconds int64
	switch value := raw.(type) {
	case float64:
		seconds = int64(value)
	case json.Number:
		parsed, err := value.Int64()
		if err != nil {
			return nil
		}
		seconds = parsed
	default:
		return nil
	}
	if seconds <= 0 {
		return nil
	}
	result := time.Unix(seconds, 0)
	return &result
}
