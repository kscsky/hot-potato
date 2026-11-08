package sandbox

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestArgsIsolateHostAndPassOnlyModelEnv(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "anthropic-secret")
	t.Setenv("HP_RUNTIME_TOKEN", "runtime-secret")
	t.Setenv("HP_DATABASE_URL", "postgres://secret")

	launcher := New(Settings{
		Image: "hotpotato/agent@sha256:abc", InstanceID: "daemon-1",
	})
	args := launcher.Args("run-123", "ws-456", filepath.Join("C:", "runs", "run-123"))
	joined := strings.Join(args, "\n")

	for _, want := range []string{
		"run", "--rm", "--name", "hp-run-run-123",
		"hotpotato.run_id=run-123", "hotpotato.workspace_id=ws-456",
		"hotpotato.instance=daemon-1", "--read-only", "--cap-drop=ALL",
		"--security-opt=no-new-privileges", "--pids-limit", "--memory", "--cpus",
		"--network", ":/workspace:rw", "-w", "/workspace",
		"hotpotato/agent@sha256:abc", "claude",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("args missing %q:\n%s", want, joined)
		}
	}
	if !strings.Contains(joined, "-e\nANTHROPIC_API_KEY") {
		t.Fatalf("anthropic key not passed by name:\n%s", joined)
	}
	for _, forbidden := range []string{"runtime-secret", "postgres://secret", "HP_RUNTIME_TOKEN", "HP_DATABASE_URL"} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("args leaked %q:\n%s", forbidden, joined)
		}
	}
}

func TestValidateRequiresRuntimeAndImage(t *testing.T) {
	launcher := New(Settings{Runtime: "docker", Image: ""})
	if err := launcher.Validate(context.Background()); err == nil {
		t.Fatal("expected missing image to fail")
	}

	launcher = New(Settings{Runtime: "definitely-not-a-runtime", Image: "image"})
	if err := launcher.Validate(context.Background()); err == nil {
		t.Fatal("expected missing runtime to fail")
	}
}

func TestValidateInspectsImage(t *testing.T) {
	calls := []string{}
	launcher := New(Settings{Runtime: os.Args[0], Image: "hotpotato/agent:test"})
	launcher.Exec = func(_ context.Context, name string, args ...string) ([]byte, error) {
		calls = append(calls, name+" "+strings.Join(args, " "))
		return nil, nil
	}
	if err := launcher.Validate(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || !strings.Contains(calls[0], "image inspect hotpotato/agent:test") {
		t.Fatalf("calls = %+v", calls)
	}
}

func TestCleanupStopsThenKillsAndRemoves(t *testing.T) {
	calls := []string{}
	launcher := New(Settings{Runtime: "docker"})
	launcher.Exec = func(_ context.Context, name string, args ...string) ([]byte, error) {
		calls = append(calls, strings.Join(args, " "))
		if len(args) > 0 && args[0] == "stop" {
			return nil, errors.New("not running")
		}
		return nil, nil
	}
	if err := launcher.Cleanup(context.Background(), "run-9"); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 3 ||
		!strings.HasPrefix(calls[0], "stop --time=10 hp-run-run-9") ||
		!strings.HasPrefix(calls[1], "kill hp-run-run-9") ||
		!strings.HasPrefix(calls[2], "rm -f hp-run-run-9") {
		t.Fatalf("cleanup calls = %+v", calls)
	}
}

func TestCleanupOrphansOnlyMatchesOwnInstance(t *testing.T) {
	calls := []string{}
	launcher := New(Settings{Runtime: "docker", InstanceID: "daemon-7"})
	launcher.Exec = func(_ context.Context, name string, args ...string) ([]byte, error) {
		calls = append(calls, strings.Join(args, " "))
		if len(args) > 0 && args[0] == "ps" {
			return []byte("container-a\ncontainer-b\n"), nil
		}
		return nil, nil
	}
	if err := launcher.CleanupOrphans(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || !strings.Contains(calls[0], "label=hotpotato.instance=daemon-7") {
		t.Fatalf("cleanup calls = %+v", calls)
	}
	if calls[1] != "rm -f container-a container-b" {
		t.Fatalf("remove call = %q", calls[1])
	}
}

func TestCommandForSelectsAdapterImageAndCLI(t *testing.T) {
	launcher := New(Settings{Image: "claude-image", InstanceID: "d"})
	args := launcher.ArgsWithImageCLI(
		"run-1", "ws-1", t.TempDir(), "codex-image", "codex",
	)
	joined := strings.Join(args, "\n")
	if !strings.HasSuffix(joined, "codex-image\ncodex") {
		t.Fatalf("args = %s", joined)
	}
	if strings.Contains(joined, "claude-image") {
		t.Fatal("per-adapter image was not used")
	}
}

func TestCommandWrapsAdapterArgs(t *testing.T) {
	dir := t.TempDir()
	launcher := New(Settings{Image: "image", InstanceID: "d"})
	cmd, err := launcher.Command("run-1", "ws-1", dir, os.Args[0], []string{"-p", "prompt"})
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Dir != dir {
		t.Fatalf("dir = %q", cmd.Dir)
	}
	joined := strings.Join(cmd.Args, "\n")
	if !strings.HasSuffix(joined, "image\nclaude\n-p\nprompt") {
		t.Fatalf("command args = %s", joined)
	}
}
