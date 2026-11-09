package httpapi

import (
	"context"
	"net/http"
	"testing"
	"time"

	"hotpotato/api/internal/service"
)

type autopilotTestDTO struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	PlaybookName string  `json:"playbook_name"`
	Enabled      bool    `json:"enabled"`
	NextRunAt    *string `json:"next_run_at"`
	LastResult   string  `json:"last_result"`
}

type autopilotListTestDTO struct {
	Autopilots []autopilotTestDTO `json:"autopilots"`
}

func countIssues(t *testing.T, env *testEnv, workspaceID string) int {
	t.Helper()
	var count int
	if err := env.store.Pool.QueryRow(context.Background(), `
		SELECT count(*)::int FROM issues WHERE workspace_id = $1::uuid
	`, workspaceID).Scan(&count); err != nil {
		t.Fatalf("count issues: %v", err)
	}
	return count
}

func forceAutopilotDue(t *testing.T, env *testEnv, autopilotID string) {
	t.Helper()
	if _, err := env.store.Pool.Exec(context.Background(), `
		UPDATE autopilots SET next_run_at = now() - interval '1 minute'
		WHERE id = $1::uuid
	`, autopilotID); err != nil {
		t.Fatalf("force due: %v", err)
	}
}

func TestAutopilotDispatchesOnceWithTwoInstances(t *testing.T) {
	env := newTestEnv(t)
	owner := env.client()
	me := owner.register("autopilot-multi@example.com")
	workspace := owner.createWorkspace("Autopilot Multi", "autopilot-multi-lab")

	var playbook testPlaybook
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/playbooks", map[string]any{
		"name": "并发模板",
		"steps": []map[string]any{
			{"title": "执行", "assignee_kind": "user", "assignee_id": me.User.ID},
		},
	}, owner.csrf, nil, http.StatusCreated, &playbook)
	var autopilot autopilotTestDTO
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/autopilots", map[string]any{
		"name": "并发派发", "cron": "*/5 * * * *", "timezone": "UTC",
		"playbook_id": playbook.ID, "enabled": true,
	}, owner.csrf, nil, http.StatusCreated, &autopilot)
	forceAutopilotDue(t, env, autopilot.ID)

	second := service.NewAutopilots(
		env.store,
		service.NewPlaybooks(env.store, service.NewIssues(env.store, true)),
	)
	before := countIssues(t, env, workspace.ID)
	results := make(chan int, 2)
	for _, instance := range []*service.Autopilots{env.autopilots, second} {
		go func(instance *service.Autopilots) {
			count, _ := instance.RunDue(context.Background(), time.Now())
			results <- count
		}(instance)
	}
	total := 0
	for i := 0; i < 2; i++ {
		total += <-results
	}
	if total != 1 {
		t.Fatalf("dispatched = %d, want 1", total)
	}
	if after := countIssues(t, env, workspace.ID); after != before+1 {
		t.Fatalf("issues = %d, want %d", after, before+1)
	}
}

