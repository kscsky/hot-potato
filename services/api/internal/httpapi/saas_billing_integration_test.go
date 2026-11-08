package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"hotpotato/api/internal/config"
)

func TestStripeWebhookUpdatesEntitlements(t *testing.T) {
	env := newTestEnvWithConfig(t, func(cfg *config.Config) {
		cfg.StripeWebhookSecret = "stripe-secret"
	})
	client := env.client()
	client.register("stripe@example.com")
	var org organizationDTO
	client.do("POST", "/api/orgs", map[string]any{
		"name": "Stripe Org", "slug": "stripe-org",
	}, client.csrf, nil, http.StatusCreated, &org)

	event := []byte(`{"id":"evt_1","type":"customer.subscription.updated","data":{"object":{"id":"sub_1","customer":"cus_1","status":"active","current_period_end":1893456000,"metadata":{"org_id":"` + org.ID + `","plan":"team"}}}}`)
	postStripeWebhook(t, client.base, "stripe-secret", event, http.StatusOK)
	var subscription subscriptionDTO
	client.do("GET", "/api/orgs/stripe-org/subscription", nil, "", nil, http.StatusOK, &subscription)
	if subscription.Plan != "team" || subscription.Status != "active" {
		t.Fatalf("subscription = %+v", subscription)
	}
	var entitlements entitlementsDTO
	client.do("GET", "/api/orgs/stripe-org/entitlements", nil, "", nil, http.StatusOK, &entitlements)
	if entitlements.Plan != "team" || entitlements.RunsPerMonth != 5000 {
		t.Fatalf("entitlements = %+v", entitlements)
	}

	postStripeWebhook(t, client.base, "wrong-secret", event, http.StatusUnauthorized)
	postStripeWebhook(t, client.base, "stripe-secret", event, http.StatusOK)

	failed := []byte(`{"id":"evt_2","type":"invoice.payment_failed","data":{"object":{"subscription":"sub_1","customer":"cus_1"}}}`)
	postStripeWebhook(t, client.base, "stripe-secret", failed, http.StatusOK)
	client.do("GET", "/api/orgs/stripe-org/subscription", nil, "", nil, http.StatusOK, &subscription)
	if subscription.Status != "past_due" {
		t.Fatalf("past due subscription = %+v", subscription)
	}
}

func TestStripeCheckoutUsesConfiguredPrice(t *testing.T) {
	var form map[string][]string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/checkout/sessions" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer sk_test" {
			t.Errorf("stripe auth = %q", r.Header.Get("Authorization"))
		}
		_ = r.ParseForm()
		form = r.PostForm
		writeJSON(w, http.StatusOK, map[string]any{"url": "https://checkout.stripe.test/session"})
	}))
	defer fake.Close()

	env := newTestEnvWithConfig(t, func(cfg *config.Config) {
		cfg.StripeSecretKey = "sk_test"
		cfg.StripeAPIBase = fake.URL
		cfg.StripePriceTeam = "price_team"
	})
	client := env.client()
	client.register("checkout@example.com")
	var org organizationDTO
	client.do("POST", "/api/orgs", map[string]any{
		"name": "Checkout Org", "slug": "checkout-org",
	}, client.csrf, nil, http.StatusCreated, &org)

	var result map[string]string
	client.do("POST", "/api/orgs/checkout-org/billing/checkout",
		map[string]any{"plan": "team"}, client.csrf, nil, http.StatusOK, &result)
	if result["url"] != "https://checkout.stripe.test/session" {
		t.Fatalf("checkout = %+v", result)
	}
	if form["line_items[0][price]"][0] != "price_team" ||
		form["metadata[org_id]"][0] != org.ID ||
		form["client_reference_id"][0] != org.ID {
		t.Fatalf("checkout form = %+v", form)
	}
}

func postStripeWebhook(
	t *testing.T, base, secret string, payload []byte, wantStatus int,
) {
	t.Helper()
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(payload)
	signature := "t=" + timestamp + ",v1=" + hex.EncodeToString(mac.Sum(nil))
	req, err := http.NewRequest(
		http.MethodPost, base+"/api/billing/webhook", strings.NewReader(string(payload)),
	)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Stripe-Signature", signature)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != wantStatus {
		body, _ := json.Marshal(res.Status)
		t.Fatalf("stripe webhook status = %d want %d (%s)", res.StatusCode, wantStatus, body)
	}
}
