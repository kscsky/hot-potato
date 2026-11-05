package httpapi

import (
	"bufio"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"hotpotato/api/internal/service"
)

func addMember(t *testing.T, env *testEnv, workspaceID, userID, role string) {
	t.Helper()
	if err := env.store.CreateMembership(
		context.Background(), env.store.Pool, workspaceID, userID, role,
	); err != nil {
		t.Fatal(err)
	}
}

func TestCommentLifecycleAndSSE(t *testing.T) {
	env := newTestEnv(t)
	owner := env.client()
	me := owner.register("comments-owner@example.com")
	workspace := owner.createWorkspace("Comments Lab", "comments-lab")
	issue := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "Discuss the handoff",
		Turns: []createTurnRequest{{HolderKind: "member", HolderID: me.User.ID, Title: "Review"}},
	}, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	url := owner.base + "/api/workspaces/" + workspace.ID + "/issues/" + issue.Issue.ID + "/events"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := owner.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	scanner := bufio.NewScanner(res.Body)
	if snapshot := readSSEData(t, scanner); snapshot["type"] != "snapshot" {
		t.Fatalf("snapshot = %v", snapshot["type"])
	}

	var comment commentDTO
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/comments",
		map[string]any{"body": "第一条评论"}, owner.csrf, nil, http.StatusCreated, &comment)
	if comment.AuthorKind != "user" || comment.AuthorLabel != "Test User" {
		t.Fatalf("comment author = %+v", comment)
	}
	event := readSSEData(t, scanner)
	if event["type"] != "comment.created" {
		t.Fatalf("comment SSE event = %v", event["type"])
	}

	var edited commentDTO
	owner.do("PATCH",
		"/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/comments/"+comment.ID,
		map[string]any{"body": "已编辑的评论"}, owner.csrf, nil, http.StatusOK, &edited)
	if edited.EditedAt == nil || edited.Body != "已编辑的评论" {
		t.Fatalf("edited comment = %+v", edited)
	}

	member := env.client()
	memberMe := member.register("comments-member@example.com")
	addMember(t, env, workspace.ID, memberMe.User.ID, "member")

	forbidden := member.do("PATCH",
		"/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/comments/"+comment.ID,
		map[string]any{"body": "not mine"}, member.csrf, nil, http.StatusForbidden, nil)
	if forbidden == nil || forbidden.Code != "forbidden" {
		t.Fatalf("other author edit = %+v", forbidden)
	}

	var memberComment commentDTO
	member.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/comments",
		map[string]any{"body": "成员评论"}, member.csrf, nil, http.StatusCreated, &memberComment)
	owner.do("DELETE",
		"/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/comments/"+memberComment.ID,
		nil, owner.csrf, nil, http.StatusOK, nil)

	var list commentsResponse
	owner.do("GET", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/comments",
		nil, "", nil, http.StatusOK, &list)
	if len(list.Comments) != 1 || list.Comments[0].ID != comment.ID {
		t.Fatalf("comments after delete = %+v", list.Comments)
	}

	empty := owner.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/comments",
		map[string]any{"body": "   "}, owner.csrf, nil, http.StatusBadRequest, nil)
	if empty == nil || empty.Fields["body"] == "" {
		t.Fatalf("empty comment = %+v", empty)
	}
	tooLong := owner.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/comments",
		map[string]any{"body": strings.Repeat("x", 8001)}, owner.csrf, nil, http.StatusBadRequest, nil)
	if tooLong == nil || tooLong.Fields["body"] == "" {
		t.Fatalf("long comment = %+v", tooLong)
	}

	var export service.DataExport
	owner.do("GET", "/api/account/export", nil, "", nil, http.StatusOK, &export)
	found := false
	for _, item := range export.Comments {
		if item.ID == comment.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("comment missing from account export: %+v", export.Comments)
	}
}

