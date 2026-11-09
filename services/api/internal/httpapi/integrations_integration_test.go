package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type integrationEndpointTestDTO struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	URL     string   `json:"url"`
	Events  []string `json:"events"`
	Enabled bool     `json:"enabled"`
}

type integrationCreateTestDTO struct {
	Endpoint integrationEndpointTestDTO `json:"endpoint"`
	Secret   string                     `json:"secret"`
}

type integrationsListTestDTO struct {
	Endpoints []integrationEndpointTestDTO `json:"endpoints"`
}

type issueLinkTestDTO struct {
	ID       string `json:"id"`
	Provider string `json:"provider"`
	Label    string `json:"label"`
	URL      string `json:"url"`
}

type issueLinksListTestDTO struct {
	Links []issueLinkTestDTO `json:"links"`
}

type capturedDelivery struct {
	Body      []byte
	Signature string
	Event     string
}

func completeMemberIssue(t *testing.T, env *testEnv, client *apiClient, workspaceID, userID, title string) issueDetailDTO {
	t.Helper()
	issue := client.createIssue(workspaceID, createIssueRequest{
		Title: title,
		Turns: []createTurnRequest{{HolderKind: "member", HolderID: userID, Title: "执行"}},
	}, nil)
	return client.pass(workspaceID, issue.Issue.ID, issue.Turns[0].ID, passRequest{
		Summary: "完成。",
	})
}

func TestIntegrationDeliverySignatureAndMasking(t *testing.T) {
	env := newTestEnv(t)
	owner := env.client()
	me := owner.register("integration-owner@example.com")
	workspace := owner.createWorkspace("Integration Lab", "integration-lab")

	received := make(chan capturedDelivery, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		received <- capturedDelivery{
			Body: body, Signature: r.Header.Get("X-HotPotato-Signature"),
			Event: r.Header.Get("X-HotPotato-Event"),
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	var created integrationCreateTestDTO
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/integrations", map[string]any{
		"kind": "webhook", "url": server.URL + "/hook",
		"events": []string{"issue.completed"}, "enabled": true,
	}, owner.csrf, nil, http.StatusCreated, &created)
	if created.Secret == "" || strings.Contains(created.Endpoint.URL, "/hook") {
		t.Fatalf("created integration = %+v", created)
	}

	var listed integrationsListTestDTO
	owner.do("GET", "/api/workspaces/"+workspace.ID+"/integrations",
		nil, "", nil, http.StatusOK, &listed)
	if len(listed.Endpoints) != 1 ||
		!strings.HasPrefix(listed.Endpoints[0].URL, "http://127.0.0.1:") ||
		!strings.HasSuffix(listed.Endpoints[0].URL, "/…") ||
		strings.Contains(listed.Endpoints[0].URL, "/hook") {
		t.Fatalf("listed integrations = %+v", listed.Endpoints)
	}
	var storedURL string
	if err := env.store.Pool.QueryRow(context.Background(), `
		SELECT url FROM integration_endpoints WHERE id = $1::uuid
	`, created.Endpoint.ID).Scan(&storedURL); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(storedURL, "/hook") {
		t.Fatalf("endpoint URL was not encrypted at rest")
	}

	completeMemberIssue(t, env, owner, workspace.ID, me.User.ID, "完成通知")
	if err := env.integrations.Process(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}

	select {
	case delivery := <-received:
		mac := hmac.New(sha256.New, []byte(created.Secret))
		mac.Write(delivery.Body)
		want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
		if delivery.Signature != want {
			t.Fatalf("signature = %q, want %q", delivery.Signature, want)
		}
		if delivery.Event != "issue.completed" {
			t.Fatalf("event header = %q", delivery.Event)
		}
		var payload map[string]any
		if err := json.Unmarshal(delivery.Body, &payload); err != nil {
			t.Fatal(err)
		}
		if payload["issue_title"] != "完成通知" || payload["event"] != "issue.completed" {
			t.Fatalf("payload = %+v", payload)
		}
		raw := string(delivery.Body)
		for _, forbidden := range []string{"token", "Authorization", "Bearer", "summary"} {
			if strings.Contains(raw, forbidden) {
				t.Fatalf("payload leaked %q: %s", forbidden, raw)
			}
		}
	case <-time.After(5 * time.Second):
		t.Fatal("delivery not received")
	}

	if err := env.integrations.Process(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-received:
		t.Fatal("duplicate delivery was sent")
	case <-time.After(200 * time.Millisecond):
	}
}

func TestIntegrationRetryLimitAndGitHubLinks(t *testing.T) {
	env := newTestEnv(t)
	owner := env.client()
	me := owner.register("integration-retry@example.com")
	workspace := owner.createWorkspace("Integration Retry", "integration-retry-lab")

	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	var created integrationCreateTestDTO
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/integrations", map[string]any{
		"kind": "webhook", "url": server.URL + "/fail",
		"events": []string{"issue.completed"},
	}, owner.csrf, nil, http.StatusCreated, &created)

	issue := completeMemberIssue(t, env, owner, workspace.ID, me.User.ID, "失败通知")
	ctx := context.Background()
	for attempt := 0; attempt < 4; attempt++ {
		if err := env.integrations.Process(ctx, time.Now()); err != nil {
			t.Fatal(err)
		}
		if _, err := env.store.Pool.Exec(ctx, `
			UPDATE integration_deliveries SET next_attempt_at = now() - interval '1 minute'
			WHERE status = 'pending'
		`); err != nil {
			t.Fatal(err)
		}
	}
	if attempts.Load() != 4 {
		t.Fatalf("delivery attempts = %d, want 4", attempts.Load())
	}
	var status string
	if err := env.store.Pool.QueryRow(ctx, `
		SELECT status FROM integration_deliveries WHERE endpoint_id = $1::uuid
	`, created.Endpoint.ID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "failed" {
		t.Fatalf("delivery status = %q", status)
	}
	detail := owner.getIssue(workspace.ID, issue.Issue.ID)
	found := false
	for _, activity := range detail.Activities {
		if activity.Verb == "integration.delivery_failed" {
			found = true
		}
	}
	if !found {
		t.Fatalf("delivery failure activity missing")
	}

	var link issueLinkTestDTO
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/links",
		map[string]any{
			"provider": "github", "label": "PR #42",
			"url": "https://github.com/example/repo/pull/42",
		}, owner.csrf, nil, http.StatusCreated, &link)
	if link.Provider != "github" || link.Label != "PR #42" {
		t.Fatalf("created link = %+v", link)
	}
	var links issueLinksListTestDTO
	owner.do("GET", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/links",
		nil, "", nil, http.StatusOK, &links)
	if len(links.Links) != 1 || links.Links[0].URL != "https://github.com/example/repo/pull/42" {
		t.Fatalf("links = %+v", links.Links)
	}
	invalid := owner.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/links",
		map[string]any{"provider": "gitlab", "url": "https://gitlab.com/x"},
		owner.csrf, nil, http.StatusBadRequest, nil)
	if invalid == nil || invalid.Fields["provider"] == "" {
		t.Fatalf("invalid provider = %+v", invalid)
	}
	owner.do("DELETE", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/links/"+link.ID,
		nil, owner.csrf, nil, http.StatusOK, nil)
	owner.do("GET", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/links",
		nil, "", nil, http.StatusOK, &links)
	if len(links.Links) != 0 {
		t.Fatalf("links after delete = %+v", links.Links)
	}
	if detail := owner.getIssue(workspace.ID, issue.Issue.ID); detail.Issue.Status != "done" {
		t.Fatalf("issue status changed by links: %s", detail.Issue.Status)
	}
}
