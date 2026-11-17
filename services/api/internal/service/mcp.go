package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

const (
	maxMCPName    = 80
	maxMCPCommand = 2000
	maxMCPURL     = 2000
	maxMCPSecrets = 32
)

type MCP struct {
	Store *store.Store
	Box   *SecretBox
}

func NewMCP(st *store.Store, sessionSecret []byte) *MCP {
	return &MCP{Store: st, Box: NewSecretBox(sessionSecret)}
}

type MCPServerInput struct {
	Name      string
	Transport string
	Command   string
	URL       string
	Env       map[string]string
	Headers   map[string]string
}

func (s *MCP) List(ctx context.Context, workspaceID string) ([]domain.MCPServer, error) {
	servers, err := s.Store.ListMCPServers(ctx, s.Store.Pool, workspaceID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return servers, nil
}

func (s *MCP) Get(ctx context.Context, workspaceID, serverID string) (domain.MCPServer, error) {
	server, err := s.Store.MCPServerByID(ctx, s.Store.Pool, workspaceID, serverID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.MCPServer{}, apperr.NotFound("mcp_server_not_found", "找不到这个 MCP 服务器。")
		}
		return domain.MCPServer{}, apperr.Internal()
	}
	if server.ArchivedAt != nil {
		return domain.MCPServer{}, apperr.NotFound("mcp_server_not_found", "找不到这个 MCP 服务器。")
	}
	return server, nil
}

func (s *MCP) Create(
	ctx context.Context, workspaceID, actorID string, input MCPServerInput,
) (domain.MCPServer, error) {
	normalized, fields, err := s.normalize(input)
	if err != nil {
		return domain.MCPServer{}, apperr.Internal()
	}
	if len(fields) > 0 {
		return domain.MCPServer{}, apperr.Validation(fields)
	}
	server, err := s.Store.CreateMCPServer(
		ctx, s.Store.Pool, workspaceID,
		normalized.name, normalized.transport, normalized.command, normalized.url,
		normalized.envCiphertext, normalized.envKeys,
		normalized.headersCiphertext, normalized.headerKeys,
		actorID,
	)
	if err != nil {
		if store.IsUniqueViolation(err) {
			return domain.MCPServer{}, apperr.Conflict("mcp_server_exists", "同名 MCP 服务器已经存在。")
		}
		return domain.MCPServer{}, apperr.Cause(err)
	}
	return server, nil
}

func (s *MCP) Update(
	ctx context.Context, workspaceID, serverID string, input MCPServerInput,
) (domain.MCPServer, error) {
	if _, err := s.Get(ctx, workspaceID, serverID); err != nil {
		return domain.MCPServer{}, err
	}
	normalized, fields, err := s.normalize(input)
	if err != nil {
		return domain.MCPServer{}, apperr.Internal()
	}
	if len(fields) > 0 {
		return domain.MCPServer{}, apperr.Validation(fields)
	}
	server, err := s.Store.UpdateMCPServer(
		ctx, s.Store.Pool, workspaceID, serverID,
		normalized.name, normalized.transport, normalized.command, normalized.url,
		normalized.envCiphertext, normalized.envKeys,
		normalized.headersCiphertext, normalized.headerKeys,
	)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.MCPServer{}, apperr.NotFound("mcp_server_not_found", "找不到这个 MCP 服务器。")
		}
		if store.IsUniqueViolation(err) {
			return domain.MCPServer{}, apperr.Conflict("mcp_server_exists", "同名 MCP 服务器已经存在。")
		}
		return domain.MCPServer{}, apperr.Cause(err)
	}
	return server, nil
}

func (s *MCP) SetEnabled(ctx context.Context, workspaceID, serverID string, enabled bool) error {
	if _, err := s.Get(ctx, workspaceID, serverID); err != nil {
		return err
	}
	ok, err := s.Store.SetMCPServerEnabled(ctx, s.Store.Pool, workspaceID, serverID, enabled)
	if err != nil {
		return apperr.Cause(err)
	}
	if !ok {
		return apperr.NotFound("mcp_server_not_found", "找不到这个 MCP 服务器。")
	}
	return nil
}

const (
	maxMCPClarifyTools     = 256
	maxMCPClarifyToolRunes = 200
)