func TestAgentCommentsRespectLeaseRedactionAndRateLimit(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("agent-comment@example.com")
	workspace := client.createWorkspace("Agent Comments", "agent-comments")
	runtime := client.createRuntime(workspace.ID, "本机")
	agent := client.createBoundAgent(workspace.ID, "Mash", runtime.Runtime.ID)
	client.createIssue(workspace.ID, createIssueRequest{
		Title: "Agent comments",
		Turns: []createTurnRequest{{HolderKind: "agent", HolderID: agent.ID, Title: "Run"}},
	}, nil)
	client.heartbeatRuntime(runtime.Token, "test")
	claim := client.claimRun(runtime.Token)

	stale := client.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/comments",
		runtime.Token, map[string]any{
			"lease_id": "00000000-0000-4000-8000-000000000000",
			"body":     "wrong lease",
		}, http.StatusConflict, nil)
	if stale == nil || stale.Code != "stale_lease" {
		t.Fatalf("stale lease comment = %+v", stale)
	}

	var comment commentDTO
	client.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/comments",
		runtime.Token, map[string]any{
			"lease_id": claim.LeaseID,
			"body":     "正在检查 Authorization: Bearer abcdef123456 和 postgres://user:pass@db/x",
		}, http.StatusCreated, &comment)
	if comment.AuthorKind != "agent" || comment.AuthorLabel != "Mash" {
		t.Fatalf("agent comment = %+v", comment)
	}
	for _, leaked := range []string{"abcdef123456", "postgres://"} {
		if strings.Contains(comment.Body, leaked) {
			t.Fatalf("agent comment leaked %q: %s", leaked, comment.Body)
		}
	}

	client.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/complete", runtime.Token,
		map[string]any{
			"lease_id": claim.LeaseID,
			"result": map[string]any{
				"delivered": "完成", "summary": "完成了。", "next_brief": "",
			},
		}, http.StatusOK, nil)
	after := client.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/comments",
		runtime.Token, map[string]any{
			"lease_id": claim.LeaseID, "body": "太晚了",
		}, http.StatusConflict, nil)
	if after == nil || after.Code != "run_state_changed" {
		t.Fatalf("comment after completion = %+v", after)
	}

	second := client.createIssue(workspace.ID, createIssueRequest{
		Title: "Agent comment rate",
		Turns: []createTurnRequest{{HolderKind: "agent", HolderID: agent.ID, Title: "Run"}},
	}, nil)
	client.heartbeatRuntime(runtime.Token, "test")
	secondClaim := client.claimRun(runtime.Token)
	_ = second
	for i := 0; i < 10; i++ {
		client.daemonJSON("POST", "/api/daemon/runs/"+secondClaim.RunID+"/comments",
			runtime.Token, map[string]any{
				"lease_id": secondClaim.LeaseID, "body": "进行中",
			}, http.StatusCreated, nil)
	}
	limited := client.daemonJSON("POST", "/api/daemon/runs/"+secondClaim.RunID+"/comments",
		runtime.Token, map[string]any{
			"lease_id": secondClaim.LeaseID, "body": "第十一条",
		}, http.StatusTooManyRequests, nil)
	if limited == nil || limited.Code != "rate_limited" {
		t.Fatalf("rate limit = %+v", limited)
	}
}

