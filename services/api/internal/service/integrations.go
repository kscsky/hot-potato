package service

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

var integrationEventKinds = map[string]bool{
	"issue.completed": true,
	"run.failed":      true,
	"turn.waiting":    true,
	"comment.created": true,
}

const maxIntegrationEvents = 4

type Integrations struct {
	Store     *store.Store
	Key       []byte
	WebOrigin string
	Client    *http.Client
}

func NewIntegrations(st *store.Store, sessionSecret []byte, webOrigin string) *Integrations {
	key := sha256.Sum256(sessionSecret)
	return &Integrations{
		Store: st, Key: key[:], WebOrigin: strings.TrimRight(webOrigin, "/"),
		Client: &http.Client{Timeout: 5 * time.Second},
	}
}

type IntegrationInput struct {
	Kind    string
	URL     string
	Events  []string
	Enabled bool
}

type IntegrationPatch struct {
	URL     *string
	Events  []string
	Enabled *bool
}

func (i *Integrations) List(
	ctx context.Context, workspaceID string,
) ([]domain.IntegrationEndpoint, error) {
	endpoints, err := i.Store.ListIntegrationEndpoints(ctx, i.Store.Pool, workspaceID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	for index := range endpoints {
		plain, err := i.decrypt(endpoints[index].URL)
		if err != nil {
			endpoints[index].URL = "已配置"
		} else {
			endpoints[index].URL = maskIntegrationURL(plain)
		}
		endpoints[index].Secret = ""
	}
	return endpoints, nil
}

func (i *Integrations) Create(
	ctx context.Context, workspaceID, actorID string, input IntegrationInput,
) (domain.IntegrationEndpoint, string, error) {
	kind := strings.TrimSpace(input.Kind)
	events, urlValue, fields := validateIntegration(input, true)
	if kind != "slack" && kind != "webhook" {
		fields["kind"] = "请选择 Slack 或 Webhook。"
	}
	if len(fields) > 0 {
		return domain.IntegrationEndpoint{}, "", apperr.Validation(fields)
	}
	secret, err := randomSecret()
	if err != nil {
		return domain.IntegrationEndpoint{}, "", apperr.Internal()
	}
	encryptedURL, err := i.encrypt(urlValue)
	if err != nil {
		return domain.IntegrationEndpoint{}, "", apperr.Internal()
	}
	encryptedSecret, err := i.encrypt(secret)
	if err != nil {
		return domain.IntegrationEndpoint{}, "", apperr.Internal()
	}
	endpoint, err := i.Store.CreateIntegrationEndpoint(
		ctx, i.Store.Pool, workspaceID, kind, encryptedURL, encryptedSecret,
		events, input.Enabled, actorID,
	)
	if err != nil {
		return domain.IntegrationEndpoint{}, "", apperr.Cause(err)
	}
	endpoint.URL = maskIntegrationURL(urlValue)
	endpoint.Secret = ""
	return endpoint, secret, nil
}

func (i *Integrations) Update(
	ctx context.Context, workspaceID, endpointID string, patch IntegrationPatch,
) (domain.IntegrationEndpoint, error) {
	endpoint, err := i.Store.IntegrationEndpointByID(ctx, i.Store.Pool, workspaceID, endpointID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.IntegrationEndpoint{}, apperr.NotFound("integration_not_found", "找不到这个集成")
		}
		return domain.IntegrationEndpoint{}, apperr.Internal()
	}
	enabled := endpoint.Enabled
	if patch.Enabled != nil {
		enabled = *patch.Enabled
	}
	events := endpoint.Events
	if patch.Events != nil {
		events = patch.Events
	}
	encryptedURL := endpoint.URL
	masked := "已配置"
	if plain, err := i.decrypt(endpoint.URL); err == nil {
		masked = maskIntegrationURL(plain)
	}
	if patch.URL != nil {
		_, urlValue, fields := validateIntegration(IntegrationInput{
			Events: events, URL: *patch.URL,
		}, false)
		if len(fields) > 0 {
			return domain.IntegrationEndpoint{}, apperr.Validation(fields)
		}
		encryptedURL, err = i.encrypt(urlValue)
		if err != nil {
			return domain.IntegrationEndpoint{}, apperr.Internal()
		}
		masked = maskIntegrationURL(urlValue)
	}
	if err := validateIntegrationEvents(events); err != nil {
		return domain.IntegrationEndpoint{}, apperr.Validation(map[string]string{"events": err.Error()})
	}
	updated, err := i.Store.UpdateIntegrationEndpoint(
		ctx, i.Store.Pool, workspaceID, endpointID, encryptedURL,
		endpoint.Secret, events, enabled,
	)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.IntegrationEndpoint{}, apperr.NotFound("integration_not_found", "找不到这个集成")
		}
		return domain.IntegrationEndpoint{}, apperr.Cause(err)
	}
	updated.URL = masked
	updated.Secret = ""
	return updated, nil
}

