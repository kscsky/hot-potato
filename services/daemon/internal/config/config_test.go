package config

import (
	"strings"
	"testing"
)

func TestLoadRequiresServerAndToken(t *testing.T) {
	if _, err := Load([]string{"-config", "missing.json"}); err == nil ||
		!strings.Contains(err.Error(), "server") {
		t.Fatalf("expected server error, got %v", err)
	}
	if _, err := Load([]string{
		"-config", "missing.json",
		"-server", "http://localhost:18080",
	}); err == nil || !strings.Contains(err.Error(), "token") {
		t.Fatalf("expected token error, got %v", err)
	}
}

func TestLoadRejectsDangerousArgs(t *testing.T) {
	_, err := Load([]string{
		"-config", "missing.json",
		"-server", "http://localhost:18080",
		"-token", "token",
		"-cli-args", `["--dangerously-skip-permissions"]`,
	})
	if err == nil || !strings.Contains(err.Error(), "自动批准") {
		t.Fatalf("expected dangerous args error, got %v", err)
	}
}

func TestLoadAcceptsExplicitDangerousOptIn(t *testing.T) {
	cfg, err := Load([]string{
		"-config", "missing.json",
		"-server", "http://localhost:18080",
		"-token", "token",
		"-cli-args", `["--dangerously-skip-permissions"]`,
		"-allow-dangerous-args",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.AllowDangerousArgs {
		t.Fatal("dangerous opt-in not applied")
	}
}