func TestInboxAggregatesActionableTurns(t *testing.T) {
	env := newTestEnv(t)
	owner := env.client()
	owner.register("inbox-owner@example.com")
	workspace := owner.createWorkspace("Inbox Lab", "inbox-lab")

	member := env.client()
	memberMe := member.register("inbox-member@example.com")
	addMember(t, env, workspace.ID, memberMe.User.ID, "member")

	owner.createIssue(workspace.ID, createIssueRequest{
		Title: "Mine for member",
		Turns: []createTurnRequest{{HolderKind: "member", HolderID: memberMe.User.ID, Title: "Act"}},
	}, nil)

	offlineRuntime := owner.createRuntime(workspace.ID, "离线机器")
	offlineAgent := owner.createBoundAgent(workspace.ID, "Offline Bot", offlineRuntime.Runtime.ID)
	owner.createIssue(workspace.ID, createIssueRequest{
		Title: "Offline run",
		Turns: []createTurnRequest{{HolderKind: "agent", HolderID: offlineAgent.ID, Title: "Run"}},
	}, nil)

	failRuntime := owner.createRuntime(workspace.ID, "失败机器")
	failedAgent := owner.createBoundAgent(workspace.ID, "Failing Bot", failRuntime.Runtime.ID)
	owner.createIssue(workspace.ID, createIssueRequest{
		Title: "Failed run",
		Turns: []createTurnRequest{{HolderKind: "agent", HolderID: failedAgent.ID, Title: "Run"}},
	}, nil)
	owner.heartbeatRuntime(failRuntime.Token, "test")
	claim := owner.claimRun(failRuntime.Token)
	owner.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/fail", failRuntime.Token,
		map[string]any{
			"lease_id": claim.LeaseID, "error_code": "cli_exit",
			"error_message": "failed", "outcome": "failed",
		}, http.StatusOK, nil)

	env.startWorker(instantRunner{})
	mockAgent := owner.createAgent(workspace.ID, "Mock Bot")
	reviewIssue := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "Review run",
		Turns: []createTurnRequest{{HolderKind: "agent", HolderID: mockAgent.ID, Title: "Run"}},
	}, nil)
	owner.waitForTurn(workspace.ID, reviewIssue.Issue.ID, reviewIssue.Turns[0].ID, "review")

	var ownerInbox inboxResponse
	owner.do("GET", "/api/workspaces/"+workspace.ID+"/inbox", nil, "", nil, http.StatusOK, &ownerInbox)
	if ownerInbox.Counts["review"] != 1 || ownerInbox.Counts["failed"] != 1 ||
		ownerInbox.Counts["offline"] != 1 || ownerInbox.Counts["mine"] != 0 {
		t.Fatalf("owner inbox counts = %+v", ownerInbox.Counts)
	}
	for _, item := range ownerInbox.Items {
		if item.IssueTitle == "Mine for member" {
			t.Fatalf("owner should not see another member's mine item: %+v", item)
		}
	}

	var memberInbox inboxResponse
	member.do("GET", "/api/workspaces/"+workspace.ID+"/inbox", nil, "", nil, http.StatusOK, &memberInbox)
	if memberInbox.Counts["mine"] != 1 || memberInbox.Counts["review"] != 0 ||
		memberInbox.Counts["failed"] != 0 || memberInbox.Counts["offline"] != 0 {
		t.Fatalf("member inbox counts = %+v", memberInbox.Counts)
	}
	if len(memberInbox.Items) != 1 || memberInbox.Items[0].IssueTitle != "Mine for member" {
		t.Fatalf("member inbox items = %+v", memberInbox.Items)
	}
}

