package observability

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSentryReporterSendsTagsWithoutSecrets(t *testing.T) {
	var received map[string]any
	var auth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("X-Sentry-Auth")
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &received)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	dsn := strings.Replace(server.URL, "http://", "http://public-key@", 1) + "/42"
	reporter, err := NewReporter(dsn, "v0.2.0", "production", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	sentry, ok := reporter.(*SentryReporter)
	if !ok {
		t.Fatalf("reporter = %T", reporter)
	}
	sentry.send(context.Background(), nil, map[string]string{
		"request_id": "req_123",
		"route":      "/api/workspaces/{ws}/issues",
		"status":     "500",
	})

	if !strings.Contains(auth, "sentry_key=public-key") {
		t.Fatalf("auth header = %q", auth)
	}
	tags, _ := received["tags"].(map[string]any)
	if tags["request_id"] != "req_123" || tags["route"] != "/api/workspaces/{ws}/issues" {
		t.Fatalf("tags = %+v", tags)
	}
	if received["release"] != "v0.2.0" || received["environment"] != "production" {
		t.Fatalf("event = %+v", received)
	}
	if strings.Contains(string(mustJSON(t, received)), "postgres://") {
		t.Fatal("event leaked a database URL")
	}
}

func TestSentryReporterRejectsBadDSN(t *testing.T) {
	for _, dsn := range []string{"not-a-url", "https://host/42", "https://key@host"} {
		if _, err := NewReporter(dsn, "dev", "test", nil); err == nil {
			t.Fatalf("expected DSN %q to fail", dsn)
		}
	}
	if reporter, err := NewReporter("", "dev", "test", nil); err != nil {
		t.Fatal(err)
	} else if _, ok := reporter.(NoopReporter); !ok {
		t.Fatalf("empty DSN should use NoopReporter, got %T", reporter)
	}
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return body
}
