package httpapi

import (
	"net/http"
	"strconv"
	"testing"
	"time"
)

func (c *apiClient) claimInvocation(token string) daemonClaimResponse {
	c.t.Helper()
	var claim daemonClaimResponse
	c.daemonJSON("GET", "/api/daemon/runs/claim?wait=2s", token, nil, http.StatusOK, &claim)
	if claim.Mode != "invocation" || claim.InvocationID == nil {
		c.t.Fatalf("daemon claim = %+v", claim)
	}
	return claim
}

func TestInvocationPromotionRules(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	me := client.register("promotion@example.com")
	workspace := client.createWorkspace("Promotion Lab", "promotion-lab")
	runtime := client.createRuntime(workspace.ID, "本机")
	agent := client.createBoundAgent(workspace.ID, "Mash", runtime.Runtime.ID)
	client.daemonJSON("POST", "/api/daemon/heartbeat", runtime.Token, map[string]any{
		"version": "promotion-test", "capabilities": map[string]bool{},
		"adapters": []string{"claude"},
	}, http.StatusOK, nil)

	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "升级规则",
		Turns: []createTurnRequest{
			{HolderKind: "member", HolderID: me.User.ID, Title: "人工起草"},
		},
	}, nil)
	sourceTurnID := issue.Turns[0].ID

	var answer commentDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/comments",
		map[string]any{"body": "@Mash 请总结一下当前状态"}, client.csrf, nil,
		http.StatusCreated, &answer)
	if len(answer.Invocations) != 1 {
		t.Fatalf("answer invocations = %+v", answer.Invocations)
	}
	var answerInvocation invocationDTO
	client.do("GET", "/api/workspaces/"+workspace.ID+"/invocations/"+
		answer.Invocations[0].ID, nil, "", nil, http.StatusOK, &answerInvocation)
	if answerInvocation.Intent != "answer" || answerInvocation.PromotionStatus != "none" {
		t.Fatalf("answer invocation = %+v", answerInvocation)
	}
	claim := client.claimInvocation(runtime.Token)
	client.daemonJSON("POST", "/api/daemon/invocations/"+*claim.InvocationID+"/complete",
		runtime.Token, map[string]any{
			"lease_id": claim.LeaseID,
			"result":   map[string]any{"delivered": "状态正常。", "summary": "总结"},
		}, http.StatusOK, nil)
	detail := client.getIssue(workspace.ID, issue.Issue.ID)
	if detail.Turns[0].State != "ready" || len(detail.Turns) != 1 {
		t.Fatalf("answer changed route: %+v", detail.Turns)
	}

	var promote commentDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/comments",
		map[string]any{"body": "@Mash 接手这一棒"}, client.csrf, nil,
		http.StatusCreated, &promote)
	if len(promote.Invocations) != 1 {
		t.Fatalf("promote invocations = %+v warnings = %+v",
			promote.Invocations, promote.MentionWarnings)
	}
	var promoted invocationDTO
	client.do("GET", "/api/workspaces/"+workspace.ID+"/invocations/"+
		promote.Invocations[0].ID, nil, "", nil, http.StatusOK, &promoted)
	if promoted.Intent != "promote_turn" || promoted.PromotionStatus != "pending" ||
		promoted.PromotedTurnID == nil || *promoted.PromotedTurnID != sourceTurnID {
		t.Fatalf("promoted invocation = %+v", promoted)
	}

	claim = client.claimInvocation(runtime.Token)
	client.daemonJSON("POST", "/api/daemon/invocations/"+*claim.InvocationID+"/complete",
		runtime.Token, map[string]any{
			"lease_id": claim.LeaseID,
			"result": map[string]any{
				"delivered":      "已完成起草。",
				"summary":        "完成人工起草，交付下一棒。",
				"next_brief":     "请复核文档。",
				"open_questions": []string{"是否需要法务复核？"},
			},
		}, http.StatusOK, nil)

	detail = client.getIssue(workspace.ID, issue.Issue.ID)
	if len(detail.Turns) != 2 {
		t.Fatalf("promoted turns = %+v", detail.Turns)
	}
	next := detail.Turns[1]
	if detail.Turns[0].State != "done" || next.State != "review" ||
		next.HolderKind != "agent" || next.HolderID != agent.ID {
		t.Fatalf("promoted route = %s", turnStates(detail))
	}
	if next.Handoff == nil || next.Handoff.AcceptedAt != nil ||
		next.Handoff.Summary != "完成人工起草，交付下一棒。" {
		t.Fatalf("promoted handoff = %+v", next.Handoff)
	}
	if detail.Issue.Status != "active" {
		t.Fatalf("issue status = %s", detail.Issue.Status)
	}

	var repeated invocationDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/invocations/"+
		promoted.ID+"/promote", map[string]any{"intent": "promote_turn"},
		client.csrf, nil, http.StatusOK, &repeated)
	if repeated.PromotionStatus != "applied" {
		t.Fatalf("repeated promotion = %+v", repeated)
	}
	if len(client.getIssue(workspace.ID, issue.Issue.ID).Turns) != 2 {
		t.Fatal("repeated promotion created another turn")
	}

	var exhausted commentDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/comments",
		map[string]any{"body": "@Mash 接手这一棒"}, client.csrf, nil,
		http.StatusCreated, &exhausted)
	if len(exhausted.Invocations) != 0 || len(exhausted.MentionWarnings) == 0 {
		t.Fatalf("exhausted promotion = %+v warnings = %+v",
			exhausted.Invocations, exhausted.MentionWarnings)
	}

	client.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+
		"/turns/"+next.ID+"/approve", nil, client.csrf, nil, http.StatusOK, nil)
	detail = client.getIssue(workspace.ID, issue.Issue.ID)
	if detail.Issue.Status != "done" {
		t.Fatalf("approved issue status = %s", detail.Issue.Status)
	}
}

