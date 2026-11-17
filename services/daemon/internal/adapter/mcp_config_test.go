package adapter

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func mcpTestAdapter(id string) *ClaudeCodeAdapter {
	return NewCLIAdapter(id, "fake-cli", []string{"--profile", "headless"}, time.Minute)
}

func mcpTestServers() []MCPServer {
	return []MCPServer{
		{
			Name:      "jira-stdio",
			Transport: "stdio",
			Command:   "uvx mcp-atlassian --verbose",
			Env:       map[string]string{"JIRA_URL": "https://jira.example.com"},
		},
		{
			Name:      "remote",
			Transport: "sse",
			URL:       "http://127.0.0.1:8765/sse",
			Headers:   map[string]string{"Authorization": "Bearer token"},
		},
	}
}

func TestPrepareMCPArgsClaude(t *testing.T) {
	dir := t.TempDir()
	adapter := mcpTestAdapter("claude")
	args, cleanup, err := adapter.prepareMCPArgs(
		Invocation{WorkDir: dir, MCPServers: mcpTestServers()}, []string{"-p"})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if len(args) < 3 || args[0] != "--mcp-config" {
		t.Fatalf("args = %v", args)
	}
	payload, err := os.ReadFile(args[1])
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]map[string]map[string]any
	if err := json.Unmarshal(payload, &config); err != nil {
		t.Fatal(err)
	}
	stdio := config["mcpServers"]["jira-stdio"]
	if stdio["command"] != "uvx" {
		t.Fatalf("stdio entry = %v", stdio)
	}
	sse := config["mcpServers"]["remote"]
	if sse["type"] != "sse" || sse["url"] != "http://127.0.0.1:8765/sse" {
		t.Fatalf("sse entry = %v", sse)
	}
}

func TestPrepareMCPArgsCodex(t *testing.T) {
	adapter := mcpTestAdapter("codex")
	args, cleanup, err := adapter.prepareMCPArgs(
		Invocation{WorkDir: t.TempDir(), MCPServers: mcpTestServers()},
		[]string{"exec", "--json"})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, `-c mcp_servers.jira-stdio.command="uvx"`) {
		t.Fatalf("missing command override: %v", args)
	}
	if !strings.Contains(joined, `mcp_servers.jira-stdio.args=["mcp-atlassian","--verbose"]`) {
		t.Fatalf("missing args override: %v", args)
	}
	if !strings.Contains(joined, `mcp_servers.jira-stdio.env.JIRA_URL="https://jira.example.com"`) {
		t.Fatalf("missing env override: %v", args)
	}
	if !strings.Contains(joined, `-c mcp_servers.remote.url="http://127.0.0.1:8765/sse"`) {
		t.Fatalf("missing url override: %v", args)
	}
	// -c 覆盖必须放在 exec 子命令之前，提示词位置不被破坏。
	if args[len(args)-2] != "exec" || args[len(args)-1] != "--json" {
		t.Fatalf("base args not preserved at tail: %v", args)
	}
	if args[0] != "-c" {
		t.Fatalf("overrides must lead: %v", args)
	}
}

func TestPrepareMCPArgsDeepseek(t *testing.T) {
	dir := t.TempDir()
	adapter := mcpTestAdapter("deepseek")
	args, cleanup, err := adapter.prepareMCPArgs(
		Invocation{WorkDir: dir, MCPServers: mcpTestServers()},
		[]string{"--profile", "headless"})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if len(args) != 4 || args[2] != "--patch" {
		t.Fatalf("args = %v", args)
	}
	payload, err := os.ReadFile(args[3])
	if err != nil {
		t.Fatal(err)
	}
	patch := string(payload)
	for _, want := range []string{
		"- insert:",
		"id: 'hp-mcp-jira-stdio'",
		"name: '@deepseek-ai/dsh-mcp-client'",
		"serverName: 'jira-stdio'",
		"transport: stdio",
		"command: 'uvx'",
		"- 'mcp-atlassian'",
		"'JIRA_URL': 'https://jira.example.com'",
		"transport: streamable-http",
		"url: 'http://127.0.0.1:8765/sse'",
		"'Authorization': 'Bearer token'",
	} {
		if !strings.Contains(patch, want) {
			t.Fatalf("patch missing %q:\n%s", want, patch)
		}
	}
}