// SetClarifyTools replaces the precheck allowlist for a server. Unknown tool
// names (not in the last probe result) are dropped so a stale list can never
// silently grow new permissions.
func (s *MCP) SetClarifyTools(
	ctx context.Context, workspaceID, serverID string, tools []string,
) (domain.MCPServer, error) {
	server, err := s.Get(ctx, workspaceID, serverID)
	if err != nil {
		return domain.MCPServer{}, err
	}
	known := make(map[string]bool, len(server.Tools))
	for _, tool := range server.Tools {
		known[tool.Name] = true
	}
	seen := map[string]bool{}
	clean := []string{}
	for index, name := range tools {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] {
			continue
		}
		if utf8.RuneCountInString(name) > maxMCPClarifyToolRunes {
			return domain.MCPServer{}, apperr.Validation(map[string]string{
				fmt.Sprintf("tools[%d]", index): "工具名过长。",
			})
		}
		if len(clean) >= maxMCPClarifyTools {
			return domain.MCPServer{}, apperr.Validation(map[string]string{
				"tools": fmt.Sprintf("预检放行工具最多 %d 个。", maxMCPClarifyTools),
			})
		}
		if !known[name] {
			continue
		}
		seen[name] = true
		clean = append(clean, name)
	}
	if err := s.Store.SetMCPClarifyTools(ctx, s.Store.Pool, workspaceID, serverID, clean); err != nil {
		if store.IsNotFound(err) {
			return domain.MCPServer{}, apperr.NotFound("mcp_server_not_found", "找不到这个 MCP 服务器。")
		}
		return domain.MCPServer{}, apperr.Cause(err)
	}
	return s.Get(ctx, workspaceID, serverID)
}

func (s *MCP) Archive(ctx context.Context, workspaceID, serverID string) error {
	if _, err := s.Get(ctx, workspaceID, serverID); err != nil {
		return err
	}
	ok, err := s.Store.ArchiveMCPServer(ctx, s.Store.Pool, workspaceID, serverID)
	if err != nil {
		return apperr.Cause(err)
	}
	if !ok {
		return apperr.NotFound("mcp_server_not_found", "找不到这个 MCP 服务器。")
	}
	return nil
}

func (s *MCP) ReplaceAgents(
	ctx context.Context, workspaceID, serverID string, agentIDs []string,
) (domain.MCPServer, error) {
	if _, err := s.Get(ctx, workspaceID, serverID); err != nil {
		return domain.MCPServer{}, err
	}
	seen := map[string]bool{}
	unique := []string{}
	for index, id := range agentIDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		if _, err := s.Store.AgentByID(ctx, s.Store.Pool, workspaceID, id); err != nil {
			if store.IsNotFound(err) {
				return domain.MCPServer{}, apperr.Validation(map[string]string{
					fmt.Sprintf("agent_ids[%d]", index): "这个智能体不在当前工作区。",
				})
			}
			return domain.MCPServer{}, apperr.Internal()
		}
		unique = append(unique, id)
	}
	tx, err := s.Store.Pool.Begin(ctx)
	if err != nil {
		return domain.MCPServer{}, apperr.Internal()
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.Store.ReplaceMCPServerAgents(ctx, tx, serverID, unique); err != nil {
		return domain.MCPServer{}, apperr.Cause(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.MCPServer{}, apperr.Internal()
	}
	return s.Get(ctx, workspaceID, serverID)
}

// QueueProbe creates a probe job for a daemon with the mcp capability to pick
// up; an already-pending job for the same server is reused implicitly by the
// claim order, so we simply create a new one each time.
func (s *MCP) QueueProbe(ctx context.Context, workspaceID, serverID string) (domain.MCPProbeJob, error) {
	if _, err := s.Get(ctx, workspaceID, serverID); err != nil {
		return domain.MCPProbeJob{}, err
	}
	job, err := s.Store.CreateMCPProbeJob(ctx, s.Store.Pool, workspaceID, serverID)
	if err != nil {
		return domain.MCPProbeJob{}, apperr.Cause(err)
	}
	return job, nil
}

// AgentConfigs resolves and decrypts the effective MCP configs for an agent.
// Only called on the daemon claim path.
func (s *MCP) AgentConfigs(
	ctx context.Context, workspaceID, agentID string,
) ([]domain.MCPResolvedConfig, error) {
	configs, err := s.Store.AgentMCPConfigs(
		ctx, s.Store.Pool, workspaceID, agentID, s.DecryptMap,
	)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return configs, nil
}

// RevealSecrets returns the decrypted env and headers for a server.
// Meant for owner/admin "view secrets" UI; returns empty maps when no
// ciphertext is stored.
func (s *MCP) RevealSecrets(ctx context.Context, workspaceID, serverID string) (map[string]string, map[string]string, error) {
	envCiphertext, headersCiphertext, err := s.Store.MCPServerCiphertexts(ctx, s.Store.Pool, workspaceID, serverID)
	if err != nil {
		return nil, nil, apperr.Cause(err)
	}
	env, err := s.DecryptMap(envCiphertext)
	if err != nil {
		return nil, nil, apperr.Cause(err)
	}
	headers, err := s.DecryptMap(headersCiphertext)
	if err != nil {
		return nil, nil, apperr.Cause(err)
	}
	return env, headers, nil
}

// DecryptMap unpacks an encrypted KEY=VALUE map; empty ciphertext yields an
// empty map. Only used on daemon-facing paths.
func (s *MCP) DecryptMap(ciphertext string) (map[string]string, error) {
	values := map[string]string{}
	if ciphertext == "" {
		return values, nil
	}
	plain, err := s.Box.Decrypt(ciphertext)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(plain), &values); err != nil {
		return nil, err
	}
	return values, nil
}

