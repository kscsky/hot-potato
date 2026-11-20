package httpapi

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// TestClarificationPerTurnFlow walks the full pre-execution clarification
// loop on a two-leg agent relay: preflight questions, answers, confirmation,
// per-turn session isolation, confirmed context injection into the run claim,
// and previous-handoff chaining into the next turn's preflight.
func TestClarificationPerTurnFlow(t *testing.T) {
	env := newTestEnv(t)
	env.issues.MockEnabled = false
	client := env.client()
	client.register("clarify@example.com")
	workspace := client.createWorkspace("Clarify Lab", "clarify-lab")
	runtime := client.createRuntime(workspace.ID, "本机")
	agentA := client.createBoundAgent(workspace.ID, "订单助手", runtime.Runtime.ID)
	agentB := client.createBoundAgent(workspace.ID, "库存助手", runtime.Runtime.ID)
	client.heartbeatRuntime(runtime.Token, "clarify-test")

	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "电商改造",
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: agentA.ID, Title: "订单模块"},
			{HolderKind: "agent", HolderID: agentB.ID, Title: "库存模块"},
		},
	}, nil)
	turn1 := issue.Turns[0]
	turn2 := issue.Turns[1]
	if turn1.State != "waiting" ||
		turn1.WaitingReason == nil || *turn1.WaitingReason != "needs_start" {
		t.Fatalf("turn1 = %q reason %v, want waiting/needs_start", turn1.State, turn1.WaitingReason)
	}
	if issue.LatestRun != nil {
		t.Fatalf("needs_start turn must not create a run: %+v", issue.LatestRun)
	}

	startURL := "/api/workspaces/" + workspace.ID + "/issues/" + issue.Issue.ID + "/clarification"
	// 承接人有在线运行时，创建后预检自动发起，无需手动点开始。
	var session clarificationResponse
	client.do("GET", startURL+"?turn_id="+turn1.ID, nil, "", nil, http.StatusOK, &session)
	if session.Clarification == nil || session.Clarification.Status != "checking" ||
		session.Clarification.TurnID != turn1.ID {
		t.Fatalf("auto-started session = %+v", session.Clarification)
	}

	// 重复开始同一棒的澄清要冲突。
	client.do("POST", startURL+"/start", map[string]any{
		"turn_id": turn1.ID, "runtime_id": runtime.Runtime.ID,
	}, client.csrf, nil, http.StatusConflict, nil)

	var claim daemonClaimResponse
	client.daemonJSON("GET", "/api/daemon/runs/claim?wait=1s", runtime.Token,
		nil, http.StatusOK, &claim)
	if claim.Mode != "invocation" || claim.Intent != "clarify" || claim.InvocationID == nil {
		t.Fatalf("claim = mode %q intent %q", claim.Mode, claim.Intent)
	}
	if claim.Turn.ID != turn1.ID || len(claim.Clarification) == 0 {
		t.Fatalf("clarify claim turn/clarification = %+v", claim.Turn)
	}

	client.daemonJSON("POST", "/api/daemon/invocations/"+*claim.InvocationID+"/complete",
		runtime.Token, map[string]any{
			"lease_id": claim.LeaseID,
			"result": map[string]any{
				"clarify": map[string]any{
					"status": "questions", "message": "需要先对齐范围",
					"questions": []map[string]any{{
						"id": "q1", "kind": "single",
						"text": "改造范围只含订单模块吗？", "why": "决定本棒边界",
						"options": []string{"只含订单", "订单加支付"},
					}},
				},
			},
		}, http.StatusOK, nil)

	var asking clarificationResponse
	client.do("GET", startURL+"?turn_id="+turn1.ID, nil, "", nil, http.StatusOK, &asking)
	if asking.Clarification == nil || asking.Clarification.Status != "questions" ||
		len(asking.Clarification.Questions) != 1 {
		t.Fatalf("questions session = %+v", asking.Clarification)
	}
	// 第 2 棒还没有会话。
	var none clarificationResponse
	client.do("GET", startURL+"?turn_id="+turn2.ID, nil, "", nil, http.StatusOK, &none)
	if none.Clarification != nil {
		t.Fatalf("turn2 session should be empty, got %+v", none.Clarification)
	}

	var answered clarificationResponse
	client.do("POST", startURL+"/answers", map[string]any{
		"answers": []map[string]any{{"question_id": "q1", "values": []string{"只含订单"}}},
	}, client.csrf, nil, http.StatusOK, &answered)
	if answered.Clarification == nil || answered.Clarification.Status != "checking" ||
		answered.Clarification.Round != 2 {
		t.Fatalf("answered session = %+v", answered.Clarification)
	}

	var claim2 daemonClaimResponse
	client.daemonJSON("GET", "/api/daemon/runs/claim?wait=1s", runtime.Token,
		nil, http.StatusOK, &claim2)
	if claim2.Intent != "clarify" || claim2.InvocationID == nil {
		t.Fatalf("round2 claim = mode %q intent %q", claim2.Mode, claim2.Intent)
	}
	client.daemonJSON("POST", "/api/daemon/invocations/"+*claim2.InvocationID+"/complete",
		runtime.Token, map[string]any{
			"lease_id": claim2.LeaseID,
			"result": map[string]any{
				"clarify": map[string]any{
					"status": "ready", "message": "需求已清楚",
					"understanding": map[string]any{
						"task": "只改造订单模块",
						"decisions": []map[string]any{{
							"from": "q1", "text": "范围限订单模块",
						}},
						"plan": []string{"交付订单服务"}, "risks": []string{},
					},
					"assumptions": []string{"库存接口已存在"},
				},
			},
		}, http.StatusOK, nil)

	var ready clarificationResponse
	client.do("GET", startURL+"?turn_id="+turn1.ID, nil, "", nil, http.StatusOK, &ready)
	if ready.Clarification == nil || ready.Clarification.Status != "confirm" ||
		ready.Clarification.Understanding == nil ||
		ready.Clarification.Understanding.Task != "只改造订单模块" {
		t.Fatalf("ready session = %+v", ready.Clarification)
	}

	client.do("POST", startURL+"/confirm", nil, client.csrf, nil, http.StatusOK, nil)
	client.waitForTurn(workspace.ID, issue.Issue.ID, turn1.ID, "running")
	runs := client.userRuns(workspace.ID, issue.Issue.ID)
	if len(runs.Runs) != 1 || runs.Runs[0].Status != "queued" {
		t.Fatalf("runs after confirm = %+v", runs.Runs)
	}

	// 确认后的澄清会话要注入本棒的 run 上下文。
	runClaim := client.claimRun(runtime.Token)
	if runClaim.Mode != "turn" || !strings.Contains(string(runClaim.Clarification), "只改造订单模块") {
		t.Fatalf("run claim clarification = %s", runClaim.Clarification)
	}

	client.daemonJSON("POST", "/api/daemon/runs/"+runClaim.RunID+"/complete", runtime.Token,
		map[string]any{
			"lease_id": runClaim.LeaseID,
			"result": map[string]any{
				"delivered": "订单模块完成", "summary": "订单服务已交付。",
				"next_brief": "库存模块请复用订单的仓储层。",
			},
		}, http.StatusOK, nil)
	client.approve(workspace.ID, issue.Issue.ID, turn1.ID)

	// 手动开始模式下，第 2 棒批准后停在 needs_start，而不是自动开跑。
	detail := client.getIssue(workspace.ID, issue.Issue.ID)
	var second *turnDTO
	for index := range detail.Turns {
		if detail.Turns[index].ID == turn2.ID {
			second = &detail.Turns[index]
		}
	}
	if second == nil || second.State != "waiting" ||
		second.WaitingReason == nil || *second.WaitingReason != "needs_start" {
		t.Fatalf("turn2 after approve = %+v, want waiting/needs_start", second)
	}

	// 第 2 棒批准后自动开自己的澄清会话，不与第 1 棒冲突。
	client.do("POST", startURL+"/start", map[string]any{
		"turn_id": turn2.ID, "runtime_id": runtime.Runtime.ID,
	}, client.csrf, nil, http.StatusConflict, nil)
	var session2 clarificationResponse
	client.do("GET", startURL+"?turn_id="+turn2.ID, nil, "", nil, http.StatusOK, &session2)
	if session2.Clarification == nil || session2.Clarification.TurnID != turn2.ID ||
		session2.Clarification.Status != "checking" {
		t.Fatalf("turn2 session = %+v", session2.Clarification)
	}
	// 第 1 棒的会话独立存档，仍是 confirmed。
	var archived clarificationResponse
	client.do("GET", startURL+"?turn_id="+turn1.ID, nil, "", nil, http.StatusOK, &archived)
	if archived.Clarification == nil || archived.Clarification.Status != "confirmed" {
		t.Fatalf("turn1 archived session = %+v", archived.Clarification)
	}

	// 第 2 棒的预检要带上第 1 棒已验收的交付。
	var claim3 daemonClaimResponse
	client.daemonJSON("GET", "/api/daemon/runs/claim?wait=1s", runtime.Token,
		nil, http.StatusOK, &claim3)
	if claim3.Intent != "clarify" || claim3.Turn.ID != turn2.ID {
		t.Fatalf("turn2 clarify claim = mode %q turn %q", claim3.Mode, claim3.Turn.ID)
	}
	if claim3.PreviousHandoff == nil ||
		!strings.Contains(claim3.PreviousHandoff.Summary, "订单服务已交付") {
		t.Fatalf("turn2 preflight previous handoff = %+v", claim3.PreviousHandoff)
	}
}

