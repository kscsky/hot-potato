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

func TestProductionRejectsMockRunner(t *testing.T) {
	setValidEnv(t)
	t.Setenv("HP_ENV", "production")
	t.Setenv("HP_MOCK_RUNNER", "1")

	if _, err := Load(); err == nil {
		t.Fatal("expected production to reject the mock runner")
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
