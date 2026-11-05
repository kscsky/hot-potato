//go:build agentintegration

package adapter

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

// TestClaudeCodeSmoke is opt-in. It runs the real CLI, consumes model quota,
// and may modify the temporary work directory. It never runs in default CI.
func TestClaudeCodeSmoke(t *testing.T) {
	if os.Getenv("HP_RUN_REAL_AGENT_SMOKE") != "1" {
		t.Skip("set HP_RUN_REAL_AGENT_SMOKE=1 to run the real CLI smoke test")
	}
	cli := os.Getenv("HP_AGENT_CLI")
	if cli == "" {
		cli = "claude"
	}
	agent := NewClaudeCodeAdapter(cli, []string{"-p"}, 5*time.Minute)
	result, err := agent.Run(context.Background(), Invocation{
		RunID:        "smoke",
		IssueTitle:   "Smoke test",
		TurnTitle:    "Say hello",
		AgentName:    "Smoke",
		TurnPosition: 1,
		WorkDir:      t.TempDir(),
		HasNext:      false,
	}, func(event Event) error {
		t.Log(event.Kind + ": " + event.Content)
		return nil
	})
	if err != nil {
		t.Fatalf("real CLI smoke failed: %v", err)
	}
	if result.Summary == "" {
		t.Fatal("real CLI returned no summary")
	}
}

// TestClaudeCodeCancelSmoke is opt-in. It starts the real CLI and cancels the
// run mid-flight to prove the process is terminated and classified as cancelled.
func TestClaudeCodeCancelSmoke(t *testing.T) {
	if os.Getenv("HP_RUN_REAL_AGENT_SMOKE") != "1" {
		t.Skip("set HP_RUN_REAL_AGENT_SMOKE=1 to run the real CLI cancel smoke test")
	}
	cli := os.Getenv("HP_AGENT_CLI")
	if cli == "" {
		cli = "claude"
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		time.Sleep(5 * time.Second)
		cancel()
	}()

	agent := NewClaudeCodeAdapter(cli, []string{"-p"}, 5*time.Minute)
	started := time.Now()
	_, err := agent.Run(ctx, Invocation{
		RunID:        "smoke-cancel",
		IssueTitle:   "Cancel smoke test",
		TurnTitle:    "Keep working until cancelled",
		AgentName:    "Smoke",
		TurnPosition: 1,
		WorkDir:      t.TempDir(),
		HasNext:      true,
	}, func(event Event) error {
		t.Log(event.Kind + ": " + event.Content)
		return nil
	})
	if !errors.Is(err, ErrCancelled) {
		t.Fatalf("real CLI cancel error = %v, want ErrCancelled", err)
	}
	if elapsed := time.Since(started); elapsed < 4*time.Second {
		t.Fatalf("cancel happened before the CLI could run: %s", elapsed)
	}
}