func (i *Integrations) Delete(ctx context.Context, workspaceID, endpointID string) error {
	deleted, err := i.Store.DeleteIntegrationEndpoint(ctx, i.Store.Pool, workspaceID, endpointID)
	if err != nil {
		return apperr.Internal()
	}
	if !deleted {
		return apperr.NotFound("integration_not_found", "找不到这个集成")
	}
	return nil
}

// Process fans out new outbox events and delivers pending endpoint jobs.
func (i *Integrations) Process(ctx context.Context, now time.Time) error {
	if err := i.fanout(ctx); err != nil {
		return err
	}
	// Fanout stamps deliveries with database time; use a fresh clock so a
	// just-created delivery is visible in this pass.
	return i.deliverDue(ctx, time.Now())
}

func (i *Integrations) fanout(ctx context.Context) error {
	tx, err := i.Store.Pool.Begin(ctx)
	if err != nil {
		return apperr.Internal()
	}
	defer func() { _ = tx.Rollback(ctx) }()

	cursor, err := i.Store.IntegrationCursorForUpdate(ctx, tx)
	if err != nil {
		return apperr.Cause(err)
	}
	events, err := i.Store.IntegrationOutboxEventsAfter(ctx, tx, cursor, 100)
	if err != nil {
		return apperr.Cause(err)
	}
	for _, event := range events {
		kind := integrationEventKind(event)
		if kind == "" {
			continue
		}
		payload := i.deliveryPayload(event, kind)
		endpoints, err := i.Store.EnabledIntegrationEndpointsForEvent(
			ctx, tx, event.WorkspaceID, kind,
		)
		if err != nil {
			return apperr.Cause(err)
		}
		for _, endpoint := range endpoints {
			if err := i.Store.InsertIntegrationDelivery(
				ctx, tx, endpoint.ID, event.WorkspaceID, event.ID, kind, payload,
			); err != nil {
				return apperr.Cause(err)
			}
		}
	}
	if len(events) > 0 {
		if err := i.Store.SetIntegrationCursor(ctx, tx, events[len(events)-1].ID); err != nil {
			return apperr.Cause(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return apperr.Internal()
	}
	return nil
}

func (i *Integrations) deliverDue(ctx context.Context, now time.Time) error {
	tx, err := i.Store.Pool.Begin(ctx)
	if err != nil {
		return apperr.Internal()
	}
	jobs, err := i.Store.DueIntegrationDeliveriesForUpdate(ctx, tx, now, 20)
	if err != nil {
		_ = tx.Rollback(ctx)
		return apperr.Cause(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return apperr.Internal()
	}
	for _, job := range jobs {
		if err := i.deliver(ctx, job, now); err != nil {
			return err
		}
	}
	return nil
}

func (i *Integrations) deliver(ctx context.Context, job store.IntegrationDeliveryJob, now time.Time) error {
	endpointURL, err := i.decrypt(job.URL)
	if err != nil {
		return apperr.Internal()
	}
	secret, err := i.decrypt(job.Secret)
	if err != nil {
		return apperr.Internal()
	}
	body, err := integrationBody(job.Kind, job.Delivery.Payload)
	if err != nil {
		return apperr.Internal()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpointURL, bytes.NewReader(body))
	if err != nil {
		return i.recordFailure(ctx, job, now, "invalid_request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-HotPotato-Event", job.Delivery.EventKind)
	if job.Kind == "webhook" {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(body)
		req.Header.Set("X-HotPotato-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}
	res, err := i.Client.Do(req)
	if err != nil {
		return i.recordFailure(ctx, job, now, "request_failed")
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64*1024))
	_ = res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return i.recordFailure(ctx, job, now, fmt.Sprintf("http_%d", res.StatusCode))
	}
	return i.Store.MarkIntegrationDelivery(
		ctx, i.Store.Pool, job.Delivery.ID, "sent",
		job.Delivery.Attempts+1, now, "",
	)
}

func (i *Integrations) recordFailure(
	ctx context.Context, job store.IntegrationDeliveryJob, now time.Time, reason string,
) error {
	attempts := job.Delivery.Attempts + 1
	if attempts >= 4 {
		if err := i.Store.MarkIntegrationDelivery(
			ctx, i.Store.Pool, job.Delivery.ID, "failed", attempts, now, reason,
		); err != nil {
			return apperr.Cause(err)
		}
		i.recordDeliveryFailedActivity(ctx, job, attempts)
		return nil
	}
	backoff := time.Duration(1<<attempts) * time.Second
	return i.Store.MarkIntegrationDelivery(
		ctx, i.Store.Pool, job.Delivery.ID, "pending", attempts, now.Add(backoff), reason,
	)
}

func (i *Integrations) recordDeliveryFailedActivity(
	ctx context.Context, job store.IntegrationDeliveryJob, attempts int,
) {
	issueID, _ := job.Delivery.Payload["issue_id"].(string)
	if issueID == "" {
		return
	}
	_ = i.Store.InsertActivity(
		ctx, i.Store.Pool, job.Delivery.WorkspaceID, issueID, "system", nil,
		"integration.delivery_failed", map[string]any{
			"endpoint_id": job.Delivery.EndpointID,
			"event":       job.Delivery.EventKind,
			"attempts":    attempts,
			"actor_label": "集成投递",
		},
	)
}

func (i *Integrations) deliveryPayload(
	event domain.IntegrationOutboxEvent, kind string,
) map[string]any {
	waitingReason := ""
	if reason, ok := event.Payload["reason"].(string); ok {
		waitingReason = reason
	}
	return map[string]any{
		"event":          kind,
		"issue_id":       event.IssueID,
		"issue_title":    event.IssueTitle,
		"issue_url":      i.WebOrigin + "/w/" + event.Slug + "/issues/" + event.IssueID,
		"status":         event.IssueStatus,
		"waiting_reason": waitingReason,
		"created_at":     time.Now().UTC().Format(time.RFC3339),
	}
}

func integrationEventKind(event domain.IntegrationOutboxEvent) string {
	switch event.Type {
	case "issue.completed", "comment.created":
		return event.Type
	case "turn.waiting":
		if reason, _ := event.Payload["reason"].(string); reason == "agent_failed" {
			return "run.failed"
		}
		return "turn.waiting"
	default:
		return ""
	}
}

func integrationBody(kind string, payload map[string]any) ([]byte, error) {
	if kind == "slack" {
		message := fmt.Sprintf("[Hot Potato] %v · %v · %v\n%v",
			payload["event"], payload["issue_title"], payload["status"], payload["issue_url"])
		return json.Marshal(map[string]string{"text": message})
	}
	return json.Marshal(payload)
}

func validateIntegration(input IntegrationInput, requireURL bool) ([]string, string, map[string]string) {
	fields := map[string]string{}
	events := normalizeIntegrationEvents(input.Events)
	if err := validateIntegrationEvents(events); err != nil {
		fields["events"] = err.Error()
	}
	urlValue := strings.TrimSpace(input.URL)
	if requireURL || urlValue != "" {
		parsed, err := url.Parse(urlValue)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			fields["url"] = "请填写 http(s) 地址。"
		}
	}
	return events, urlValue, fields
}

func normalizeIntegrationEvents(events []string) []string {
	seen := map[string]bool{}
	normalized := []string{}
	for _, event := range events {
		event = strings.TrimSpace(event)
		if event == "" || seen[event] {
			continue
		}
		seen[event] = true
		normalized = append(normalized, event)
	}
	return normalized
}

func validateIntegrationEvents(events []string) error {
	if len(events) == 0 {
		return fmt.Errorf("至少选择一个事件。")
	}
	if len(events) > maxIntegrationEvents {
		return fmt.Errorf("事件数量过多。")
	}
	for _, event := range events {
		if !integrationEventKinds[event] {
			return fmt.Errorf("不支持的事件：%s", event)
		}
	}
	return nil
}

func maskIntegrationURL(value string) string {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" {
		return "已配置"
	}
	return parsed.Scheme + "://" + parsed.Host + "/…"
}

func randomSecret() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func (i *Integrations) encrypt(value string) (string, error) {
	block, err := aes.NewCipher(i.Key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(value), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

func (i *Integrations) decrypt(value string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(i.Key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", fmt.Errorf("ciphertext too short")
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

type IssueLinks struct {
	Store *store.Store
}

func NewIssueLinks(st *store.Store) *IssueLinks {
	return &IssueLinks{Store: st}
}

func (l *IssueLinks) List(ctx context.Context, workspaceID, issueID string) ([]domain.IssueLink, error) {
	if _, err := l.Store.IssueByID(ctx, l.Store.Pool, workspaceID, issueID); err != nil {
		if store.IsNotFound(err) {
			return nil, apperr.NotFound("issue_not_found", "找不到任务")
		}
		return nil, apperr.Internal()
	}
	links, err := l.Store.ListIssueLinks(ctx, l.Store.Pool, issueID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return links, nil
}

func (l *IssueLinks) Create(
	ctx context.Context, workspaceID, issueID, provider, label, rawURL string,
) (domain.IssueLink, error) {
	if _, err := l.Store.IssueByID(ctx, l.Store.Pool, workspaceID, issueID); err != nil {
		if store.IsNotFound(err) {
			return domain.IssueLink{}, apperr.NotFound("issue_not_found", "找不到任务")
		}
		return domain.IssueLink{}, apperr.Internal()
	}
	provider = strings.TrimSpace(provider)
	if provider != "github" {
		return domain.IssueLink{}, apperr.Validation(map[string]string{
			"provider": "首版只支持 GitHub 链接。",
		})
	}
	label = strings.TrimSpace(label)
	if label == "" {
		label = "GitHub"
	}
	if len([]rune(label)) > 120 {
		return domain.IssueLink{}, apperr.Validation(map[string]string{"label": "标签最多 120 个字符。"})
	}
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return domain.IssueLink{}, apperr.Validation(map[string]string{"url": "请填写 http(s) 地址。"})
	}
	count, err := l.Store.CountIssueLinks(ctx, l.Store.Pool, issueID)
	if err != nil {
		return domain.IssueLink{}, apperr.Internal()
	}
	if count >= 10 {
		return domain.IssueLink{}, apperr.Validation(map[string]string{"url": "每个任务最多关联 10 个链接。"})
	}
	link, err := l.Store.CreateIssueLink(
		ctx, l.Store.Pool, issueID, provider, label, parsed.String(),
	)
	if err != nil {
		return domain.IssueLink{}, apperr.Cause(err)
	}
	return link, nil
}

func (l *IssueLinks) Delete(ctx context.Context, workspaceID, issueID, linkID string) error {
	if _, err := l.Store.IssueByID(ctx, l.Store.Pool, workspaceID, issueID); err != nil {
		if store.IsNotFound(err) {
			return apperr.NotFound("issue_not_found", "找不到任务")
		}
		return apperr.Internal()
	}
	deleted, err := l.Store.DeleteIssueLink(ctx, l.Store.Pool, issueID, linkID)
	if err != nil {
		return apperr.Internal()
	}
	if !deleted {
		return apperr.NotFound("link_not_found", "找不到这个链接")
	}
	return nil
}
