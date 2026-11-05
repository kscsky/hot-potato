package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
)

func TestRunLogsAreRedactedLimitedAndRetained(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("logs@example.com")
	workspace := client.createWorkspace("Log Lab", "log-lab")
	runtime := client.createRuntime(workspace.ID, "本机")
	agent := client.createBoundAgent(workspace.ID, "Mash", runtime.Runtime.ID)
	client.createIssue(workspace.ID, createIssueRequest{
		Title: "Log limits",
		Turns: []createTurnRequest{{HolderKind: "agent", HolderID: agent.ID, Title: "Run"}},
	}, nil)
	client.heartbeatRuntime(runtime.Token, "test")
	claim := client.claimRun(runtime.Token)

	env.execution.EventMaxBytes = 200
	env.execution.EventRetentionDays = 1

	secretLine := "Authorization: Bearer abcdef123456 postgres://user:pass@db/x C:\\Users\\alice\\x"
	client.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/events", runtime.Token,
		map[string]any{
			"lease_id": claim.LeaseID,
			"events": []map[string]any{
				{"seq": 1, "kind": "stdout", "content": secretLine},
			},
		}, http.StatusOK, nil)

	var stored string
	if err := env.store.Pool.QueryRow(context.Background(), `
		SELECT content FROM run_events WHERE run_id = $1::uuid AND seq = 1
	`, claim.RunID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	for _, leaked := range []string{"abcdef123456", "postgres://", "alice"} {
		if strings.Contains(stored, leaked) {
			t.Fatalf("stored log leaked %q: %s", leaked, stored)
		}
	}
	if !strings.Contains(stored, "[REDACTED") {
		t.Fatalf("redaction marker missing: %s", stored)
	}

	var accepted daemonEventsResponse
	client.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/events", runtime.Token,
		map[string]any{
			"lease_id": claim.LeaseID,
			"events": []map[string]any{
				{"seq": 2, "kind": "stdout", "content": strings.Repeat("x", 300)},
			},
		}, http.StatusOK, &accepted)
	if accepted.Accepted != 0 {
		t.Fatalf("over-limit batch accepted = %d", accepted.Accepted)
	}
	var logBytes int64
	var truncated bool
	if err := env.store.Pool.QueryRow(context.Background(), `
		SELECT log_bytes, log_truncated FROM runs WHERE id = $1::uuid
	`, claim.RunID).Scan(&logBytes, &truncated); err != nil {
		t.Fatal(err)
	}
	if logBytes > 200 || !truncated {
		t.Fatalf("log limit state = %d/%v", logBytes, truncated)
	}
	var logs runEventsResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/runs/"+claim.RunID+"/events?after=0",
		nil, "", nil, http.StatusOK, &logs)
	foundTruncated := false
	for _, event := range logs.Events {
		if strings.HasPrefix(event.Content, "log_truncated:") {
			foundTruncated = true
		}
	}
	if !foundTruncated {
		t.Fatalf("log_truncated event missing: %+v", logs.Events)
	}

	if _, err := env.store.Pool.Exec(context.Background(), `
		INSERT INTO run_events (run_id, seq, kind, content, created_at)
		VALUES ($1::uuid, 999, 'stdout', 'old', now() - interval '2 days')
	`, claim.RunID); err != nil {
		t.Fatal(err)
	}
	env.execution.CleanupRunEvents(context.Background(),
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	var oldCount int
	if err := env.store.Pool.QueryRow(context.Background(), `
		SELECT count(*) FROM run_events WHERE run_id = $1::uuid AND seq = 999
	`, claim.RunID).Scan(&oldCount); err != nil {
		t.Fatal(err)
	}
	if oldCount != 0 {
		t.Fatal("old run event was not cleaned up")
	}
	var freshCount int
	if err := env.store.Pool.QueryRow(context.Background(), `
		SELECT count(*) FROM run_events WHERE run_id = $1::uuid AND created_at > now() - interval '1 hour'
	`, claim.RunID).Scan(&freshCount); err != nil {
		t.Fatal(err)
	}
	if freshCount == 0 {
		t.Fatal("cleanup removed current run events")
	}
}