// TestClarificationFailSkip covers the escape hatch after a failed preflight:
// the session moves to failed, then the user can still skip and start the turn.
func TestClarificationFailSkip(t *testing.T) {
	env := newTestEnv(t)
	env.issues.MockEnabled = false
	client := env.client()
	client.register("clarify-fail@example.com")
	workspace := client.createWorkspace("Fail Lab", "fail-lab")
	runtime := client.createRuntime(workspace.ID, "本机")
	agent := client.createBoundAgent(workspace.ID, "订单助手", runtime.Runtime.ID)
	client.heartbeatRuntime(runtime.Token, "clarify-fail-test")

	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "失败的预检",
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: agent.ID, Title: "订单模块"},
		},
	}, nil)
	turn := issue.Turns[0]

	startURL := "/api/workspaces/" + workspace.ID + "/issues/" + issue.Issue.ID + "/clarification"
	// 承接人有在线运行时，预检自动发起。
	var session clarificationResponse
	client.do("GET", startURL+"?turn_id="+turn.ID, nil, "", nil, http.StatusOK, &session)
	if session.Clarification == nil || session.Clarification.Status != "checking" {
		t.Fatalf("auto-started session = %+v", session.Clarification)
	}

	var claim daemonClaimResponse
	client.daemonJSON("GET", "/api/daemon/runs/claim?wait=1s", runtime.Token,
		nil, http.StatusOK, &claim)
	if claim.Intent != "clarify" || claim.InvocationID == nil {
		t.Fatalf("claim = mode %q intent %q", claim.Mode, claim.Intent)
	}

	client.daemonJSON("POST", "/api/daemon/invocations/"+*claim.InvocationID+"/fail",
		runtime.Token, map[string]any{
			"lease_id":      claim.LeaseID,
			"error_code":    "cli_exit",
			"error_message": "预检进程退出",
			"outcome":       "failed",
			"failure_class": "infra", "failure_subtype": "网关错误 502",
		}, http.StatusOK, nil)

	var failed clarificationResponse
	client.do("GET", startURL+"?turn_id="+turn.ID, nil, "", nil, http.StatusOK, &failed)
	if failed.Clarification == nil || failed.Clarification.Status != "failed" ||
		failed.Clarification.Error == "" {
		t.Fatalf("failed session = %+v", failed.Clarification)
	}
	if failed.Clarification.FailureClass != "infra" ||
		failed.Clarification.FailureSubtype != "网关错误 502" {
		t.Fatalf("failed session classification = %q/%q",
			failed.Clarification.FailureClass, failed.Clarification.FailureSubtype)
	}

	// 确认按钮在 failed 状态下仍不可用。
	client.do("POST", startURL+"/confirm", nil, client.csrf, nil, http.StatusConflict, nil)

	// 跳过预检后任务开始执行。
	client.do("POST", startURL+"/skip", nil, client.csrf, nil, http.StatusOK, nil)
	client.waitForTurn(workspace.ID, issue.Issue.ID, turn.ID, "running")

	var skipped clarificationResponse
	client.do("GET", startURL+"?turn_id="+turn.ID, nil, "", nil, http.StatusOK, &skipped)
	if skipped.Clarification == nil || skipped.Clarification.Status != "skipped" {
		t.Fatalf("skipped session = %+v", skipped.Clarification)
	}
	// 已结束的会话不能再次跳过。
	client.do("POST", startURL+"/skip", nil, client.csrf, nil, http.StatusConflict, nil)
}

