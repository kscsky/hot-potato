package httpapi

import (
	"context"
	"net/http"
	"testing"
)

type usageTestResponse struct {
	Days   int `json:"days"`
	Totals struct {
		InputTokens     int64    `json:"input_tokens"`
		OutputTokens    int64    `json:"output_tokens"`
		CacheReadTokens int64    `json:"cache_read_tokens"`
		TotalTokens     int64    `json:"total_tokens"`
		CostUSD         float64  `json:"cost_usd"`
		Executions      int      `json:"executions"`
		Succeeded       int      `json:"succeeded"`
		Failed          int      `json:"failed"`
		Cancelled       int      `json:"cancelled"`
		AvgDurationMS   *float64 `json:"avg_duration_ms"`
		Reported        int      `json:"reported"`
		Unreported      int      `json:"unreported"`
	} `json:"totals"`
	Agents []struct {
		AgentID     string  `json:"agent_id"`
		Name        string  `json:"name"`
		Executions  int     `json:"executions"`
		TotalTokens int64   `json:"total_tokens"`
		CostUSD     float64 `json:"cost_usd"`
		Reported    int     `json:"reported"`
		Unreported  int     `json:"unreported"`
	} `json:"agents"`
	Purposes []struct {
		Purpose    string  `json:"purpose"`
		Executions int     `json:"executions"`
		CostUSD    float64 `json:"cost_usd"`
	} `json:"purposes"`
}

func TestWorkspaceUsageSummary(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	me := client.register("usage@example.com")
	workspace := client.createWorkspace("Usage Lab", "usage-lab")
	agent := client.createAgent(workspace.ID, "Mash")

	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "用量实验",
		Turns: []createTurnRequest{
			{HolderKind: "member", HolderID: me.User.ID, Title: "人工"},
		},
	}, nil)
	turnID := issue.Turns[0].ID
	ctx := context.Background()

	// 上报了用量的成功 run。
	if _, err := env.store.Pool.Exec(ctx, `
		INSERT INTO runs (workspace_id, issue_id, turn_id, agent_id, status,
			input_tokens, output_tokens, cache_read_tokens, cost_usd, tool_calls,
			started_at, finished_at, created_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'succeeded',
			1000, 200, 50, 0.50, 3,
			now() - interval '2 hours', now() - interval '1 hour', now() - interval '2 hours')
	`, workspace.ID, issue.Issue.ID, turnID, agent.ID); err != nil {
		t.Fatalf("seed run with usage: %v", err)
	}
	// 静默执行器的失败 run：零用量，视为未上报。
	if _, err := env.store.Pool.Exec(ctx, `
		INSERT INTO runs (workspace_id, issue_id, turn_id, agent_id, status,
			started_at, finished_at, created_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'failed',
			now() - interval '40 minutes', now() - interval '30 minutes', now() - interval '40 minutes')
	`, workspace.ID, issue.Issue.ID, turnID, agent.ID); err != nil {
		t.Fatalf("seed silent run: %v", err)
	}
	// 超出统计周期的 run：不应计入。
	if _, err := env.store.Pool.Exec(ctx, `
		INSERT INTO runs (workspace_id, issue_id, turn_id, agent_id, status,
			input_tokens, output_tokens, cost_usd, started_at, finished_at, created_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, 'succeeded',
			99999, 99999, 99.0,
			now() - interval '41 days', now() - interval '40 days', now() - interval '41 days')
	`, workspace.ID, issue.Issue.ID, turnID, agent.ID); err != nil {
		t.Fatalf("seed old run: %v", err)
	}
	// 澄清预检 invocation：上报了用量。
	if _, err := env.store.Pool.Exec(ctx, `
		INSERT INTO agent_invocations (workspace_id, issue_id, agent_id, source, prompt, status,
			input_tokens, output_tokens, cost_usd, tool_calls, usage_reported,
			started_at, finished_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'clarify', '预检', 'done',
			500, 100, 0.10, 2, true,
			now() - interval '50 minutes', now() - interval '45 minutes')
	`, workspace.ID, issue.Issue.ID, agent.ID); err != nil {
		t.Fatalf("seed clarify invocation: %v", err)
	}
	// 旁路调用 invocation：未上报用量。
	if _, err := env.store.Pool.Exec(ctx, `
		INSERT INTO agent_invocations (workspace_id, issue_id, agent_id, source, prompt, status,
			started_at, finished_at)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'comment', '看看', 'done',
			now() - interval '20 minutes', now() - interval '15 minutes')
	`, workspace.ID, issue.Issue.ID, agent.ID); err != nil {
		t.Fatalf("seed comment invocation: %v", err)
	}

	var usage usageTestResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/usage?days=30",
		nil, "", nil, http.StatusOK, &usage)

	if usage.Days != 30 {
		t.Fatalf("days = %d, want 30", usage.Days)
	}
	totals := usage.Totals
	if totals.Executions != 4 || totals.Succeeded != 3 || totals.Failed != 1 {
		t.Fatalf("totals executions = %+v", totals)
	}
	if totals.InputTokens != 1500 || totals.OutputTokens != 300 ||
		totals.CacheReadTokens != 50 || totals.TotalTokens != 1850 {
		t.Fatalf("totals tokens = %+v", totals)
	}
	if totals.CostUSD < 0.59 || totals.CostUSD > 0.61 {
		t.Fatalf("totals cost = %v", totals.CostUSD)
	}
	if totals.Reported != 2 || totals.Unreported != 2 {
		t.Fatalf("reported split = %+v", totals)
	}
	if totals.AvgDurationMS == nil || *totals.AvgDurationMS <= 0 {
		t.Fatalf("avg duration = %v", totals.AvgDurationMS)
	}

	if len(usage.Agents) != 1 {
		t.Fatalf("agents = %+v", usage.Agents)
	}
	row := usage.Agents[0]
	if row.AgentID != agent.ID || row.Name != "Mash" || row.Executions != 4 {
		t.Fatalf("agent row = %+v", row)
	}
	if row.Reported != 2 || row.Unreported != 2 || row.TotalTokens != 1850 {
		t.Fatalf("agent row usage = %+v", row)
	}

	purposes := map[string]int{}
	for _, p := range usage.Purposes {
		purposes[p.Purpose] = p.Executions
	}
	if purposes["task_execution"] != 2 || purposes["clarification"] != 1 ||
		purposes["invocation"] != 1 {
		t.Fatalf("purposes = %+v", usage.Purposes)
	}

	// days 校验：超过 90 天要 400。
	bad := client.do("GET", "/api/workspaces/"+workspace.ID+"/usage?days=91",
		nil, "", nil, http.StatusBadRequest, nil)
	if bad == nil {
		t.Fatal("expected validation error for days=91")
	}

	// 默认周期生效。
	var defaults usageTestResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/usage",
		nil, "", nil, http.StatusOK, &defaults)
	if defaults.Days != 30 {
		t.Fatalf("default days = %d", defaults.Days)
	}

	// 跨工作区不可见。
	other := env.client()
	other.register("usage-outsider@example.com")
	other.do("GET", "/api/workspaces/"+workspace.ID+"/usage",
		nil, "", nil, http.StatusNotFound, nil)
}
