package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"hotpotato/api/internal/config"
)

func TestPublicConfig(t *testing.T) {
	env := newTestEnv(t)
	var cfg publicConfigResponse
	env.client().do("GET", "/api/public-config", nil, "", nil, http.StatusOK, &cfg)
	if cfg.DemoMode || cfg.Release != "test-release" {
		t.Fatalf("public config = %+v", cfg)
	}
}

func TestDemoModeBlocksRegistrationAndPublishesSupport(t *testing.T) {
	env := newTestEnvWithConfig(t, func(cfg *config.Config) {
		cfg.DemoMode = true
		cfg.SupportEmail = "support@example.com"
	})
	client := env.client()

	var cfg publicConfigResponse
	client.do("GET", "/api/public-config", nil, "", nil, http.StatusOK, &cfg)
	if !cfg.DemoMode || cfg.SupportEmail != "support@example.com" {
		t.Fatalf("public config = %+v", cfg)
	}

	status, envelope := client.raw("POST", "/api/auth/register", map[string]any{
		"email": "blocked@example.com", "password": "correct-horse-1", "display_name": "Blocked",
	}, "", nil)
	if status != http.StatusForbidden || envelope.Error == nil || envelope.Error.Code != "demo_mode" {
		t.Fatalf("demo register = %d %+v", status, envelope.Error)
	}
}

func TestNotInDemoGuard(t *testing.T) {
	blocked := New(config.Config{DemoMode: true},
		Dependencies{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	rec := httptest.NewRecorder()
	blocked.notInDemo(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("demo guard status = %d", rec.Code)
	}

	allowed := New(config.Config{DemoMode: false},
		Dependencies{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	rec = httptest.NewRecorder()
	allowed.notInDemo(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("non-demo guard status = %d", rec.Code)
	}
}