// TestClarificationRoundCap forces a session to its last round and verifies the
// daemon can no longer open another question round: overflow questions are
// folded into assumptions and the session lands on the confirmation step.
func TestClarificationRoundCap(t *testing.T) {
	env := newTestEnv(t)
	env.issues.MockEnabled = false
	client := env.client()
	client.register("clarify-cap@example.com")
	workspace := client.createWorkspace("Cap Lab", "cap-lab")
	runtime := client.createRuntime(workspace.ID, "本机")
	agent := client.createBoundAgent(workspace.ID, "订单助手", runtime.Runtime.ID)
	client.heartbeatRuntime(runtime.Token, "clarify-cap-test")

	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "轮次上限",
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: agent.ID, Title: "订单模块"},
		},
	}, nil)
	turn := issue.Turns[0]

	startURL := "/api/workspaces/" + workspace.ID + "/issues/" + issue.Issue.ID + "/clarification"
	// 承接人有在线运行时，预检自动发起。
	var session clarificationResponse
	client.do("GET", startURL+"?turn_id="+turn.ID, nil, "", nil, http.StatusOK, &session)
	if session.Clarification == nil || session.Clarification.Status != "checking" {
		t.Fatalf("auto-started session = %+v", session.Clarification)
	}

	// 直接把会话推到最后一轮。
	if _, err := env.store.Pool.Exec(context.Background(), `
		UPDATE turn_clarifications
		SET session = jsonb_set(session, '{round}', '5')
		WHERE turn_id = $1::uuid
	`, turn.ID); err != nil {
		t.Fatalf("bump round: %v", err)
	}

	var claim daemonClaimResponse
	client.daemonJSON("GET", "/api/daemon/runs/claim?wait=1s", runtime.Token,
		nil, http.StatusOK, &claim)
	if claim.Intent != "clarify" || claim.InvocationID == nil {
		t.Fatalf("claim = mode %q intent %q", claim.Mode, claim.Intent)
	}
	client.daemonJSON("POST", "/api/daemon/invocations/"+*claim.InvocationID+"/complete",
		runtime.Token, map[string]any{
			"lease_id": claim.LeaseID,
			"result": map[string]any{
				"clarify": map[string]any{
					"status": "questions", "message": "还想再确认",
					"questions": []map[string]any{{
						"id": "q1", "kind": "text", "text": "还有什么遗漏？",
					}},
				},
			},
		}, http.StatusOK, nil)

	var capped clarificationResponse
	client.do("GET", startURL+"?turn_id="+turn.ID, nil, "", nil, http.StatusOK, &capped)
	if capped.Clarification == nil || capped.Clarification.Status != "clear" ||
		len(capped.Clarification.Questions) != 0 {
		t.Fatalf("capped session = %+v", capped.Clarification)
	}
	foundAssumption := false
	for _, assumption := range capped.Clarification.Assumptions {
		if strings.Contains(assumption, "还有什么遗漏？") {
			foundAssumption = true
		}
	}
	if !foundAssumption {
		t.Fatalf("overflow question should become an assumption: %+v",
			capped.Clarification.Assumptions)
	}
}

