package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"testing"
)

func TestDaemonFailureMatrix(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("matrix@example.com")
	workspace := client.createWorkspace("Matrix Lab", "matrix-lab")
	runtime := client.createRuntime(workspace.ID, "本机")
	agent := client.createBoundAgent(workspace.ID, "Mash", runtime.Runtime.ID)
	client.heartbeatRuntime(runtime.Token, "test")

	cases := []struct {
		name       string
		code       string
		outcome    string
		wantStatus string
	}{
		{name: "cli exit", code: "cli_exit", outcome: "failed", wantStatus: "failed"},
		{name: "invalid handoff", code: "invalid_handoff", outcome: "failed", wantStatus: "failed"},
		{name: "timeout", code: "timeout", outcome: "cancelled", wantStatus: "cancelled"},
		{name: "user cancel", code: "cancelled", outcome: "cancelled", wantStatus: "cancelled"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			issue := client.createIssue(workspace.ID, createIssueRequest{
				Title: "失败矩阵 " + tc.name,
				Turns: []createTurnRequest{
					{HolderKind: "agent", HolderID: agent.ID, Title: "执行"},
				},
			}, nil)
			client.heartbeatRuntime(runtime.Token, "test")
			claim := client.claimRun(runtime.Token)

			client.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/fail",
				runtime.Token, map[string]any{
					"lease_id": claim.LeaseID, "error_code": tc.code,
					"error_message": "测试失败", "outcome": tc.outcome,
					"failure_class":   "infra",
					"failure_subtype": "网关错误 502",
					"failure_excerpt": "SERVER: 502 Bad Gateway",
				}, http.StatusOK, nil)

			detail := client.getIssue(workspace.ID, issue.Issue.ID)
			if detail.Turns[0].State != "waiting" ||
				detail.Turns[0].WaitingReason == nil ||
				*detail.Turns[0].WaitingReason != "agent_failed" {
				t.Fatalf("turn = %s/%v", detail.Turns[0].State, detail.Turns[0].WaitingReason)
			}
			if detail.LatestRun == nil || detail.LatestRun.Status != tc.wantStatus {
				t.Fatalf("latest run = %+v, want %s", detail.LatestRun, tc.wantStatus)
			}
			if tc.wantStatus == "failed" {
				var class, subtype, excerpt string
				if err := env.store.Pool.QueryRow(context.Background(), `
					SELECT failure_class, failure_subtype, failure_excerpt
					FROM runs WHERE id = $1::uuid
				`, claim.RunID).Scan(&class, &subtype, &excerpt); err != nil {
					t.Fatal(err)
				}
				if class != "infra" || subtype != "网关错误 502" ||
					excerpt != "SERVER: 502 Bad Gateway" {
					t.Fatalf("failure classification = %q/%q/%q", class, subtype, excerpt)
				}
			}
			var runs int
			if err := env.store.Pool.QueryRow(context.Background(), `
				SELECT count(*) FROM runs WHERE turn_id = $1::uuid
			`, detail.Turns[0].ID).Scan(&runs); err != nil {
				t.Fatal(err)
			}
			if runs != 1 {
				t.Fatalf("non-retryable failure created %d runs, want 1", runs)
			}

			// Repeating the same terminal report is idempotent.
			client.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/fail",
				runtime.Token, map[string]any{
					"lease_id": claim.LeaseID, "error_code": tc.code,
					"error_message": "重复上报", "outcome": tc.outcome,
				}, http.StatusOK, nil)
		})
	}
}

