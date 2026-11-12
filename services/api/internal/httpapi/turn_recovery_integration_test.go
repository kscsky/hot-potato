package httpapi

import (
	"net/http"
	"testing"
)

func TestReturnTurnSendsHandoffBackWithReason(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("return@example.com")
	workspace := client.createWorkspace("Return Lab", "return-lab")
	runtime := client.createRuntime(workspace.ID, "本机")
	agent := client.createBoundAgent(workspace.ID, "Mash", runtime.Runtime.ID)
	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "审核退回路线",
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: agent.ID, Title: "执行"},
		},
	}, nil)
	client.heartbeatRuntime(runtime.Token, "test")
	claim := client.claimRun(runtime.Token)
	client.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/complete", runtime.Token,
		map[string]any{
			"lease_id": claim.LeaseID,
			"result": map[string]any{
				"delivered": "初稿", "summary": "第一版交付。", "next_brief": "",
			},
		}, http.StatusOK, nil)
	review := client.getIssue(workspace.ID, issue.Issue.ID)
	if review.Turns[0].State != "review" {
		t.Fatalf("turn state = %s, want review", review.Turns[0].State)
	}

	empty := client.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+
		"/turns/"+issue.Turns[0].ID+"/return", returnTurnRequest{Reason: "  ", Resume: true},
		client.csrf, nil, http.StatusBadRequest, nil)
	if empty == nil {
		t.Fatal("empty reason should be rejected")
	}

	var returned issueDetailDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+
		"/turns/"+issue.Turns[0].ID+"/return",
		returnTurnRequest{Reason: "摘要太空泛，请补充数据。", Resume: true},
		client.csrf, nil, http.StatusOK, &returned)
	if returned.Turns[0].State != "running" {
		t.Fatalf("turn after return = %s, want running", returned.Turns[0].State)
	}
	handoff := returned.Turns[0].Handoff
	if handoff == nil || handoff.ReturnedReason != "摘要太空泛，请补充数据。" ||
		handoff.ReturnedAt == nil || handoff.ReturnedBy == nil {
		t.Fatalf("returned handoff = %+v", handoff)
	}
	if returned.LatestRun == nil || returned.LatestRun.Status != "queued" ||
		returned.LatestRun.ResumeMode != "resume" ||
		returned.LatestRun.ResumeFromRunID == nil ||
		*returned.LatestRun.ResumeFromRunID != claim.RunID {
		t.Fatalf("resume run = %+v", returned.LatestRun)
	}

	resumed := client.claimRun(runtime.Token)
	if resumed.Resume == nil || resumed.Resume.Mode != "resume" ||
		resumed.Resume.FromRunID != claim.RunID {
		t.Fatalf("claim resume = %+v", resumed.Resume)
	}
	if reason, _ := resumed.Resume.Context["returned_reason"].(string); reason != "摘要太空泛，请补充数据。" {
		t.Fatalf("resume context = %+v", resumed.Resume.Context)
	}
	if kind, _ := resumed.Resume.Context["kind"].(string); kind != "return" {
		t.Fatalf("resume kind = %v", kind)
	}
}

func TestRetryTurnResumesFailedRun(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("retry@example.com")
	workspace := client.createWorkspace("Retry Lab", "retry-lab")
	runtime := client.createRuntime(workspace.ID, "本机")
	agent := client.createBoundAgent(workspace.ID, "Mash", runtime.Runtime.ID)
	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "失败重试路线",
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: agent.ID, Title: "执行"},
		},
	}, nil)
	client.heartbeatRuntime(runtime.Token, "test")

	// Exhaust both attempts so the turn lands in agent_failed. The retry is
	// queued with a 5s backoff, so claim with a longer long-poll window.
	claimWithBackoff := func() daemonClaimResponse {
		var claim daemonClaimResponse
		client.daemonJSON("GET", "/api/daemon/runs/claim?wait=8s", runtime.Token,
			nil, http.StatusOK, &claim)
		if claim.RunID == "" {
			t.Fatal("daemon claim returned no run")
		}
		return claim
	}
	for attempt := 0; attempt < 2; attempt++ {
		claim := claimWithBackoff()
		// The first failure must be retryable so the run is requeued; the
		// second exhausts max_attempts and lands the turn in agent_failed.
		code := "transport_reset"
		if attempt == 1 {
			code = "cli_exit"
		}
		client.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/fail", runtime.Token,
			map[string]any{
				"lease_id": claim.LeaseID, "error_code": code,
				"error_message": "CLI 退出码 1",
			}, http.StatusOK, nil)
	}
	waiting := client.getIssue(workspace.ID, issue.Issue.ID)
	if waiting.Turns[0].State != "waiting" ||
		waiting.Turns[0].WaitingReason == nil ||
		*waiting.Turns[0].WaitingReason != "agent_failed" {
		t.Fatalf("expected agent_failed, got %s/%v",
			waiting.Turns[0].State, waiting.Turns[0].WaitingReason)
	}

	var retried issueDetailDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+
		"/turns/"+issue.Turns[0].ID+"/retry",
		retryTurnRequest{Resume: true, Note: "临时网络问题，直接续跑。"},
		client.csrf, nil, http.StatusOK, &retried)
	if retried.Turns[0].State != "running" {
		t.Fatalf("turn after retry = %s, want running", retried.Turns[0].State)
	}
	if retried.LatestRun == nil || retried.LatestRun.Status != "queued" ||
		retried.LatestRun.ResumeMode != "resume" ||
		retried.LatestRun.ResumeFromRunID == nil {
		t.Fatalf("retry run = %+v", retried.LatestRun)
	}

	claim := client.claimRun(runtime.Token)
	if claim.Resume == nil || claim.Resume.Mode != "resume" {
		t.Fatalf("claim resume = %+v", claim.Resume)
	}
	if note, _ := claim.Resume.Context["note"].(string); note != "临时网络问题，直接续跑。" {
		t.Fatalf("retry context = %+v", claim.Resume.Context)
	}
	if code, _ := claim.Resume.Context["error_code"].(string); code != "cli_exit" {
		t.Fatalf("retry context error = %+v", claim.Resume.Context)
	}

	// A second retry while running is a conflict, and a fresh retry after
	// another failure drops the resume link.
	conflict := client.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+
		"/turns/"+issue.Turns[0].ID+"/retry", retryTurnRequest{Resume: true},
		client.csrf, nil, http.StatusConflict, nil)
	if conflict == nil || conflict.Code != "turn_not_failed" {
		t.Fatalf("running retry = %+v", conflict)
	}
}

func TestReturnTurnRequiresReviewState(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("return-state@example.com")
	workspace := client.createWorkspace("Return State", "return-state-lab")
	agent := client.createBoundAgent(workspace.ID, "Mash", client.createRuntime(workspace.ID, "本机").Runtime.ID)
	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "状态校验",
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: agent.ID, Title: "执行"},
		},
	}, nil)
	conflict := client.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+
		"/turns/"+issue.Turns[0].ID+"/return",
		returnTurnRequest{Reason: "还没审核不能退回。", Resume: false},
		client.csrf, nil, http.StatusConflict, nil)
	if conflict == nil {
		t.Fatal("return outside review should be rejected")
	}
}