type normalizedMCP struct {
	name              string
	transport         string
	command           string
	url               string
	envCiphertext     string
	envKeys           []string
	headersCiphertext string
	headerKeys        []string
}

func (s *MCP) normalize(input MCPServerInput) (normalizedMCP, map[string]string, error) {
	fields := map[string]string{}
	out := normalizedMCP{
		name:       strings.TrimSpace(input.Name),
		transport:  strings.TrimSpace(input.Transport),
		command:    strings.TrimSpace(input.Command),
		url:        strings.TrimSpace(input.URL),
		envKeys:    []string{},
		headerKeys: []string{},
	}
	if out.name == "" {
		fields["name"] = "请填写名称。"
	} else if utf8.RuneCountInString(out.name) > maxMCPName {
		fields["name"] = "名称最多 80 个字符。"
	}
	if out.transport != "stdio" && out.transport != "sse" {
		fields["transport"] = "传输方式只支持 stdio 或 sse。"
	}
	if out.transport == "stdio" {
		if out.command == "" {
			fields["command"] = "请填写启动命令。"
		}
		out.url = ""
	}
	if out.transport == "sse" {
		if out.url == "" {
			fields["url"] = "请填写服务器地址。"
		} else if !strings.HasPrefix(out.url, "https://") && !strings.HasPrefix(out.url, "http://") {
			fields["url"] = "地址必须以 https:// 或 http:// 开头。"
		}
		out.command = ""
	}
	if utf8.RuneCountInString(out.command) > maxMCPCommand {
		fields["command"] = "启动命令过长。"
	}
	if utf8.RuneCountInString(out.url) > maxMCPURL {
		fields["url"] = "地址过长。"
	}
	if len(input.Env) > maxMCPSecrets {
		fields["env"] = "环境变量最多 32 个。"
	}
	if len(input.Headers) > maxMCPSecrets {
		fields["headers"] = "请求头最多 32 个。"
	}
	if len(fields) > 0 {
		return out, fields, nil
	}

	var err error
	if len(input.Env) > 0 {
		if out.envCiphertext, out.envKeys, err = s.seal(input.Env); err != nil {
			return out, fields, err
		}
	}
	if len(input.Headers) > 0 {
		if out.headersCiphertext, out.headerKeys, err = s.seal(input.Headers); err != nil {
			return out, fields, err
		}
	}
	return out, fields, nil
}

func (s *MCP) seal(values map[string]string) (string, []string, error) {
	keys := make([]string, 0, len(values))
	clean := map[string]string{}
	for key, value := range values {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		keys = append(keys, key)
		clean[key] = value
	}
	sort.Strings(keys)
	body, err := json.Marshal(clean)
	if err != nil {
		return "", nil, err
	}
	ciphertext, err := s.Box.Encrypt(string(body))
	if err != nil {
		return "", nil, err
	}
	return ciphertext, keys, nil
}