// TestClarificationNoAutoPreflightOffline verifies the parked path: without an
// online runtime the turn stays at needs_start with no session, and manual
// start is rejected until a runtime comes online.
func TestClarificationNoAutoPreflightOffline(t *testing.T) {
	env := newTestEnv(t)
	env.issues.MockEnabled = false
	client := env.client()
	client.register("clarify-offline@example.com")
	workspace := client.createWorkspace("Offline Lab", "offline-lab")
	runtime := client.createRuntime(workspace.ID, "离线机")
	agent := client.createBoundAgent(workspace.ID, "订单助手", runtime.Runtime.ID)

	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "离线任务",
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: agent.ID, Title: "订单模块"},
		},
	}, nil)
	turn := issue.Turns[0]
	if turn.State != "waiting" ||
		turn.WaitingReason == nil || *turn.WaitingReason != "runtime_offline" {
		t.Fatalf("turn = %q reason %v, want waiting/runtime_offline", turn.State, turn.WaitingReason)
	}

	startURL := "/api/workspaces/" + workspace.ID + "/issues/" + issue.Issue.ID + "/clarification"
	var none clarificationResponse
	client.do("GET", startURL+"?turn_id="+turn.ID, nil, "", nil, http.StatusOK, &none)
	if none.Clarification != nil {
		t.Fatalf("offline runtime must not auto-start, got %+v", none.Clarification)
	}
	client.do("POST", startURL+"/start", map[string]any{
		"turn_id": turn.ID, "runtime_id": runtime.Runtime.ID,
	}, client.csrf, nil, http.StatusBadRequest, nil)

	// 运行时上线后：人工任务回到待开始，并自动发起预检。
	client.heartbeatRuntime(runtime.Token, "clarify-offline-test")
	var session clarificationResponse
	client.do("GET", startURL+"?turn_id="+turn.ID, nil, "", nil, http.StatusOK, &session)
	if session.Clarification == nil || session.Clarification.Status != "checking" {
		t.Fatalf("session after runtime recovery = %+v", session.Clarification)
	}
	// 已自动开始，手动点开始要冲突。
	client.do("POST", startURL+"/start", map[string]any{
		"turn_id": turn.ID, "runtime_id": runtime.Runtime.ID,
	}, client.csrf, nil, http.StatusConflict, nil)
}

