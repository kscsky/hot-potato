package adapter

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// mcpConfigFileName is written into the run workdir so the CLI can load it and
// the file disappears with the rest of the run directory.
const mcpConfigFileName = ".hotpotato-mcp.json"

// prepareMCPArgs writes the resolved MCP servers as a Claude-compatible
// mcpServers config file and returns args with --mcp-config inserted before
// the prompt. --mcp-config takes exactly one value, so placing it at the
// front keeps variadic flags (e.g. --allowedTools) from swallowing it.
// Returns baseArgs unchanged when there is nothing to inject.
func (a *ClaudeCodeAdapter) prepareMCPArgs(
	inv Invocation, baseArgs []string,
) ([]string, func(), error) {
	if len(inv.MCPServers) == 0 || a.Name() != "claude" || inv.Mode == "clarify" {
		return baseArgs, func() {}, nil
	}
	servers := make(map[string]any, len(inv.MCPServers))
	for _, server := range inv.MCPServers {
		name := strings.TrimSpace(server.Name)
		if name == "" {
			continue
		}
		switch server.Transport {
		case "stdio":
			parts := strings.Fields(server.Command)
			if len(parts) == 0 {
				continue
			}
			entry := map[string]any{"command": parts[0]}
			if len(parts) > 1 {
				entry["args"] = parts[1:]
			}
			if len(server.Env) > 0 {
				entry["env"] = server.Env
			}
			servers[name] = entry
		case "sse":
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
	dir := inv.WorkDir
	if strings.TrimSpace(dir) == "" {
		if dir, err = os.MkdirTemp("", "hp-mcp-"); err != nil {
			return nil, nil, err
		}
	}
	path := filepath.Join(dir, mcpConfigFileName)
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		return nil, nil, fmt.Errorf("写入 MCP 配置失败: %v", err)
	}
	cleanup := func() { _ = os.Remove(path) }
	args := make([]string, 0, len(baseArgs)+2)
	args = append(args, "--mcp-config", path)
	return append(args, baseArgs...), cleanup, nil
}
