package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"testing"

	"hotpotato/api/internal/config"
)

func TestOrganizationsMembersWorkspacesAndBilling(t *testing.T) {
	env := newTestEnvWithConfig(t, func(cfg *config.Config) {
		cfg.BillingWebhookSecret = "billing-secret"
		cfg.BillingPortalURL = "https://billing.example.com/portal"
		cfg.PublicURL = "http://localhost:18080"
	})
	client := env.client()
	client.register("org@example.com")
	other := env.client()
	other.register("member@example.com")

	var org organizationDTO
	client.do("POST", "/api/orgs",
		map[string]any{"name": "Acme", "slug": "acme"},
		client.csrf, nil, http.StatusCreated, &org)
	if org.ID == "" || org.Slug != "acme" {
		t.Fatalf("organization = %+v", org)
	}
	client.do("POST", "/api/orgs/"+org.ID+"/members",
		map[string]any{"email": "member@example.com", "role": "member"},
		client.csrf, nil, http.StatusCreated, nil)

	var members organizationMembersResponse
	client.do("GET", "/api/orgs/"+org.ID+"/members",
		nil, "", nil, http.StatusOK, &members)
	if len(members.Members) != 2 {
		t.Fatalf("members = %+v", members.Members)
	}

	var workspace workspaceDTO
	client.do("POST", "/api/orgs/"+org.ID+"/workspaces",
		map[string]any{"name": "Org Workspace", "slug": "org-workspace"},
		client.csrf, nil, http.StatusCreated, &workspace)
	if workspace.ID == "" {
		t.Fatalf("workspace = %+v", workspace)
	}

	var entitlements entitlementsDTO
	client.do("GET", "/api/orgs/"+org.ID+"/entitlements",
		nil, "", nil, http.StatusOK, &entitlements)
	if entitlements.Plan != "free" || entitlements.Workspaces != 1 {
		t.Fatalf("entitlements = %+v", entitlements)
	}
	var usage usageDTO
	client.do("GET", "/api/orgs/"+org.ID+"/usage",
		nil, "", nil, http.StatusOK, &usage)
	if usage.Workspaces != 1 || usage.Members != 2 {
		t.Fatalf("usage = %+v", usage)
	}

	var portal map[string]string
	client.do("POST", "/api/orgs/"+org.ID+"/billing/portal",
		nil, client.csrf, nil, http.StatusOK, &portal)
	if portal["url"] == "" {
		t.Fatalf("portal = %+v", portal)
	}

	webhook, _ := json.Marshal(map[string]any{
		"id": "evt_1", "org_id": org.ID, "plan": "team",
		"status": "active", "external_id": "sub_1",
	})
	mac := hmac.New(sha256.New, []byte("billing-secret"))
	mac.Write(webhook)
	postSigned(t, client.base+"/api/billing/webhook", map[string]string{
		"X-HotPotato-Signature": "sha256=" + hex.EncodeToString(mac.Sum(nil)),
	}, webhook, http.StatusOK, nil)
	var subscription subscriptionDTO
	client.do("GET", "/api/orgs/"+org.ID+"/subscription",
		nil, "", nil, http.StatusOK, &subscription)
	if subscription.Plan != "team" {
		t.Fatalf("subscription = %+v", subscription)
	}

	var domain orgDomainDTO
	client.do("POST", "/api/orgs/"+org.ID+"/domains",
		map[string]any{"domain": "acme.example.com"},
		client.csrf, nil, http.StatusCreated, &domain)
	if domain.VerifyToken == "" {
		t.Fatalf("domain = %+v", domain)
	}
	client.do("PUT", "/api/orgs/"+org.ID+"/sso/oidc", map[string]any{
		"issuer": "https://idp.example.com", "client_id": "client",
		"client_secret": "secret", "enabled": false,
	}, client.csrf, nil, http.StatusOK, nil)
	var sso ssoStatusDTO
	client.do("GET", "/api/orgs/"+org.ID+"/sso/oidc",
		nil, "", nil, http.StatusOK, &sso)
	if sso.ClientID != "client" || !sso.HasSecret {
		t.Fatalf("sso status = %+v", sso)
	}

	lastOwner := client.do("DELETE", "/api/orgs/"+org.ID+"/members/"+
		entitlementsOwnerID(t, client, org.ID), nil, client.csrf, nil,
		http.StatusConflict, nil)
	if lastOwner == nil || lastOwner.Code != "last_owner" {
		t.Fatalf("last owner = %+v", lastOwner)
	}
}

func entitlementsOwnerID(t *testing.T, client *apiClient, orgID string) string {
	t.Helper()
	var me meResponse
	client.do("GET", "/api/me", nil, "", nil, http.StatusOK, &me)
	return me.User.ID
}