func TestPromotionPermissionAndCreateIssueTrigger(t *testing.T) {
	env := newTestEnv(t)
	owner := env.client()
	ownerMe := owner.register("promotion-owner@example.com")
	workspace := owner.createWorkspace("Promotion Intents", "promotion-intents")
	runtime := owner.createRuntime(workspace.ID, "本机")
	agent := owner.createBoundAgent(workspace.ID, "Mash", runtime.Runtime.ID)
	owner.daemonJSON("POST", "/api/daemon/heartbeat", runtime.Token, map[string]any{
		"version": "promotion-create", "capabilities": map[string]bool{},
		"adapters": []string{"claude"},
	}, http.StatusOK, nil)

	viewer := env.client()
	viewerMe := viewer.register("promotion-viewer@example.com")
	addMember(t, env, workspace.ID, viewerMe.User.ID, "viewer")

	issue := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "权限与新建",
		Turns: []createTurnRequest{
			{HolderKind: "member", HolderID: ownerMe.User.ID, Title: "人工"},
		},
	}, nil)
	var denied commentDTO
	viewer.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/comments",
		map[string]any{"body": "@Mash 接手这一棒"}, viewer.csrf, nil,
		http.StatusCreated, &denied)
	if len(denied.Invocations) != 0 || len(denied.MentionWarnings) != 1 ||
		denied.MentionWarnings[0].Code != "promotion_not_allowed" {
		t.Fatalf("viewer promotion = %+v warnings = %+v",
			denied.Invocations, denied.MentionWarnings)
	}

	var playbook testPlaybook
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/playbooks", map[string]any{
		"name": "外部任务模板",
		"steps": []map[string]any{{
			"title": "处理外部消息", "assignee_kind": "user",
			"assignee_id": ownerMe.User.ID,
		}},
	}, owner.csrf, nil, http.StatusCreated, &playbook)

	var trigger createTriggerResponse
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/trigger-endpoints", map[string]any{
		"name": "新建任务", "issue_id": issue.Issue.ID, "agent_id": agent.ID,
		"prompt_template": "外部请求：{{text}}", "intent": "create_issue",
		"playbook_id": playbook.ID,
	}, owner.csrf, nil, http.StatusCreated, &trigger)
	if trigger.Token == "" || trigger.Endpoint.Intent != "create_issue" ||
		trigger.Endpoint.PlaybookID == nil || *trigger.Endpoint.PlaybookID != playbook.ID {
		t.Fatalf("trigger = %+v", trigger)
	}

	accepted := deliverTrigger(t, owner.base, trigger)
	claim := owner.claimInvocation(runtime.Token)
	owner.daemonJSON("POST", "/api/daemon/invocations/"+*claim.InvocationID+"/complete",
		runtime.Token, map[string]any{
			"lease_id": claim.LeaseID,
			"result": map[string]any{
				"delivered": "已接收外部请求。",
				"summary":   "接收并分析外部请求。",
			},
		}, http.StatusOK, nil)
	var promoted invocationDTO
	owner.do("GET", "/api/workspaces/"+workspace.ID+"/invocations/"+accepted,
		nil, "", nil, http.StatusOK, &promoted)
	if promoted.PromotionStatus != "applied" || promoted.PromotedIssueID == nil {
		t.Fatalf("create issue promotion = %+v", promoted)
	}
	newIssue := owner.getIssue(workspace.ID, *promoted.PromotedIssueID)
	if newIssue.Issue.Title == "" {
		t.Fatalf("new issue = %+v", newIssue.Issue)
	}
	var source issueDetailDTO
	owner.do("GET", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID,
		nil, "", nil, http.StatusOK, &source)
	found := false
	for _, activity := range source.Activities {
		if activity.Verb == "issue.promoted" {
			found = true
		}
	}
	if !found {
		t.Fatalf("source activities missing issue.promoted: %+v", source.Activities)
	}
}

func deliverTrigger(t *testing.T, base string, trigger createTriggerResponse) string {
	t.Helper()
	timestamp := time.Now().Unix()
	payload := []byte(`{"text":"请根据外部请求创建任务","idempotency_key":"promotion-create-1"}`)
	var accepted struct {
		InvocationID string `json:"invocation_id"`
	}
	postSigned(t, base+"/api/triggers/"+trigger.Endpoint.ID,
		map[string]string{
			"X-HotPotato-Timestamp": strconv.FormatInt(timestamp, 10),
			"X-HotPotato-Signature": signTrigger(
				trigger.Token, strconv.FormatInt(timestamp, 10), payload,
			),
		}, payload, http.StatusAccepted, &accepted)
	if accepted.InvocationID == "" {
		t.Fatal("trigger returned no invocation")
	}
	return accepted.InvocationID
}
