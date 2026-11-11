package main

import (
	"strings"
	"testing"
)

func TestSandboxClaudeArgsAllowTools(t *testing.T) {
	args := sandboxClaudeArgs([]string{"-p"})
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"--permission-mode acceptEdits",
		"--allowedTools Bash Read Glob Grep Write Edit",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("args missing %q: %v", want, args)
		}
	}
	if args[len(args)-2] != "--permission-mode" || args[len(args)-1] != "acceptEdits" {
		t.Fatalf("permission mode must be last; got %v", args)
	}
	custom := sandboxClaudeArgs([]string{"-p", "--permission-mode", "default"})
	if strings.Count(strings.Join(custom, " "), "--permission-mode") != 1 {
		t.Fatalf("duplicate permission mode: %v", custom)
	}
	if custom[len(custom)-2] != "--permission-mode" || custom[len(custom)-1] != "default" {
		t.Fatalf("permission mode must be last; got %v", custom)
	}
	bypass := sandboxClaudeArgs([]string{"--dangerously-skip-permissions"})
	if len(bypass) != 1 {
		t.Fatalf("bypass args should be untouched: %v", bypass)
	}
}

func TestContainerExecutableName(t *testing.T) {
	cases := map[string]string{
		`C:\Users\Administrator\.local\bin\claude.exe`: "claude",
		`D:\node\node_global\codex.cmd`:                "codex",
		`D:\node\node_global\gemini.CMD`:               "gemini",
		`D:\node\node_global\dsh`:                      "dsh",
		`D:\tools\pi.bat`:                              "pi",
	}
	for input, want := range cases {
		if got := containerExecutableName(input); got != want {
			t.Fatalf("containerExecutableName(%q) = %q, want %q", input, got, want)
		}
	}
}
