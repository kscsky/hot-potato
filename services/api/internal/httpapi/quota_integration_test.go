package httpapi

import (
	"context"
	"net/http"
	"testing"
)

func TestWorkspaceRunQuotas(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	me := client.register("quota@example.com")
	workspace := client.createWorkspace("Quota Lab", "quota-lab")
	agent := client.createAgent(workspace.ID, "Mash")

	updateQuota := func(active, agentConcurrency, daily int) {
		t.Helper()
		if _, err := env.store.Pool.Exec(context.Background(), `
			UPDATE workspace_quotas
			SET max_active_runs = $2, max_agent_concurrency = $3, daily_run_limit = $4
			WHERE workspace_id = $1::uuid
		`, workspace.ID, active, agentConcurrency, daily); err != nil {
			t.Fatal(err)
		}
	}
	updateQuota(1, 5, 50)

	first := client.createIssue(workspace.ID, createIssueRequest{
		Title: "Quota first",
		Turns: []createTurnRequest{{HolderKind: "agent", HolderID: agent.ID, Title: "Run"}},
	}, nil)

	secondBody := createIssueRequest{
		Title: "Quota second",
		Turns: []createTurnRequest{{HolderKind: "agent", HolderID: agent.ID, Title: "Run"}},
	}
	status, envelope := client.raw("POST", "/api/workspaces/"+workspace.ID+"/issues",
		secondBody, client.csrf, nil)
	assertQuota(t, status, envelope, "active_runs")

	updateQuota(10, 1, 50)
	if _, err := env.store.Pool.Exec(context.Background(), `
		UPDATE runs SET status = 'running', claimed_at = now()
		WHERE turn_id = $1::uuid
	`, first.Turns[0].ID); err != nil {
		t.Fatal(err)
	}
	status, envelope = client.raw("POST", "/api/workspaces/"+workspace.ID+"/issues",
		secondBody, client.csrf, nil)
	assertQuota(t, status, envelope, "agent_concurrency")

	updateQuota(10, 5, 1)
	status, envelope = client.raw("POST", "/api/workspaces/"+workspace.ID+"/issues",
		secondBody, client.csrf, nil)
	assertQuota(t, status, envelope, "daily_runs")

	updateQuota(10, 5, 50)
	created := client.createIssue(workspace.ID, secondBody, nil)
	if created.Issue.ID == "" {
		t.Fatal("issue was not created after raising quotas")
	}
	_ = me
}

func assertQuota(t *testing.T, status int, envelope testEnvelope, kind string) {
	t.Helper()
	if status != http.StatusTooManyRequests {
		t.Fatalf("quota status = %d, want 429", status)
	}
	if envelope.Error == nil || envelope.Error.Code != "quota_exceeded" {
		t.Fatalf("quota error = %+v", envelope.Error)
	}
	if envelope.Error.Details["kind"] != kind {
		t.Fatalf("quota details = %+v, want kind %s", envelope.Error.Details, kind)
	}
}
