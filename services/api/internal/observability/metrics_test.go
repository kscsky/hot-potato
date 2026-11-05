package observability

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"

	"hotpotato/api/internal/store"
)

func TestNormalizeRoute(t *testing.T) {
	cases := map[string]string{
		"/healthz":                        "/healthz",
		"/api/workspaces/spud-lab/issues": "/api/workspaces/{ws}/issues",
		"/api/workspaces/0b8e6f2a-1c2d-4e5f-8a9b-0c1d2e3f4a5b/issues/11111111-1111-4111-8111-111111111111": "/api/workspaces/{ws}/issues/{id}",
		"/api/daemon/runs/11111111-1111-4111-8111-111111111111/events":                                     "/api/daemon/runs/{id}/events",
		"/nonsense/path":       "other",
		"/api/unknown/123/abc": "other",
	}
	for input, want := range cases {
		if got := NormalizeRoute(input); got != want {
			t.Errorf("NormalizeRoute(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestMetricsEndpointAndCounters(t *testing.T) {
	metrics := NewMetrics("test-release", "test-instance")
	metrics.ObserveHTTP(http.MethodGet, "/statusz", http.StatusOK, 10*time.Millisecond)
	metrics.ObserveHTTP(http.MethodGet, "/statusz", http.StatusInternalServerError, 20*time.Millisecond)
	metrics.SSEConnections.Inc()

	if got := testutil.ToFloat64(metrics.HTTP5xx.WithLabelValues("/statusz")); got != 1 {
		t.Fatalf("5xx counter = %v", got)
	}
	if got := testutil.ToFloat64(metrics.SSEConnections); got != 1 {
		t.Fatalf("sse gauge = %v", got)
	}

	metrics.ApplyStats(store.SystemStats{QueuedRuns: 2, RunningRuns: 1, OnlineRuntimes: 1, TotalRuntimes: 3},
		map[string]int{"queued": 2, "running": 1, "succeeded": 4, "failed": 1})
	metrics.ApplyStats(store.SystemStats{QueuedRuns: 1, RunningRuns: 0, OnlineRuntimes: 0, TotalRuntimes: 3},
		map[string]int{"queued": 1, "succeeded": 5, "failed": 2})

	if got := testutil.ToFloat64(metrics.RunsQueued); got != 1 {
		t.Fatalf("queued gauge = %v", got)
	}
	if got := testutil.ToFloat64(metrics.RunsSucceeded); got != 5 {
		t.Fatalf("succeeded counter = %v", got)
	}
	if got := testutil.ToFloat64(metrics.RunsFailed); got != 2 {
		t.Fatalf("failed counter = %v", got)
	}

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	rec := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(rec, req)
	body, _ := io.ReadAll(rec.Result().Body)
	if rec.Code != http.StatusOK {
		t.Fatalf("metrics status = %d", rec.Code)
	}
	if !strings.Contains(string(body), `hotpotato_build_info{instance="test-instance",release="test-release"} 1`) {
		t.Fatalf("build info missing:\n%s", body)
	}
	if !strings.Contains(string(body), "hotpotato_http_requests_total") {
		t.Fatalf("request counter missing:\n%s", body)
	}
}
