package loop

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"hotpotato/daemon/internal/adapter"
	"hotpotato/daemon/internal/client"
	"hotpotato/daemon/internal/config"
	"hotpotato/daemon/internal/redact"
)

type fakeAPI struct {
	mu          sync.Mutex
	claimSent   bool
	cancelRun   bool
	complete    chan map[string]any
	failure     chan map[string]any
	eventsCount int
}

func newFakeAPI() *fakeAPI {
	return &fakeAPI{
		complete: make(chan map[string]any, 1),
		failure:  make(chan map[string]any, 1),
	}
}

func (f *fakeAPI) handler() http.Handler {
	mux := http.NewServeMux()
	auth := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer test-token" {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"data":null,"error":{"code":"unauthorized","message":"unauthorized"}}`))
				return
			}
			next(w, r)
		}
	}
	writeData := func(w http.ResponseWriter, data any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data, "error": nil})
	}
	mux.HandleFunc("POST /api/daemon/heartbeat", auth(func(w http.ResponseWriter, r *http.Request) {
		writeData(w, map[string]any{"runtime_id": "rt-1", "name": "fake", "reactivated": 0, "server_time": time.Now()})
	}))
	mux.HandleFunc("GET /api/daemon/runs/claim", auth(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.claimSent {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		f.claimSent = true
		writeData(w, map[string]any{
			"run_id": "run-1", "lease_id": "11111111-1111-4111-8111-111111111111",
			"lease_expires_at": time.Now().Add(time.Minute),
			"attempt":          1, "max_attempts": 2, "has_next": true,
			"issue":            map[string]any{"id": "issue-1", "title": "测试任务", "description": "说明"},
			"turn":             map[string]any{"id": "turn-1", "position": 1, "title": "第一棒", "brief": "完成它"},
			"agent":            map[string]any{"id": "agent-1", "name": "Mash", "instructions": "认真执行"},
			"runtime":          map[string]any{"id": "rt-1", "name": "fake"},
			"previous_handoff": nil,
		})
	}))
	mux.HandleFunc("POST /api/daemon/runs/run-1/heartbeat", auth(func(w http.ResponseWriter, r *http.Request) {
		writeData(w, map[string]any{"cancel_requested": f.cancelRun, "lease_expires_at": time.Now().Add(time.Minute)})
	}))
	mux.HandleFunc("POST /api/daemon/runs/run-1/events", auth(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Events []any `json:"events"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		f.eventsCount += len(body.Events)
		f.mu.Unlock()
		writeData(w, map[string]any{"accepted": len(body.Events)})
	}))
	mux.HandleFunc("POST /api/daemon/runs/run-1/complete", auth(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.complete <- body
		writeData(w, map[string]any{"status": "succeeded"})
	}))
	mux.HandleFunc("POST /api/daemon/runs/run-1/fail", auth(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.failure <- body
		writeData(w, map[string]any{"status": "failed"})
	}))
	return mux
}

func newTestLoop(t *testing.T, api *fakeAPI, fake adapter.Adapter, workRoot string) *Loop {
	t.Helper()
	server := httptest.NewServer(api.handler())
	t.Cleanup(server.Close)
	return New(
		client.New(server.URL, "test-token"),
		fake,
		config.Config{
			ServerURL: server.URL, RuntimeToken: "test-token",
			WorkRoot: workRoot, RunTimeout: 60 * time.Second,
		},
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		redact.New("test-token"),
	)
}

func TestLoopRunsFakeAdapter(t *testing.T) {
	api := newFakeAPI()
	workRoot := t.TempDir()
	runner := newTestLoop(t, api, &adapter.FakeAdapter{Delay: 10 * time.Millisecond}, workRoot)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		runner.Run(ctx)
	}()

	select {
	case body := <-api.complete:
		result, _ := body["result"].(map[string]any)
		if result["summary"] == "" {
			t.Fatalf("complete result = %+v", body)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("loop did not complete the run")
	}
	cancel()
	<-done

	if _, err := os.Stat(filepath.Join(workRoot, "run-1", "ISSUE.md")); err != nil {
		t.Fatalf("run directory missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(workRoot, "run-1", "HANDOFF.json")); err != nil {
		t.Fatalf("handoff file missing: %v", err)
	}
}

func TestLoopReportsCancellation(t *testing.T) {
	api := newFakeAPI()
	api.cancelRun = true
	runner := newTestLoop(t, api, &adapter.FakeAdapter{Delay: 30 * time.Second}, t.TempDir())

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		runner.Run(ctx)
	}()

	select {
	case body := <-api.failure:
		if body["error_code"] != "cancelled" {
			t.Fatalf("failure body = %+v", body)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("loop did not report cancellation")
	}
	cancel()
	<-done
}
