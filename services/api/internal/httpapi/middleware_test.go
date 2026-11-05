package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"

	"hotpotato/api/internal/observability"
)

type captureReporter struct {
	errs   []string
	fields []map[string]string
}

func (c *captureReporter) Capture(_ context.Context, err error, fields map[string]string) {
	c.errs = append(c.errs, err.Error())
	c.fields = append(c.fields, fields)
}

func TestLoggingRecords5xxAndReportsOnce(t *testing.T) {
	metrics := observability.NewMetrics("test", "test-instance")
	reporter := &captureReporter{}
	handler := withLogging(
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		metrics,
		reporter,
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}),
	)
	handler = withRequestID(false, handler)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/unknown/123", nil))

	if len(reporter.errs) != 1 || len(reporter.fields) != 1 {
		t.Fatalf("reporter calls = %d/%d", len(reporter.errs), len(reporter.fields))
	}
	fields := reporter.fields[0]
	if fields["request_id"] == "" || fields["route"] != "other" || fields["status"] != "500" {
		t.Fatalf("reported fields = %+v", fields)
	}
	if got := testutil.ToFloat64(metrics.HTTP5xx.WithLabelValues("other")); got != 1 {
		t.Fatalf("5xx metric = %v", got)
	}
}

func TestRequestIDTrustsProxyHeadersOnlyWhenEnabled(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Seen-ID", RequestIDFrom(r.Context()))
		_, _ = io.WriteString(w, clientIP(r))
	})

	trusted := withRequestID(true, next)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-ID", "proxy-request-1")
	req.Header.Set("X-Forwarded-For", "203.0.113.9, 10.0.0.1")
	rec := httptest.NewRecorder()
	trusted.ServeHTTP(rec, req)
	if rec.Header().Get("X-Seen-ID") != "proxy-request-1" || rec.Body.String() != "203.0.113.9" {
		t.Fatalf("trusted proxy = %q / %q", rec.Header().Get("X-Seen-ID"), rec.Body.String())
	}

	untrusted := withRequestID(false, next)
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-ID", "attacker-id")
	rec = httptest.NewRecorder()
	untrusted.ServeHTTP(rec, req)
	if rec.Header().Get("X-Seen-ID") == "attacker-id" {
		t.Fatal("untrusted proxy header was accepted")
	}
}
