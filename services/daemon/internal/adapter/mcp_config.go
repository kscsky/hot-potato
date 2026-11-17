package adapter

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"hotpotato/daemon/internal/mcpproxy"
)

// mcpConfigFileName is written into the run workdir so the CLI can load it and
// the file disappears with the rest of the run directory.
const mcpConfigFileName = ".hotpotato-mcp.json"

// dshMCPPatchFileName is the cordis patch overlay written for dsh runs.
const dshMCPPatchFileName = ".hotpotato-dsh-mcp.cordis.yml"

// SupportsMCPInjection reports whether the adapter can receive resolved MCP
// server configuration. The loop warns once per run for adapters without an
// injection path.
func SupportsMCPInjection(adapterID string) bool {
	switch adapterID {
	case "claude", "codex", "deepseek":
		return true
	default:
		return false
	}
}

// prepareMCPArgs injects the resolved MCP servers into the CLI invocation in
// the dialect each harness understands. Returns baseArgs unchanged for
// adapters without an injection path (the run log warns once per run). In
// clarify mode stdio servers are wrapped in the filtering mcp-proxy and
// remote (sse) servers are skipped entirely.
func (a *ClaudeCodeAdapter) prepareMCPArgs(
	inv Invocation, baseArgs []string,
) ([]string, func(), error) {
	if len(inv.MCPServers) == 0 {
		return baseArgs, func() {}, nil
	}
	switch a.Name() {
	case "claude":
		return claudeMCPArgs(inv, baseArgs)
	case "codex":
		return codexMCPArgs(inv, baseArgs), func() {}, nil
	case "deepseek":
		return dshMCPArgs(inv, baseArgs)
	default:
		return baseArgs, func() {}, nil
	}
}

// stdioCommand resolves the effective argv and env for a stdio server. In
// clarify mode the command is wrapped in the mcp-proxy subcommand and the
// audit sink is appended to the env; servers without an explicit allowlist
// are dropped so precheck fails closed.
func stdioCommand(inv Invocation, server MCPServer) ([]string, map[string]string, bool) {
	parts := strings.Fields(server.Command)
	if len(parts) == 0 {
		return nil, nil, false
	}
	if inv.Mode != "clarify" {
		return parts, server.Env, true
	}
	if len(server.AllowedTools) == 0 {
		return nil, nil, false
	}
	self, err := os.Executable()
	if err != nil || self == "" {
		return nil, nil, false
	}
	env := make(map[string]string, len(server.Env)+1)
	for key, value := range server.Env {
		env[key] = value
	}
	if inv.WorkDir != "" {
		env[mcpproxy.AuditEnvVar] = filepath.Join(inv.WorkDir, mcpproxy.AuditFileName)
	}
	return mcpproxy.WrapArgs(self, server.AllowedTools, parts), env, true
}

// skipRemote reports whether a remote (sse) server must be dropped for this
// invocation: clarify mode can only enforce the allowlist on stdio servers.
func skipRemote(inv Invocation) bool {
	return inv.Mode == "clarify"
}

// claudeMCPArgs writes the resolved MCP servers as a Claude-compatible
// mcpServers config file and returns args with --mcp-config inserted before
// the prompt. --mcp-config takes exactly one value, so placing it at the
// front keeps variadic flags (e.g. --allowedTools) from swallowing it.
func claudeMCPArgs(inv Invocation, baseArgs []string) ([]string, func(), error) {
	servers := make(map[string]any, len(inv.MCPServers))
	for _, server := range inv.MCPServers {
		name := strings.TrimSpace(server.Name)
		if name == "" {
			continue
		}
		switch server.Transport {
		case "stdio":
			parts, env, ok := stdioCommand(inv, server)
			if !ok {
				continue
			}
			entry := map[string]any{"command": parts[0]}
			if len(parts) > 1 {
				entry["args"] = parts[1:]
			}
			if len(env) > 0 {
				entry["env"] = env
			}
			servers[name] = entry
		case "sse":
			if skipRemote(inv) {
				continue
			}
			entry := map[string]any{"type": "sse", "url": server.URL}
			if len(server.Headers) > 0 {
				entry["headers"] = server.Headers
			}
			servers[name] = entry
		}
	}
	if len(servers) == 0 {
		return baseArgs, func() {}, nil
	}
	payload, err := json.Marshal(map[string]any{"mcpServers": servers})
	if err != nil {
		return nil, nil, err
	}
	path, cleanup, err := writeRunFile(inv.WorkDir, mcpConfigFileName, payload)
	if err != nil {
		return nil, nil, fmt.Errorf("写入 MCP 配置失败: %v", err)
	}
	args := make([]string, 0, len(baseArgs)+2)
	args = append(args, "--mcp-config", path)
	return append(args, baseArgs...), cleanup, nil
}

