package adapter

import (
	"reflect"
	"testing"
)

func TestClarifyReadOnlyArgsClaude(t *testing.T) {
	cases := []struct {
		name     string
		args     []string
		mcpTools []string
		want     []string
	}{
		{
			name: "replace variadic allowedTools",
			args: []string{"-p", "--output-format", "stream-json", "--allowedTools", "Bash Read Write", "--permission-mode", "acceptEdits"},
			want: []string{"-p", "--output-format", "stream-json", "--allowedTools", clarifyReadOnlyTools, "--permission-mode", "acceptEdits", "--strict-mcp-config"},
		},
		{
			name: "replace equals form",
			args: []string{"-p", "--allowedTools=Bash Write"},
			want: []string{"-p", "--allowedTools=" + clarifyReadOnlyTools, "--strict-mcp-config"},
		},
		{
			name: "insert before permission-mode",
			args: []string{"-p", "--permission-mode", "acceptEdits"},
			want: []string{"-p", "--allowedTools", clarifyReadOnlyTools, "--permission-mode", "acceptEdits", "--strict-mcp-config"},
		},
		{
			name: "append with terminator when no whitelist",
			args: []string{"-p"},
			want: []string{"-p", "--allowedTools", clarifyReadOnlyTools, "--permission-mode", "plan", "--strict-mcp-config"},
		},
		{
			name:     "allow selected MCP tools",
			args:     []string{"-p", "--allowedTools", "Bash", "--permission-mode", "acceptEdits"},
			mcpTools: []string{"mcp__jira-stdio__jira_search", "mcp__jira-stdio__jira_get_issue"},
			want:     []string{"-p", "--allowedTools", clarifyReadOnlyTools + " mcp__jira-stdio__jira_search mcp__jira-stdio__jira_get_issue", "--permission-mode", "acceptEdits", "--strict-mcp-config"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := clarifyReadOnlyArgs("claude", tc.args, tc.mcpTools...)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestClarifyAllowedMCPTools(t *testing.T) {
	inv := Invocation{Mode: "clarify", MCPServers: []MCPServer{
		{Name: "jira-stdio", Transport: "stdio", AllowedTools: []string{"jira_search", "jira_get_issue", "jira_search", "bad tool"}},
		{Name: "remote", Transport: "sse", AllowedTools: []string{"remote_read"}},
		{Name: "empty", Transport: "stdio"},
	}}
	want := []string{"mcp__jira-stdio__jira_search", "mcp__jira-stdio__jira_get_issue"}
	if got := clarifyAllowedMCPTools(inv); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	inv.Mode = "run"
	if got := clarifyAllowedMCPTools(inv); got != nil {
		t.Fatalf("run mode tools = %v, want nil", got)
	}
}

func TestClarifyReadOnlyArgsCodex(t *testing.T) {
	got := clarifyReadOnlyArgs("codex", []string{"exec", "--json"})
	want := []string{"exec", "--json", "--sandbox", "read-only"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	got = clarifyReadOnlyArgs("codex", []string{"exec", "--sandbox", "workspace-write"})
	want = []string{"exec", "--sandbox", "read-only"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	got = clarifyReadOnlyArgs("codex", []string{"exec", "--sandbox=danger-full-access"})
	want = []string{"exec", "--sandbox=read-only"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestClarifyReadOnlyArgsUnknownAdapterUnchanged(t *testing.T) {
	args := []string{"run", "--mode", "json"}
	if got := clarifyReadOnlyArgs("deepseek", args); !reflect.DeepEqual(got, args) {
		t.Fatalf("got %v, want %v", got, args)
	}
}