func TestPrepareMCPArgsDeepseekSanitizesNames(t *testing.T) {
	adapter := mcpTestAdapter("deepseek")
	servers := []MCPServer{{
		Name: "my server!" + strings.Repeat("x", 40), Transport: "stdio", Command: "srv",
	}}
	args, cleanup, err := adapter.prepareMCPArgs(
		Invocation{WorkDir: t.TempDir(), MCPServers: servers}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	payload, _ := os.ReadFile(args[1])
	patch := string(payload)
	if !strings.Contains(patch, "serverName: 'my-server-") {
		t.Fatalf("sanitized name missing:\n%s", patch)
	}
	// dsh serverName 上限 32 字符。
	for _, line := range strings.Split(patch, "\n") {
		if strings.Contains(line, "serverName:") {
			name := strings.Trim(strings.TrimSpace(strings.TrimPrefix(
				strings.TrimSpace(line), "serverName:")), "'")
			if len(name) > 32 {
				t.Fatalf("serverName too long: %q", name)
			}
		}
	}
}

func TestPrepareMCPArgsSkipsClarifyAndUnknownAdapters(t *testing.T) {
	servers := mcpTestServers()
	// clarify 模式下没有显式放行清单的服务器一律不注入（fail-closed）。
	for _, id := range []string{"claude", "codex", "deepseek"} {
		adapter := mcpTestAdapter(id)
		base := []string{"base"}
		args, _, err := adapter.prepareMCPArgs(
			Invocation{WorkDir: t.TempDir(), Mode: "clarify", MCPServers: servers}, base)
		if err != nil {
			t.Fatal(err)
		}
		if len(args) != 1 || args[0] != "base" {
			t.Fatalf("%s clarify args = %v", id, args)
		}
	}
	for _, id := range []string{"gemini", "pi", "fake"} {
		adapter := mcpTestAdapter(id)
		base := []string{"base"}
		args, _, err := adapter.prepareMCPArgs(
			Invocation{WorkDir: t.TempDir(), MCPServers: servers}, base)
		if err != nil {
			t.Fatal(err)
		}
		if len(args) != 1 || args[0] != "base" {
			t.Fatalf("%s args = %v", id, args)
		}
		if SupportsMCPInjection(id) {
			t.Fatalf("%s must not claim MCP support", id)
		}
	}
	for _, id := range []string{"claude", "codex", "deepseek"} {
		if !SupportsMCPInjection(id) {
			t.Fatalf("%s must claim MCP support", id)
		}
	}
}

func TestPrepareMCPArgsClarifyWrapsProxy(t *testing.T) {
	servers := []MCPServer{
		{
			Name: "jira-stdio", Transport: "stdio",
			Command:      "uvx mcp-atlassian --verbose",
			Env:          map[string]string{"JIRA_URL": "https://jira.example.com"},
			AllowedTools: []string{"jira_search_issues", "jira_get_issue"},
		},
		{
			Name: "remote", Transport: "sse", URL: "http://127.0.0.1:8765/sse",
			AllowedTools: []string{"search"},
		},
	}
	self, _ := os.Executable()

	claude := mcpTestAdapter("claude")
	dir := t.TempDir()
	args, cleanup, err := claude.prepareMCPArgs(
		Invocation{WorkDir: dir, Mode: "clarify", MCPServers: servers}, []string{"-p"})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	payload, err := os.ReadFile(args[1])
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]map[string]map[string]any
	if err := json.Unmarshal(payload, &config); err != nil {
		t.Fatal(err)
	}
	if _, skipped := config["mcpServers"]["remote"]; skipped {
		t.Fatalf("sse server must be skipped in clarify: %v", config)
	}
	stdio := config["mcpServers"]["jira-stdio"]
	if stdio["command"] != self {
		t.Fatalf("clarify stdio command = %v, want proxy %q", stdio["command"], self)
	}
	proxyArgs, _ := stdio["args"].([]any)
	joined := make([]string, 0, len(proxyArgs))
	for _, part := range proxyArgs {
		joined = append(joined, part.(string))
	}
	wantPrefix := []string{
		"mcp-proxy", "--allowed", "jira_search_issues,jira_get_issue",
		"--", "uvx", "mcp-atlassian", "--verbose",
	}
	if strings.Join(joined, " ") != strings.Join(wantPrefix, " ") {
		t.Fatalf("proxy args = %v", joined)
	}
	env, _ := stdio["env"].(map[string]any)
	if env["JIRA_URL"] != "https://jira.example.com" {
		t.Fatalf("env lost: %v", env)
	}
	if audit, ok := env["HP_MCP_AUDIT_FILE"].(string); !ok ||
		!strings.HasSuffix(audit, ".hotpotato-mcp-audit.jsonl") {
		t.Fatalf("audit env missing: %v", env)
	}

	codex := mcpTestAdapter("codex")
	codexArgs, codexCleanup, err := codex.prepareMCPArgs(
		Invocation{WorkDir: t.TempDir(), Mode: "clarify", MCPServers: servers},
		[]string{"exec"})
	if err != nil {
		t.Fatal(err)
	}
	defer codexCleanup()
	codexJoined := strings.Join(codexArgs, " ")
	if !strings.Contains(codexJoined, "mcp-proxy") ||
		!strings.Contains(codexJoined, "jira_search_issues,jira_get_issue") {
		t.Fatalf("codex clarify overrides missing proxy: %v", codexArgs)
	}
	if strings.Contains(codexJoined, "mcp_servers.remote") {
		t.Fatalf("codex clarify must skip sse: %v", codexArgs)
	}
}

func TestPrepareMCPArgsCodexSkipsInvalid(t *testing.T) {
	adapter := mcpTestAdapter("codex")
	servers := []MCPServer{
		{Name: "有空格的名字", Transport: "stdio", Command: "srv"},
		{Name: "ok", Transport: "stdio", Command: "  "},
		{Name: "ok2", Transport: "sse", URL: ""},
	}
	args, cleanup, err := adapter.prepareMCPArgs(
		Invocation{WorkDir: t.TempDir(), MCPServers: servers}, []string{"exec"})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if len(args) != 1 || args[0] != "exec" {
		t.Fatalf("invalid servers must produce no overrides: %v", args)
	}
}

func TestCodexTOMLEscaping(t *testing.T) {
	adapter := mcpTestAdapter("codex")
	servers := []MCPServer{{
		Name:      "quote",
		Transport: "stdio",
		Command:   `C:\tools\srv\server.exe --say "hi"`,
		Env:       map[string]string{"PATH": `C:\a\b`},
	}}
	args, _, err := adapter.prepareMCPArgs(
		Invocation{WorkDir: t.TempDir(), MCPServers: servers}, nil)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, `"C:\\tools\\srv\\server.exe"`) {
		t.Fatalf("windows path not escaped: %v", args)
	}
	if !strings.Contains(joined, `args=["--say","\"hi\""]`) {
		t.Fatalf("quote not escaped: %v", args)
	}
}
