package adapter

import "strings"

var clarifyReadOnlyTools = "Read Glob Grep WebFetch WebSearch"

// clarifyReadOnlyArgs restricts built-in file tools during clarify/preflight.
// Explicitly allowed MCP tools use a separate user-configured allowlist.
// Variadic flags such as --allowedTools must keep a non-variadic flag after
// them, because the prompt is appended last and would otherwise be swallowed
// as a flag value.
func clarifyReadOnlyArgs(id string, args []string, mcpTools ...string) []string {
	switch id {
	case "claude":
		return claudeClarifyArgs(args, mcpTools)
	case "codex":
		return codexClarifyArgs(args)
	default:
		return args
	}
}

func claudeClarifyArgs(args []string, mcpTools []string) []string {
	allowedTools := clarifyReadOnlyTools
	if len(mcpTools) > 0 {
		allowedTools += " " + strings.Join(mcpTools, " ")
	}
	out := make([]string, 0, len(args)+4)
	replaced := false
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--allowedTools" || arg == "--allowed-tools" {
			// Drop the flag and its variadic values, then re-add the flag with
			// the read-only set and explicitly allowed MCP tools.
			for index+1 < len(args) && !strings.HasPrefix(args[index+1], "--") {
				index++
			}
			out = append(out, arg, allowedTools)
			replaced = true
			continue
		}
		if strings.HasPrefix(arg, "--allowedTools=") || strings.HasPrefix(arg, "--allowed-tools=") {
			name := strings.SplitN(arg, "=", 2)[0]
			out = append(out, name+"="+allowedTools)
			replaced = true
			continue
		}
		out = append(out, arg)
	}
	if replaced {
		return claudeStrictMCPConfig(out)
	}
	// No tool whitelist configured: insert one and terminate it with a
	// non-variadic flag so the appended prompt stays the prompt.
	insertAt := len(out)
	for index, arg := range out {
		if arg == "--permission-mode" || strings.HasPrefix(arg, "--permission-mode=") {
			insertAt = index
			break
		}
	}
	result := make([]string, 0, len(out)+4)
	result = append(result, out[:insertAt]...)
	result = append(result, "--allowedTools", allowedTools)
	if insertAt == len(out) {
		result = append(result, "--permission-mode", "plan")
	}
	return claudeStrictMCPConfig(append(result, out[insertAt:]...))
}

func claudeStrictMCPConfig(args []string) []string {
	for _, arg := range args {
		if arg == "--strict-mcp-config" {
			return args
		}
	}
	return append(args, "--strict-mcp-config")
}

func clarifyAllowedMCPTools(inv Invocation) []string {
	if inv.Mode != "clarify" {
		return nil
	}
	seen := make(map[string]bool)
	var tools []string
	for _, server := range inv.MCPServers {
		name := strings.TrimSpace(server.Name)
		if server.Transport != "stdio" || name == "" || strings.ContainsAny(name, " \t\r\n") {
			continue
		}
		for _, rawTool := range server.AllowedTools {
			tool := strings.TrimSpace(rawTool)
			if tool == "" || strings.ContainsAny(tool, " \t\r\n,") {
				continue
			}
			qualified := "mcp__" + name + "__" + tool
			if !seen[qualified] {
				seen[qualified] = true
				tools = append(tools, qualified)
			}
		}
	}
	return tools
}

// applyModelArg appends a --model override after the configured args; the
// trailing --permission-mode keeps it safe from variadic flags, and the
// prompt is appended later so it stays the prompt.
func applyModelArg(args []string, model string) []string {
	model = strings.TrimSpace(model)
	if model == "" {
		return args
	}
	out := append(append([]string{}, args...), "--model", model)
	return out
}

func codexClarifyArgs(args []string) []string {
	out := make([]string, 0, len(args)+2)
	replaced := false
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if (arg == "--sandbox" || arg == "-s") && index+1 < len(args) {
			out = append(out, arg, "read-only")
			index++
			replaced = true
			continue
		}
		if strings.HasPrefix(arg, "--sandbox=") {
			out = append(out, "--sandbox=read-only")
			replaced = true
			continue
		}
		out = append(out, arg)
	}
	if !replaced {
		out = append(out, "--sandbox", "read-only")
	}
	return out
}
