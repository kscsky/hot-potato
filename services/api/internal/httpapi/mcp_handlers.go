package httpapi

import (
	"net/http"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/service"
)

type mcpAgentBindingDTO struct {
	AgentID     string `json:"agent_id"`
	AgentName   string `json:"agent_name"`
	AdapterID   string `json:"adapter_id"`
	RuntimeName string `json:"runtime_name"`
	RuntimeMCP  bool   `json:"runtime_mcp"`
}

type mcpToolDTO struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type mcpServerDTO struct {
	ID           string               `json:"id"`
	Name         string               `json:"name"`
	Transport    string               `json:"transport"`
	Command      string               `json:"command"`
	URL          string               `json:"url"`
	EnvKeys      []string             `json:"env_keys"`
	HeaderKeys   []string             `json:"header_keys"`
	Enabled      bool                 `json:"enabled"`
	Status       string               `json:"status"`
	StatusDetail string               `json:"status_detail"`
	Tools        []mcpToolDTO         `json:"tools"`
	ClarifyTools []string             `json:"clarify_tools"`
	LastProbeAt  *time.Time           `json:"last_probe_at"`
	LastOKAt     *time.Time           `json:"last_ok_at"`
	CreatedAt    time.Time            `json:"created_at"`
	UpdatedAt    time.Time            `json:"updated_at"`
	Agents       []mcpAgentBindingDTO `json:"agents"`
}

type mcpServersResponse struct {
	Servers []mcpServerDTO `json:"servers"`
}

type mcpServerRequest struct {
	Name      string            `json:"name"`
	Transport string            `json:"transport"`
	Command   string            `json:"command"`
	URL       string            `json:"url"`
	Env       map[string]string `json:"env"`
	Headers   map[string]string `json:"headers"`
}

type mcpEnabledRequest struct {
	Enabled bool `json:"enabled"`
}

type mcpAgentsRequest struct {
	AgentIDs []string `json:"agent_ids"`
}

type mcpClarifyToolsRequest struct {
	Tools []string `json:"tools"`
}

type mcpProbeJobDTO struct {
	ID          string     `json:"id"`
	MCPServerID string     `json:"mcp_server_id"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	FinishedAt  *time.Time `json:"finished_at"`
}

func toMCPServerDTO(server domain.MCPServer) mcpServerDTO {
	bindings := make([]mcpAgentBindingDTO, 0, len(server.AgentBindings))
	for _, binding := range server.AgentBindings {
		bindings = append(bindings, mcpAgentBindingDTO{
			AgentID: binding.AgentID, AgentName: binding.AgentName,
			AdapterID: binding.AdapterID, RuntimeName: binding.RuntimeName,
			RuntimeMCP: binding.RuntimeMCP,
		})
	}
	envKeys := server.EnvKeys
	if envKeys == nil {
		envKeys = []string{}
	}
	headerKeys := server.HeaderKeys
	if headerKeys == nil {
		headerKeys = []string{}
	}
	tools := make([]mcpToolDTO, 0, len(server.Tools))
	for _, tool := range server.Tools {
		tools = append(tools, mcpToolDTO{Name: tool.Name, Description: tool.Description})
	}
	clarifyTools := server.ClarifyTools
	if clarifyTools == nil {
		clarifyTools = []string{}
	}
	return mcpServerDTO{
		ID: server.ID, Name: server.Name, Transport: server.Transport,
		Command: server.Command, URL: server.URL,
		EnvKeys: envKeys, HeaderKeys: headerKeys,
		Enabled: server.Enabled, Status: server.Status,
		StatusDetail: server.StatusDetail, Tools: tools,
		ClarifyTools: clarifyTools,
		LastProbeAt:  server.LastProbeAt, LastOKAt: server.LastOKAt,
		CreatedAt: server.CreatedAt, UpdatedAt: server.UpdatedAt,
		Agents: bindings,
	}
}

func (s *Server) handleListMCPServers(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	servers, err := s.mcp.List(r.Context(), workspace.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]mcpServerDTO, 0, len(servers))
	for _, server := range servers {
		items = append(items, toMCPServerDTO(server))
	}
	writeData(w, http.StatusOK, mcpServersResponse{Servers: items})
}

func (s *Server) handleCreateMCPServer(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以添加 MCP 服务器。"))
		return
	}
	var req mcpServerRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	server, err := s.mcp.Create(r.Context(), workspace.ID, membership.UserID,
		service.MCPServerInput{
			Name: req.Name, Transport: req.Transport, Command: req.Command,
			URL: req.URL, Env: req.Env, Headers: req.Headers,
		})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, toMCPServerDTO(server))
}

func (s *Server) handleUpdateMCPServer(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以修改 MCP 服务器。"))
		return
	}
	var req mcpServerRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	server, err := s.mcp.Update(r.Context(), workspace.ID, r.PathValue("id"),
		service.MCPServerInput{
			Name: req.Name, Transport: req.Transport, Command: req.Command,
			URL: req.URL, Env: req.Env, Headers: req.Headers,
		})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toMCPServerDTO(server))
}

func (s *Server) handleSetMCPServerEnabled(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以启停 MCP 服务器。"))
		return
	}
	var req mcpEnabledRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	if err := s.mcp.SetEnabled(r.Context(), workspace.ID, r.PathValue("id"), req.Enabled); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	server, err := s.mcp.Get(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toMCPServerDTO(server))
}

func (s *Server) handleArchiveMCPServer(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以删除 MCP 服务器。"))
		return
	}
	if err := s.mcp.Archive(r.Context(), workspace.ID, r.PathValue("id")); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, map[string]bool{"archived": true})
}

func (s *Server) handleReplaceMCPServerAgents(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以绑定智能体。"))
		return
	}
	var req mcpAgentsRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	server, err := s.mcp.ReplaceAgents(r.Context(), workspace.ID, r.PathValue("id"), req.AgentIDs)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toMCPServerDTO(server))
}

func (s *Server) handleRevealMCPServerSecrets(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以查看 MCP 密钥。"))
		return
	}
	env, headers, err := s.mcp.RevealSecrets(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, map[string]any{"env": env, "headers": headers})
}

func (s *Server) handleSetMCPClarifyTools(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以配置预检工具权限。"))
		return
	}
	var req mcpClarifyToolsRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	server, err := s.mcp.SetClarifyTools(r.Context(), workspace.ID, r.PathValue("id"), req.Tools)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toMCPServerDTO(server))
}

func (s *Server) handleProbeMCPServer(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以发起探测。"))
		return
	}
	job, err := s.mcp.QueueProbe(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusAccepted, mcpProbeJobDTO{
		ID: job.ID, MCPServerID: job.MCPServerID, Status: job.Status,
		CreatedAt: job.CreatedAt,
	})
}
