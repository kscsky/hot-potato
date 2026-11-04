//go:build agentintegration

package adapter

import (
	"context"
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
