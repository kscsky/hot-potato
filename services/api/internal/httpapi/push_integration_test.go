package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"hotpotato/api/internal/service"
)

func TestPushDispatcherDeliversOnce(t *testing.T) {
	var mu sync.Mutex
	var messages []map[string]any
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		messages = append(messages, body)
		mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{
			"data": []map[string]any{{"status": "ok", "id": "ticket-1"}},
		})
	}))
	defer fake.Close()

	env := newTestEnv(t)
	client := env.client()
	me := client.register("push@example.com")
	workspace := client.createWorkspace("Push Lab", "push-lab")
	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "推送任务",
		Turns: []createTurnRequest{
			{HolderKind: "member", HolderID: me.User.ID, Title: "人工"},
		},
	}, nil)
	var pushToken pushTokenDTO
	client.do("POST", "/api/me/push-tokens", map[string]any{
		"provider": "expo", "token": "ExponentPushToken[test]",
		"platform": "ios", "workspace_id": workspace.ID,
	}, client.csrf, nil, http.StatusCreated, &pushToken)

	notificationID, inserted, err := env.store.InsertNotification(
		context.Background(), env.store.Pool, workspace.ID, me.User.ID,
		"review_ready", &issue.Issue.ID, nil, "agent", nil,
	)
	if err != nil || !inserted {
		t.Fatalf("notification = %q inserted=%v err=%v", notificationID, inserted, err)
	}
	if err := env.store.InsertUserOutboxEvent(
		context.Background(), env.store.Pool, workspace.ID, issue.Issue.ID,
		me.User.ID, "notification.created", map[string]any{
			"notification_id": notificationID, "kind": "review_ready",
			"issue_id": issue.Issue.ID,
		},
	); err != nil {
		t.Fatal(err)
	}

	dispatcher := service.NewPushDispatcher(env.store, fake.URL)
	cursor, sent := dispatcher.DispatchOnce(context.Background(), 0)
	if sent != 1 || cursor == 0 {
		t.Fatalf("dispatch sent=%d cursor=%d", sent, cursor)
	}
	mu.Lock()
	if len(messages) != 1 || messages[0]["to"] != "ExponentPushToken[test]" ||
		messages[0]["title"] != "待审核交接" {
		t.Fatalf("messages = %+v", messages)
	}
	data, _ := messages[0]["data"].(map[string]any)
	if data["issue_id"] != issue.Issue.ID {
		t.Fatalf("push data = %+v", data)
	}
	mu.Unlock()

	_, sent = dispatcher.DispatchOnce(context.Background(), 0)
	if sent != 0 {
		t.Fatalf("duplicate dispatch sent=%d", sent)
	}
	mu.Lock()
	if len(messages) != 1 {
		t.Fatalf("duplicate pushed %d messages", len(messages))
	}
	mu.Unlock()
}
