package adapter

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Run one real harness end to end:
//
//	TEST_HARNESS_LIVE=deepseek go test ./internal/adapter -run TestHarnessLive -v
func TestHarnessLive(t *testing.T) {
	id := strings.TrimSpace(os.Getenv("TEST_HARNESS_LIVE"))
	if id == "" {
		t.Skip("TEST_HARNESS_LIVE is not set")
	}
	cases := map[string]struct {
		cli  string
		args []string
	}{
		"claude": {
			cli: "claude",
			args: []string{
				"-p", "--output-format", "stream-json", "--verbose",
			},
		},
		"codex": {
			cli:  "codex",
			args: []string{"exec", "--json", "--skip-git-repo-check"},
		},
		"gemini": {
			cli:  "gemini",
			args: []string{"--output-format", "json", "-p"},
		},
		"pi": {
			cli:  "pi",
			args: []string{"-p", "--mode", "json", "--no-session"},
		},
		"deepseek": {
			cli:  "dsh",
			args: []string{"--profile", "headless"},
		},
	}
	spec, ok := cases[id]
	if !ok {
		t.Fatalf("unknown TEST_HARNESS_LIVE=%q", id)
	}
	agent := NewForID(id, spec.cli, spec.args, 6*time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	events := &eventCollector{}
	turnBrief := "用一句话回答：Git 和 SVN 的核心区别是什么？把这个回答作为本棒交付。"
	if os.Getenv("TEST_HARNESS_LIVE_MODE") == "prose" {
		turnBrief = "请把答案写入 NOTES.md，然后在最终回复中用自然语言概括你做了什么，不要输出 JSON。"
	}
	workDir := t.TempDir()
	if os.Getenv("TEST_HARNESS_LIVE_METADATA") == "1" {
		previous := `{"previous_summary":"","previous_next_brief":"","open_questions":[]}`
		if err := os.WriteFile(
			filepath.Join(workDir, "PREVIOUS_HANDOFF.json"), []byte(previous), 0o600,
		); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(
			filepath.Join(workDir, "ISSUE.md"), []byte("# 确认运行时链路\n"), 0o600,
		); err != nil {
			t.Fatal(err)
		}
	}
	result, err := agent.Run(ctx, Invocation{
		AgentName:    "Smoke",
		IssueTitle:   "确认运行时链路",
		TurnTitle:    "输出交接",
		TurnBrief:    turnBrief,
		TurnPosition: 1,
		HasNext:      true,
		WorkDir:      workDir,
	}, events.emit)
	if err != nil {
		t.Fatalf("%s live run failed: %v\nevents=%+v", id, err, events.events)
	}
	if strings.TrimSpace(result.Summary) == "" || strings.TrimSpace(result.NextBrief) == "" {
		t.Fatalf("%s result = %+v", id, result)
	}
	if matches, _ := filepath.Glob(filepath.Join(workDir, ".hotpotato-prompt-*")); len(matches) > 0 {
		t.Fatalf("prompt file was not cleaned up: %v", matches)
	}
	t.Logf("%s result: %+v", id, result)
}