func TestAutopilotDispatchOncePauseAndQuota(t *testing.T) {
	env := newTestEnv(t)
	owner := env.client()
	me := owner.register("autopilot-owner@example.com")
	workspace := owner.createWorkspace("Autopilot Lab", "autopilot-lab")
	agent := owner.createAgent(workspace.ID, "Autopilot Bot")

	var playbook testPlaybook
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/playbooks", map[string]any{
		"name": "定时模板",
		"steps": []map[string]any{
			{"title": "执行", "assignee_kind": "user", "assignee_id": me.User.ID},
		},
	}, owner.csrf, nil, http.StatusCreated, &playbook)

	var autopilot autopilotTestDTO
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/autopilots", map[string]any{
		"name": "每日发布", "cron": "*/5 * * * *", "timezone": "UTC",
		"playbook_id": playbook.ID, "enabled": true,
	}, owner.csrf, nil, http.StatusCreated, &autopilot)
	if !autopilot.Enabled || autopilot.NextRunAt == nil || autopilot.PlaybookName != "定时模板" {
		t.Fatalf("created autopilot = %+v", autopilot)
	}

	before := countIssues(t, env, workspace.ID)
	forceAutopilotDue(t, env, autopilot.ID)
	dispatched, err := env.autopilots.RunDue(context.Background(), time.Now())
	if err != nil || dispatched != 1 {
		t.Fatalf("first RunDue = %d, %v", dispatched, err)
	}
	if after := countIssues(t, env, workspace.ID); after != before+1 {
		t.Fatalf("issues after first dispatch = %d, want %d", after, before+1)
	}
	dispatched, err = env.autopilots.RunDue(context.Background(), time.Now())
	if err != nil || dispatched != 0 {
		t.Fatalf("second RunDue = %d, %v", dispatched, err)
	}
	if after := countIssues(t, env, workspace.ID); after != before+1 {
		t.Fatalf("issues after second dispatch = %d, want %d", after, before+1)
	}

	var paused autopilotTestDTO
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/autopilots/"+autopilot.ID+"/pause",
		nil, owner.csrf, nil, http.StatusOK, &paused)
	if paused.Enabled || paused.NextRunAt != nil {
		t.Fatalf("paused autopilot = %+v", paused)
	}
	forceAutopilotDue(t, env, autopilot.ID)
	dispatched, err = env.autopilots.RunDue(context.Background(), time.Now())
	if err != nil || dispatched != 0 {
		t.Fatalf("paused RunDue = %d, %v", dispatched, err)
	}

	var immediate issueDetailDTO
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/autopilots/"+autopilot.ID+"/run",
		nil, owner.csrf, nil, http.StatusCreated, &immediate)
	if immediate.Issue.ID == "" {
		t.Fatalf("manual run did not create an issue")
	}

	var agentPlaybook testPlaybook
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/playbooks", map[string]any{
		"name": "配额模板",
		"steps": []map[string]any{
			{"title": "执行", "assignee_kind": "agent", "assignee_id": agent.ID},
		},
	}, owner.csrf, nil, http.StatusCreated, &agentPlaybook)
	var quotaAutopilot autopilotTestDTO
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/autopilots", map[string]any{
		"name": "配额派发", "cron": "0 9 * * *", "timezone": "UTC",
		"playbook_id": agentPlaybook.ID, "enabled": true,
	}, owner.csrf, nil, http.StatusCreated, &quotaAutopilot)
	owner.createIssue(workspace.ID, createIssueRequest{
		Title: "占住并发额度",
		Turns: []createTurnRequest{{HolderKind: "agent", HolderID: agent.ID, Title: "执行"}},
	}, nil)
	if _, err := env.store.Pool.Exec(context.Background(), `
		INSERT INTO workspace_quotas (workspace_id, max_active_runs)
		VALUES ($1::uuid, 1)
		ON CONFLICT (workspace_id) DO UPDATE SET max_active_runs = 1
	`, workspace.ID); err != nil {
		t.Fatalf("lower quota: %v", err)
	}
	before = countIssues(t, env, workspace.ID)
	forceAutopilotDue(t, env, quotaAutopilot.ID)
	dispatched, err = env.autopilots.RunDue(context.Background(), time.Now())
	if err != nil || dispatched != 0 {
		t.Fatalf("quota RunDue = %d, %v", dispatched, err)
	}
	if after := countIssues(t, env, workspace.ID); after != before {
		t.Fatalf("quota created an issue: %d -> %d", before, after)
	}
	var listed autopilotListTestDTO
	owner.do("GET", "/api/workspaces/"+workspace.ID+"/autopilots",
		nil, "", nil, http.StatusOK, &listed)
	found := false
	for _, item := range listed.Autopilots {
		if item.ID == quotaAutopilot.ID && item.LastResult == "skipped_quota" {
			found = true
		}
	}
	if !found {
		t.Fatalf("quota skip not recorded: %+v", listed.Autopilots)
	}
}
