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

func TestLoadAutoAdapters(t *testing.T) {
	cfg, err := Load([]string{
		"-config", "missing.json",
		"-server", "http://localhost:18080",
		"-token", "token",
		"-adapters", "auto",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.AutoAdapters {
		t.Fatal("auto adapters flag not applied")
	}
	if len(cfg.AdapterSpecs) != 0 {
		t.Fatalf("auto adapters must defer specs to startup: %+v", cfg.AdapterSpecs)
	}
}

func TestLoadPerAdapterSandboxImages(t *testing.T) {
	cfg, err := Load([]string{
		"-config", "missing.json",
		"-server", "http://localhost:18080",
		"-token", "token",
		"-adapters", `{"claude":{"cli":"claude","args":["-p"]},"codex":{"cli":"codex","args":["exec"]}}`,
		"-sandbox", "container",
		"-sandbox-images", `{"claude":"hotpotato-sandbox:claude","codex":"hotpotato-sandbox:codex"}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SandboxImageFor("claude") != "hotpotato-sandbox:claude" ||
		cfg.SandboxImageFor("codex") != "hotpotato-sandbox:codex" {
		t.Fatalf("images = %+v", cfg.SandboxImages)
	}
	if len(cfg.SandboxImageList()) != 2 {
		t.Fatalf("image list = %+v", cfg.SandboxImageList())
	}
}

func TestLoadRequiresImageForEverySandboxAdapter(t *testing.T) {
	_, err := Load([]string{
		"-config", "missing.json",
		"-server", "http://localhost:18080",
		"-token", "token",
		"-adapters", `{"claude":{"cli":"claude"},"codex":{"cli":"codex"}}`,
		"-sandbox", "container",
		"-sandbox-images", `{"claude":"hotpotato-sandbox:claude"}`,
	})
	if err == nil || !strings.Contains(err.Error(), "codex") {
		t.Fatalf("expected codex image error, got %v", err)
	}
}