// TestClarificationRetryKeepsHistory verifies that restarting a failed
// clarification does not discard answered rounds: the history and current
// round are preserved, so the user only retries the failed round.
func TestClarificationRetryKeepsHistory(t *testing.T) {
	env := newTestEnv(t)
	env.issues.MockEnabled = false
	client := env.client()
	client.register("clarify-retry@example.com")
	workspace := client.createWorkspace("Retry Lab", "retry-lab")
	runtime := client.createRuntime(workspace.ID, "本机")
	agent := client.createBoundAgent(workspace.ID, "订单助手", runtime.Runtime.ID)
	client.heartbeatRuntime(runtime.Token, "clarify-retry-test")

	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "多轮澄清",
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: agent.ID, Title: "订单模块"},
		},
	}, nil)
	turn := issue.Turns[0]

	startURL := "/api/workspaces/" + workspace.ID + "/issues/" + issue.Issue.ID + "/clarification"

	// Round 1: model asks a question, user answers.
	var round1 clarificationResponse
	client.do("GET", startURL+"?turn_id="+turn.ID, nil, "", nil, http.StatusOK, &round1)
	if round1.Clarification == nil || round1.Clarification.Status != "checking" {
		t.Fatalf("auto-started session = %+v", round1.Clarification)
	}

	var claim1 daemonClaimResponse
	client.daemonJSON("GET", "/api/daemon/runs/claim?wait=1s", runtime.Token,
		nil, http.StatusOK, &claim1)
	if claim1.Intent != "clarify" || claim1.InvocationID == nil {
		t.Fatalf("round1 claim = %+v", claim1)
	}
	client.daemonJSON("POST", "/api/daemon/invocations/"+*claim1.InvocationID+"/complete",
		runtime.Token, map[string]any{
			"lease_id": claim1.LeaseID,
			"result": map[string]any{
				"clarify": map[string]any{
					"status": "questions", "message": "需要确认范围",
					"questions": []map[string]any{{
						"id": "q1", "kind": "single", "text": "范围只含订单？",
						"why": "决定边界", "options": []string{"是"},
						"allow_model_decide": true,
					}},
				},
			},
		}, http.StatusOK, nil)

	var asking clarificationResponse
	client.do("GET", startURL+"?turn_id="+turn.ID, nil, "", nil, http.StatusOK, &asking)
	if asking.Clarification == nil || asking.Clarification.Status != "questions" {
		t.Fatalf("questions session = %+v", asking.Clarification)
	}

	client.do("POST", startURL+"/answers", map[string]any{
		"answers": []map[string]any{{"question_id": "q1", "values": []string{"是"}}},
	}, client.csrf, nil, http.StatusOK, nil)

	// Round 2: model's preflight process fails (e.g. invalid JSON, crash, timeout).
	var claim2 daemonClaimResponse
	client.daemonJSON("GET", "/api/daemon/runs/claim?wait=1s", runtime.Token,
		nil, http.StatusOK, &claim2)
	if claim2.Intent != "clarify" || claim2.InvocationID == nil {
		t.Fatalf("round2 claim = %+v", claim2)
	}
	client.daemonJSON("POST", "/api/daemon/invocations/"+*claim2.InvocationID+"/fail",
		runtime.Token, map[string]any{
			"lease_id":      claim2.LeaseID,
			"error_code":    "invalid_output",
			"error_message": "model returned no clarify result",
			"outcome":       "failed",
		}, http.StatusOK, nil)

	var failed clarificationResponse
	client.do("GET", startURL+"?turn_id="+turn.ID, nil, "", nil, http.StatusOK, &failed)
	if failed.Clarification == nil || failed.Clarification.Status != "failed" {
		t.Fatalf("failed session = %+v", failed.Clarification)
	}
	if len(failed.Clarification.History) != 1 || failed.Clarification.Round != 2 {
		t.Fatalf("failed session lost context: history=%d round=%d",
			len(failed.Clarification.History), failed.Clarification.Round)
	}

	// Retry: should keep the answered round and restart from round 2.
	client.do("POST", startURL+"/start", map[string]any{
		"turn_id": turn.ID, "runtime_id": runtime.Runtime.ID,
	}, client.csrf, nil, http.StatusOK, nil)

	var retry clarificationResponse
	client.do("GET", startURL+"?turn_id="+turn.ID, nil, "", nil, http.StatusOK, &retry)
	if retry.Clarification == nil || retry.Clarification.Status != "checking" {
		t.Fatalf("retry session = %+v", retry.Clarification)
	}
	if retry.Clarification.Round != 2 || len(retry.Clarification.History) != 1 {
		t.Fatalf("retry session reset: history=%d round=%d",
			len(retry.Clarification.History), retry.Clarification.Round)
	}

	// New invocation completes round 2 successfully.
	var claim3 daemonClaimResponse
	client.daemonJSON("GET", "/api/daemon/runs/claim?wait=1s", runtime.Token,
		nil, http.StatusOK, &claim3)
	if claim3.Intent != "clarify" || claim3.InvocationID == nil {
		t.Fatalf("round2 retry claim = %+v", claim3)
	}
	client.daemonJSON("POST", "/api/daemon/invocations/"+*claim3.InvocationID+"/complete",
		runtime.Token, map[string]any{
			"lease_id": claim3.LeaseID,
			"result": map[string]any{
				"clarify": map[string]any{
					"status": "ready", "message": "需求已清楚",
					"understanding": map[string]any{
						"task": "只含订单模块", "decisions": []map[string]any{{"from": "Q1", "text": "范围限订单"}},
						"plan": []string{"交付订单服务"}, "risks": []string{},
					},
					"assumptions": []string{"库存接口已存在"},
				},
			},
		}, http.StatusOK, nil)

	client.do("POST", startURL+"/confirm", nil, client.csrf, nil, http.StatusOK, nil)
	client.waitForTurn(workspace.ID, issue.Issue.ID, turn.ID, "running")
}
