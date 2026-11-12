package httpapi

import (
	"net/http"
	"testing"
)

func TestInvocationEventsFlow(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	me := client.register("inv-events@example.com")
	workspace := client.createWorkspace("Invocation Events Lab", "inv-events-lab")
	runtime := client.createRuntime(workspace.ID, "本机")
	client.createBoundAgent(workspace.ID, "Mash", runtime.Runtime.ID)
	client.daemonJSON("POST", "/api/daemon/heartbeat", runtime.Token, map[string]any{
		"version": "test-inv-events", "capabilities": map[string]bool{},
		"adapters": []string{"claude"},
	}, http.StatusOK, nil)

	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "事件实验",
		Turns: []createTurnRequest{
			{HolderKind: "member", HolderID: me.User.ID, Title: "人工"},
		},
	}, nil)

	var comment commentDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/comments",
		map[string]any{"body": "@Mash 请读一下任务"}, client.csrf, nil,
		http.StatusCreated, &comment)
	if len(comment.Invocations) != 1 {
		t.Fatalf("comment invocations = %+v", comment.Invocations)
	}

	var claim daemonClaimResponse
	client.daemonJSON("GET", "/api/daemon/runs/claim?wait=1s", runtime.Token,
		nil, http.StatusOK, &claim)
	if claim.Mode != "invocation" || claim.InvocationID == nil {
		t.Fatalf("claim = %+v", claim)
	}
	invocationID := *claim.InvocationID

	var accepted daemonEventsResponse
	client.daemonJSON("POST", "/api/daemon/invocations/"+invocationID+"/events", runtime.Token,
		map[string]any{
			"lease_id": claim.LeaseID,
			"events": []map[string]any{
				{"seq": 1, "kind": "status", "content": "启动 Agent CLI",
					"payload": map[string]any{"type": "lifecycle", "title": "启动 Agent CLI"}},
				{"seq": 2, "kind": "stdout", "content": "reading ISSUE.md"},
			},
		}, http.StatusOK, &accepted)
	if accepted.Accepted != 2 {
		t.Fatalf("accepted = %+v", accepted)
	}

	var repeated daemonEventsResponse
	client.daemonJSON("POST", "/api/daemon/invocations/"+invocationID+"/events", runtime.Token,
		map[string]any{
			"lease_id": claim.LeaseID,
			"events": []map[string]any{
				{"seq": 1, "kind": "status", "content": "启动 Agent CLI"},
				{"seq": 3, "kind": "status", "content": "预检完成"},
			},
		}, http.StatusOK, &repeated)
	if repeated.Accepted != 1 {
		t.Fatalf("idempotent accepted = %+v", repeated)
	}

	client.daemonJSON("POST", "/api/daemon/invocations/"+invocationID+"/events", runtime.Token,
		map[string]any{
			"lease_id": "wrong-lease",
			"events":   []map[string]any{{"seq": 4, "kind": "stdout", "content": "x"}},
		}, http.StatusConflict, nil)

	var events invocationEventsResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/invocations/"+invocationID+"/events",
		nil, "", nil, http.StatusOK, &events)
	if len(events.Events) != 3 || events.NextAfter != 3 {
		t.Fatalf("events = %+v", events)
	}
	if events.Events[0].Seq != 1 || events.Events[0].Payload["type"] != "lifecycle" {
		t.Fatalf("first event = %+v", events.Events[0])
	}

	var paged invocationEventsResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/invocations/"+invocationID+"/events?after=1",
		nil, "", nil, http.StatusOK, &paged)
	if len(paged.Events) != 2 || paged.Events[0].Seq != 2 {
		t.Fatalf("paged events = %+v", paged)
	}

	client.daemonJSON("POST", "/api/daemon/invocations/"+invocationID+"/complete", runtime.Token,
		map[string]any{
			"lease_id": claim.LeaseID,
			"result": map[string]any{
				"delivered": "预检完成。", "summary": "总结",
				"input_tokens": 1200, "output_tokens": 300,
				"cache_read_tokens": 100, "cost_usd": 0.0123, "tool_calls": 4,
			},
		}, http.StatusOK, nil)

	var done invocationDTO
	client.do("GET", "/api/workspaces/"+workspace.ID+"/invocations/"+invocationID,
		nil, "", nil, http.StatusOK, &done)
	if done.Status != "done" || !done.UsageReported {
		t.Fatalf("done invocation = %+v", done)
	}
	if done.InputTokens != 1200 || done.OutputTokens != 300 ||
		done.CacheReadTokens != 100 || done.ToolCalls != 4 {
		t.Fatalf("usage = %+v", done)
	}

	other := env.client()
	other.register("inv-events-outsider@example.com")
	other.do("GET", "/api/workspaces/"+workspace.ID+"/invocations/"+invocationID+"/events",
		nil, "", nil, http.StatusNotFound, nil)
}
