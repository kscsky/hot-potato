package config

import (
	"strings"
	"testing"
)

func setValidEnv(t *testing.T) {
	t.Helper()
	t.Setenv("HP_ENV", "test")
	t.Setenv("HP_HTTP_ADDR", "127.0.0.1:0")
	t.Setenv("HP_DATABASE_URL", "postgres://user:pass@127.0.0.1:55432/db?sslmode=disable")
	t.Setenv("HP_SESSION_SECRET", strings.Repeat("s", 32))
	t.Setenv("HP_WEB_ORIGIN", "http://localhost:3000")
	t.Setenv("HP_MOCK_RUNNER", "0")
	t.Setenv("HP_MOCK_RUNNER_SEED", "")
	t.Setenv("HP_AUTO_MIGRATE", "0")
	t.Setenv("HP_EMAIL_SENDER", "log")
	t.Setenv("HP_SMTP_ADDR", "")
	t.Setenv("HP_SMTP_FROM", "")
	t.Setenv("HP_SMTP_USERNAME", "")
	t.Setenv("HP_SMTP_PASSWORD", "")
	t.Setenv("HP_PUBLIC_URL", "")
	t.Setenv("HP_DEMO_MODE", "0")
	t.Setenv("HP_DEMO_PASSWORD", "")
	t.Setenv("HP_SUPPORT_EMAIL", "")
	t.Setenv("HP_RUN_EVENT_MAX_BYTES", "")
	t.Setenv("HP_RUN_EVENT_RETENTION_DAYS", "")
}

func TestLoadValid(t *testing.T) {
	setValidEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Env != "test" || cfg.HTTPAddr != "127.0.0.1:0" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	if string(cfg.SessionSecret) != strings.Repeat("s", 32) {
		t.Fatal("session secret not loaded")
	}
	if cfg.MockRunner {
		t.Fatal("mock runner should be disabled")
	}
}

func TestLoadFailsClosed(t *testing.T) {
	tests := []struct {
		name  string
		key   string
		value string
	}{
		{name: "missing http addr", key: "HP_HTTP_ADDR", value: ""},
		{name: "missing database url", key: "HP_DATABASE_URL", value: ""},
		{name: "missing session secret", key: "HP_SESSION_SECRET", value: ""},
		{name: "short session secret", key: "HP_SESSION_SECRET", value: "too-short"},
		{name: "invalid env", key: "HP_ENV", value: "staging"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setValidEnv(t)
			t.Setenv(tt.key, tt.value)
			if _, err := Load(); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func setProductionEnv(t *testing.T) {
	t.Helper()
	t.Setenv("HP_ENV", "production")
	t.Setenv("HP_AUTO_MIGRATE", "0")
	t.Setenv("HP_WEB_ORIGIN", "https://hotpotato.example.com")
	t.Setenv("HP_PUBLIC_URL", "https://hotpotato.example.com")
	t.Setenv("HP_DATABASE_URL", "postgres://hotpotato:real-random-password@127.0.0.1:55432/hotpotato?sslmode=disable")
	t.Setenv("HP_SESSION_SECRET", strings.Repeat("a", 32))
	t.Setenv("HP_EMAIL_SENDER", "smtp")
	t.Setenv("HP_SMTP_ADDR", "smtp.example.com:587")
	t.Setenv("HP_SMTP_FROM", "Hot Potato <no-reply@example.com>")
	t.Setenv("HP_SUPPORT_EMAIL", "support@hotpotato.example.com")
}

func TestProductionRejectsMockRunner(t *testing.T) {
	setValidEnv(t)
	setProductionEnv(t)
	t.Setenv("HP_MOCK_RUNNER", "1")

	if _, err := Load(); err == nil {
		t.Fatal("expected production to reject the mock runner")
	}
}

func TestProductionRequiresSMTP(t *testing.T) {
	setValidEnv(t)
	setProductionEnv(t)
	t.Setenv("HP_EMAIL_SENDER", "log")

	if _, err := Load(); err == nil {
		t.Fatal("expected production to reject the log email sender")
	}
}

func TestProductionRejectsUnsafeConfig(t *testing.T) {
	tests := []struct {
		name  string
		key   string
		value string
	}{
		{name: "auto migrate", key: "HP_AUTO_MIGRATE", value: "1"},
		{name: "http origin", key: "HP_WEB_ORIGIN", value: "http://hotpotato.example.com"},
		{name: "http public url", key: "HP_PUBLIC_URL", value: "http://hotpotato.example.com"},
		{name: "placeholder secret", key: "HP_SESSION_SECRET", value: strings.Repeat("replace-with-", 3)},
		{name: "default db password", key: "HP_DATABASE_URL", value: "postgres://hotpotato:postgres@127.0.0.1:55432/hotpotato"},
		{name: "empty db password", key: "HP_DATABASE_URL", value: "postgres://hotpotato@127.0.0.1:55432/hotpotato"},
		{name: "missing support email", key: "HP_SUPPORT_EMAIL", value: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setValidEnv(t)
			setProductionEnv(t)
			t.Setenv(tt.key, tt.value)
			if _, err := Load(); err == nil {
				t.Fatal("expected production to reject the unsafe configuration")
			}
		})
	}
}

func TestProductionDemoModeRequiresNonDefaultPassword(t *testing.T) {
	setValidEnv(t)
	setProductionEnv(t)
	t.Setenv("HP_DEMO_MODE", "1")
	t.Setenv("HP_DEMO_PASSWORD", "hot-potato-demo")
	if _, err := Load(); err == nil {
		t.Fatal("expected demo mode to reject the default password")
	}
	t.Setenv("HP_DEMO_PASSWORD", "demo-only-password-123")
	if _, err := Load(); err != nil {
		t.Fatalf("demo mode with a real password: %v", err)
	}
}

func TestProductionAcceptsSMTP(t *testing.T) {
	setValidEnv(t)
	setProductionEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.EmailSender != "smtp" || cfg.SMTPAddr == "" {
		t.Fatalf("unexpected email config: %+v", cfg)
	}
	if cfg.PublicURL != cfg.WebOrigin {
		t.Fatalf("public url = %q, want web origin %q", cfg.PublicURL, cfg.WebOrigin)
	}
	if cfg.Release != "dev" {
		t.Fatalf("release = %q", cfg.Release)
	}
}

func TestMockRunnerSeed(t *testing.T) {
	setValidEnv(t)
	t.Setenv("HP_MOCK_RUNNER", "1")
	t.Setenv("HP_MOCK_RUNNER_SEED", "42")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.MockRunnerSeed == nil || *cfg.MockRunnerSeed != 42 {
		t.Fatalf("unexpected seed: %v", cfg.MockRunnerSeed)
	}
}
