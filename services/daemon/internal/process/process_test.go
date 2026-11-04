package process

import (
	"strings"
	"testing"
)

func TestSafeEnvExcludesServerSecrets(t *testing.T) {
	t.Setenv("HP_RUNTIME_TOKEN", "runtime-token-value")
	t.Setenv("HP_DATABASE_URL", "postgres://secret")
	t.Setenv("PATH", "C:/Windows")

	env := strings.Join(SafeEnv(), "\n")
	if strings.Contains(env, "HP_RUNTIME_TOKEN") || strings.Contains(env, "runtime-token-value") {
		t.Fatal("runtime token leaked into agent environment")
	}
	if strings.Contains(env, "HP_DATABASE_URL") {
		t.Fatal("database url leaked into agent environment")
	}
	if !strings.Contains(env, "PATH=") {
		t.Fatal("PATH should be passed through")
	}
}