func TestNotificationsDedupeReadAndUserSSE(t *testing.T) {
	env := newTestEnv(t)
	owner := env.client()
	me := owner.register("notify-owner@example.com")
	workspace := owner.createWorkspace("Notify Lab", "notify-lab")
	issue := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "Notify me",
		Turns: []createTurnRequest{{HolderKind: "member", HolderID: me.User.ID, Title: "Review"}},
	}, nil)

	member := env.client()
	memberMe := member.register("notify-member@example.com")
	addMember(t, env, workspace.ID, memberMe.User.ID, "member")

	member.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/comments",
		map[string]any{"body": "看看这个"}, member.csrf, nil, http.StatusCreated, nil)
	member.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/comments",
		map[string]any{"body": "再补充一句"}, member.csrf, nil, http.StatusCreated, nil)

	var list notificationsResponse
	owner.do("GET", "/api/me/notifications?workspace_id="+workspace.ID+"&unread=true",
		nil, "", nil, http.StatusOK, &list)
	commentNotifications := 0
	for _, item := range list.Notifications {
		if item.Kind == "comment_created" {
			commentNotifications++
		}
	}
	if commentNotifications != 1 || list.Unread != 1 {
		t.Fatalf("comment notifications = %d unread=%d (%+v)",
			commentNotifications, list.Unread, list.Notifications)
	}

	owner.do("POST", "/api/me/notifications/"+list.Notifications[0].ID+"/read",
		nil, owner.csrf, nil, http.StatusOK, nil)
	var afterRead notificationsResponse
	owner.do("GET", "/api/me/notifications?workspace_id="+workspace.ID,
		nil, "", nil, http.StatusOK, &afterRead)
	if afterRead.Unread != 0 {
		t.Fatalf("unread after read = %d", afterRead.Unread)
	}

	owner.do("POST",
		"/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/turns/"+issue.Turns[0].ID+"/assign",
		map[string]any{"holder_kind": "member", "holder_id": memberMe.User.ID},
		owner.csrf, nil, http.StatusOK, nil)
	var memberList notificationsResponse
	member.do("GET", "/api/me/notifications?workspace_id="+workspace.ID+"&unread=true",
		nil, "", nil, http.StatusOK, &memberList)
	foundAssigned := false
	for _, item := range memberList.Notifications {
		if item.Kind == "turn_assigned" {
			foundAssigned = true
		}
	}
	if !foundAssigned {
		t.Fatalf("turn assignment notification missing: %+v", memberList.Notifications)
	}

	env.startWorker(instantRunner{})
	mockAgent := owner.createAgent(workspace.ID, "Notify Mock")
	reviewIssue := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "Review notification",
		Turns: []createTurnRequest{{HolderKind: "agent", HolderID: mockAgent.ID, Title: "Run"}},
	}, nil)
	owner.waitForTurn(workspace.ID, reviewIssue.Issue.ID, reviewIssue.Turns[0].ID, "review")

	failRuntime := owner.createRuntime(workspace.ID, "通知失败机器")
	failAgent := owner.createBoundAgent(workspace.ID, "Notify Fail", failRuntime.Runtime.ID)
	owner.createIssue(workspace.ID, createIssueRequest{
		Title: "Failure notification",
		Turns: []createTurnRequest{{HolderKind: "agent", HolderID: failAgent.ID, Title: "Run"}},
	}, nil)
	owner.heartbeatRuntime(failRuntime.Token, "test")
	failClaim := owner.claimRun(failRuntime.Token)
	owner.daemonJSON("POST", "/api/daemon/runs/"+failClaim.RunID+"/fail", failRuntime.Token,
		map[string]any{
			"lease_id": failClaim.LeaseID, "error_code": "cli_exit",
			"error_message": "failed", "outcome": "failed",
		}, http.StatusOK, nil)

	var all notificationsResponse
	owner.do("GET", "/api/me/notifications?workspace_id="+workspace.ID,
		nil, "", nil, http.StatusOK, &all)
	kinds := map[string]bool{}
	for _, item := range all.Notifications {
		kinds[item.Kind] = true
	}
	if !kinds["review_ready"] || !kinds["run_failed"] || !kinds["comment_created"] {
		t.Fatalf("notification kinds = %+v (%+v)", kinds, all.Notifications)
	}
	owner.do("POST", "/api/me/notifications/read-all?workspace_id="+workspace.ID,
		nil, owner.csrf, nil, http.StatusOK, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	url := owner.base + "/api/me/events"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := owner.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	scanner := bufio.NewScanner(res.Body)
	snapshot := readSSEData(t, scanner)
	if snapshot["type"] != "snapshot" {
		t.Fatalf("user SSE snapshot = %v", snapshot)
	}

	newIssue := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "SSE comment",
		Turns: []createTurnRequest{{HolderKind: "member", HolderID: me.User.ID, Title: "Review"}},
	}, nil)
	member.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+newIssue.Issue.ID+"/comments",
		map[string]any{"body": "实时通知"}, member.csrf, nil, http.StatusCreated, nil)
	event := readSSEData(t, scanner)
	if event["type"] != "notification.created" && event["type"] != "inbox.updated" {
		t.Fatalf("user SSE event = %v", event)
	}
}