func TestCompleteAfterCancelIsRejected(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("cancel-race@example.com")
	workspace := client.createWorkspace("Cancel Race", "cancel-race-lab")
	runtime := client.createRuntime(workspace.ID, "本机")
	agent := client.createBoundAgent(workspace.ID, "Mash", runtime.Runtime.ID)
	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "取消与完成竞争",
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: agent.ID, Title: "执行"},
		},
	}, nil)
	client.heartbeatRuntime(runtime.Token, "test")
	claim := client.claimRun(runtime.Token)

	client.do("POST", "/api/workspaces/"+workspace.ID+"/runs/"+claim.RunID+"/cancel",
		nil, client.csrf, nil, http.StatusOK, nil)

	complete := map[string]any{
		"lease_id": claim.LeaseID,
		"result": map[string]any{
			"delivered": "迟到的交付", "summary": "取消后不应接受的结果。", "next_brief": "",
		},
	}
	rejected := client.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/complete",
		runtime.Token, complete, http.StatusConflict, nil)
	if rejected == nil || rejected.Code != "cancel_requested" {
		t.Fatalf("complete after cancel = %+v", rejected)
	}
	detail := client.getIssue(workspace.ID, issue.Issue.ID)
	if detail.Turns[0].State != "running" || detail.Turns[0].Handoff != nil {
		t.Fatalf("turn after rejected complete = %s / %+v", detail.Turns[0].State, detail.Turns[0].Handoff)
	}

	client.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/fail",
		runtime.Token, map[string]any{
			"lease_id": claim.LeaseID, "error_code": "cancelled",
			"error_message": "用户取消了这次运行。", "outcome": "cancelled",
		}, http.StatusOK, nil)
	client.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/fail",
		runtime.Token, map[string]any{
			"lease_id": claim.LeaseID, "error_code": "cancelled",
			"error_message": "重复取消", "outcome": "cancelled",
		}, http.StatusOK, nil)

	detail = client.getIssue(workspace.ID, issue.Issue.ID)
	if detail.Turns[0].State != "waiting" ||
		detail.Turns[0].WaitingReason == nil ||
		*detail.Turns[0].WaitingReason != "agent_failed" {
		t.Fatalf("turn after cancel = %s/%v", detail.Turns[0].State, detail.Turns[0].WaitingReason)
	}
	var handoffs int
	if err := env.store.Pool.QueryRow(context.Background(), `
		SELECT count(*) FROM handoffs WHERE turn_id = $1::uuid
	`, detail.Turns[0].ID).Scan(&handoffs); err != nil {
		t.Fatal(err)
	}
	if handoffs != 0 {
		t.Fatalf("cancelled run produced %d handoffs", handoffs)
	}
}

func TestRuntimeReconnectRespectsAttemptBudget(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("budget@example.com")
	workspace := client.createWorkspace("Budget Lab", "budget-lab")
	runtime := client.createRuntime(workspace.ID, "本机")
	agent := client.createBoundAgent(workspace.ID, "Mash", runtime.Runtime.ID)
	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "重连次数上限",
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: agent.ID, Title: "执行"},
		},
	}, nil)
	client.heartbeatRuntime(runtime.Token, "test")
	first := client.claimRun(runtime.Token)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	goOffline := func() {
		t.Helper()
		if _, err := env.store.Pool.Exec(context.Background(), `
			UPDATE runtimes SET last_seen_at = now() - interval '2 minutes' WHERE id = $1::uuid
		`, runtime.Runtime.ID); err != nil {
			t.Fatal(err)
		}
		env.execution.MarkStaleRuntimesOffline(context.Background(), logger)
	}

	goOffline()
	client.heartbeatRuntime(runtime.Token, "test")
	second := client.claimRun(runtime.Token)
	if second.Attempt != 2 {
		t.Fatalf("reconnect attempt = %d, want 2", second.Attempt)
	}

	goOffline()
	client.heartbeatRuntime(runtime.Token, "test")
	detail := client.getIssue(workspace.ID, issue.Issue.ID)
	reason := ""
	if detail.Turns[0].WaitingReason != nil {
		reason = *detail.Turns[0].WaitingReason
	}
	if detail.Turns[0].State != "waiting" || reason != "agent_failed" {
		t.Fatalf("turn after exhausted attempts = %s/%s", detail.Turns[0].State, reason)
	}
	var queued int
	if err := env.store.Pool.QueryRow(context.Background(), `
		SELECT count(*) FROM runs WHERE turn_id = $1::uuid AND status = 'queued'
	`, detail.Turns[0].ID).Scan(&queued); err != nil {
		t.Fatal(err)
	}
	if queued != 0 {
		t.Fatalf("exhausted turn still has %d queued runs", queued)
	}
	_ = first
}