// codexMCPArgs translates the resolved servers into `-c mcp_servers.*`
// overrides. -c is a global Codex option, so placing the flags in front of
// baseArgs (which starts with the exec subcommand) keeps the trailing prompt
// positional untouched. Streamable HTTP servers get url only; arbitrary
// headers have no Codex equivalent and are dropped.
func codexMCPArgs(inv Invocation, baseArgs []string) []string {
	overrides := make([]string, 0, len(inv.MCPServers)*4)
	for _, server := range inv.MCPServers {
		name := tomlBareKey(server.Name)
		if name == "" {
			continue
		}
		prefix := "mcp_servers." + name + "."
		switch server.Transport {
		case "stdio":
			parts, env, ok := stdioCommand(inv, server)
			if !ok {
				continue
			}
			overrides = append(overrides, "-c", prefix+"command="+tomlBasicString(parts[0]))
			if len(parts) > 1 {
				overrides = append(overrides, "-c", prefix+"args="+tomlStringArray(parts[1:]))
			}
			for _, key := range sortedKeys(env) {
				if tomlBareKey(key) != key {
					continue
				}
				overrides = append(overrides, "-c",
					prefix+"env."+key+"="+tomlBasicString(env[key]))
			}
		case "sse":
			if skipRemote(inv) {
				continue
			}
			if strings.TrimSpace(server.URL) == "" {
				continue
			}
			overrides = append(overrides, "-c", prefix+"url="+tomlBasicString(server.URL))
		}
	}
	if len(overrides) == 0 {
		return baseArgs
	}
	args := make([]string, 0, len(overrides)+len(baseArgs))
	return append(append(args, overrides...), baseArgs...)
}

// dshMCPArgs writes a cordis patch overlay with one dsh-mcp-client plugin
// instance per server and appends --patch to the launcher flags. The launcher
// flags (--profile/--patch) must precede the positional prompt, and baseArgs
// always does.
func dshMCPArgs(inv Invocation, baseArgs []string) ([]string, func(), error) {
	var builder strings.Builder
	inserted := 0
	for _, server := range inv.MCPServers {
		name := dshServerName(server.Name)
		if name == "" {
			continue
		}
		var entry strings.Builder
		switch server.Transport {
		case "stdio":
			parts, env, ok := stdioCommand(inv, server)
			if !ok {
				continue
			}
			entry.WriteString("        transport: stdio\n")
			entry.WriteString("        command: " + yamlScalar(parts[0]) + "\n")
			if len(parts) > 1 {
				entry.WriteString("        args:\n")
				for _, part := range parts[1:] {
					entry.WriteString("          - " + yamlScalar(part) + "\n")
				}
			}
			if len(env) > 0 {
				entry.WriteString("        env:\n")
				for _, key := range sortedKeys(env) {
					entry.WriteString("          " + yamlScalar(key) + ": " +
						yamlScalar(env[key]) + "\n")
				}
			}
		case "sse":
			if skipRemote(inv) {
				continue
			}
			if strings.TrimSpace(server.URL) == "" {
				continue
			}
			entry.WriteString("        transport: streamable-http\n")
			entry.WriteString("        url: " + yamlScalar(server.URL) + "\n")
			if len(server.Headers) > 0 {
				entry.WriteString("        headers:\n")
				for _, key := range sortedKeys(server.Headers) {
					entry.WriteString("          " + yamlScalar(key) + ": " +
						yamlScalar(server.Headers[key]) + "\n")
				}
			}
		default:
			continue
		}
		if inserted == 0 {
			builder.WriteString("- insert:\n")
		}
		builder.WriteString("    - id: " + yamlScalar("hp-mcp-"+name) + "\n")
		builder.WriteString("      name: " + yamlScalar("@deepseek-ai/dsh-mcp-client") + "\n")
		builder.WriteString("      config:\n")
		builder.WriteString("        serverName: " + yamlScalar(name) + "\n")
		builder.WriteString(entry.String())
		inserted++
	}
	if inserted == 0 {
		return baseArgs, func() {}, nil
	}
	path, cleanup, err := writeRunFile(
		inv.WorkDir, dshMCPPatchFileName, []byte(builder.String()))
	if err != nil {
		return nil, nil, fmt.Errorf("写入 MCP 配置失败: %v", err)
	}
	args := append(append([]string{}, baseArgs...), "--patch", path)
	return args, cleanup, nil
}

// writeRunFile writes payload into dir (or a fresh temp dir when empty) and
// returns the path plus a cleanup that removes it.
func writeRunFile(dir, name string, payload []byte) (string, func(), error) {
	var err error
	if strings.TrimSpace(dir) == "" {
		if dir, err = os.MkdirTemp("", "hp-mcp-"); err != nil {
			return "", nil, err
		}
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		return "", nil, err
	}
	return path, func() { _ = os.Remove(path) }, nil
}

// tomlBasicString quotes s as a TOML basic string. JSON escaping is a subset
// of TOML basic-string escaping, so json.Marshal is sufficient.
func tomlBasicString(value string) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return `""`
	}
	return string(encoded)
}

func tomlStringArray(values []string) string {
	parts := make([]string, 0, len(values))
	for _, value := range values {
		parts = append(parts, tomlBasicString(value))
	}
	return "[" + strings.Join(parts, ",") + "]"
}

// tomlBareKey returns name when it is a valid TOML bare key, "" otherwise.
// Bare keys keep the -c dotted overrides parseable.
func tomlBareKey(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	for _, r := range name {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' ||
			r >= '0' && r <= '9' || r == '_' || r == '-' {
			continue
		}
		return ""
	}
	return name
}

// dshServerName normalizes a product MCP name to dsh's
// ^[A-Za-z0-9_-]{1,32}$ serverName rule.
func dshServerName(name string) string {
	name = strings.TrimSpace(name)
	var builder strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z',
			r >= '0' && r <= '9', r == '_', r == '-':
			builder.WriteRune(r)
		default:
			builder.WriteByte('-')
		}
		if builder.Len() >= 32 {
			break
		}
	}
	return strings.Trim(builder.String(), "-")
}

// yamlScalar quotes a string for the hand-written patch YAML. Single-quoted
// YAML scalars escape a quote by doubling it.
func yamlScalar(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

func sortedKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
