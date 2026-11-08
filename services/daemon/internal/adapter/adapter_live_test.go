package adapter

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestClaudeAdapterLive(t *testing.T) {
	if os.Getenv("TEST_CLAUDE_LIVE") != "1" {
		t.Skip("TEST_CLAUDE_LIVE is not set")
	}
	if strings.TrimSpace(os.Getenv("ANTHROPIC_AUTH_TOKEN")) == "" &&
		strings.TrimSpace(os.Getenv("ANTHROPIC_API_KEY")) == "" {
		t.Skip("ANTHROPIC_AUTH_TOKEN/ANTHROPIC_API_KEY is not set")
	}
	agent := NewClaudeCodeAdapter("claude", []string{"-p"}, 3*time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	events := 0
	result, err := agent.Run(ctx, Invocation{
		AgentName:    "Live Smoke",
		IssueTitle:   "Adapter live smoke",
		TurnTitle:    "Deliver unified handoff",
		TurnPosition: 1,
		WorkDir:      t.TempDir(),
	}, func(Event) error {
		events++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(result.Summary) == "" {
		t.Fatalf("result = %+v", result)
	}
	if events == 0 {
		t.Fatal("adapter emitted no events")
	}
}
