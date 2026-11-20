package httpapi

import (
	"net/http"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/service"
)

type agentDTO struct {
	ID                 string    `json:"id"`
	Name               string    `json:"name"`
	Color              string    `json:"color"`
	Initials           string    `json:"initials"`
	Instructions       string    `json:"instructions"`
	Enabled            bool      `json:"enabled"`
	RuntimeID          *string   `json:"runtime_id"`
	RuntimeName        string    `json:"runtime_name"`
	RuntimeOnline      bool      `json:"runtime_online"`
	ExecutionMode      string    `json:"execution_mode"`
	OwnerUserID        *string   `json:"owner_user_id"`
	AdapterID          string    `json:"adapter_id"`
	Model              string    `json:"model"`
	TurnTimeoutMinutes int       `json:"turn_timeout_minutes"`
	MentionEnabled     bool      `json:"mention_enabled"`
	MaxConcurrency     int       `json:"max_concurrency"`
	UsageCount         int       `json:"usage_count"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

type agentsResponse struct {
	Agents []agentDTO `json:"agents"`
}

type createAgentRequest struct {
	Name         string `json:"name"`
	Color        string `json:"color"`
	Initials     string `json:"initials"`
	Instructions string `json:"instructions"`
	RuntimeID    string `json:"runtime_id"`
	OwnerUserID  string `json:"owner_user_id"`
	AdapterID    string `json:"adapter_id"`
}

type updateAgentRequest struct {
	Name               *string `json:"name"`
	Color              *string `json:"color"`
	Initials           *string `json:"initials"`
	Instructions       *string `json:"instructions"`
	Enabled            *bool   `json:"enabled"`
	RuntimeID          *string `json:"runtime_id"`
	OwnerUserID        *string `json:"owner_user_id"`
	AdapterID          *string `json:"adapter_id"`
		Model              *string `json:"model"`
		TurnTimeoutMinutes *int    `json:"turn_timeout_minutes"`
		MentionEnabled     *bool   `json:"mention_enabled"`
		MaxConcurrency     *int    `json:"max_concurrency"`
	}

func toAgentDTO(agent domain.Agent) agentDTO {
	var owner *string
	if agent.OwnerUserID != "" {
		owner = &agent.OwnerUserID
	}
	return agentDTO{
		ID:                 agent.ID,
		Name:               agent.Name,
		Color:              agent.Color,
		Initials:           agent.Initials,
		Instructions:       agent.Instructions,
		Enabled:            agent.Enabled,
		RuntimeID:          agent.RuntimeID,
		RuntimeName:        agent.RuntimeName,
		RuntimeOnline:      agent.RuntimeOnline,
		ExecutionMode:      agent.ExecutionMode,
		OwnerUserID:        owner,
		AdapterID:          agent.AdapterID,
		Model:              agent.Model,
		TurnTimeoutMinutes: agent.TurnTimeoutMinutes,
		MentionEnabled:     agent.MentionEnabled,
		MaxConcurrency:     agent.MaxConcurrency,
		UsageCount:         agent.UsageCount,
		CreatedAt:          agent.CreatedAt,
		UpdatedAt:          agent.UpdatedAt,
	}
}

func (s *Server) agentContext(w http.ResponseWriter, r *http.Request) (domain.Workspace, domain.Membership, bool) {
	workspace, ok := workspaceFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, apperr.WorkspaceNotFound())
		return domain.Workspace{}, domain.Membership{}, false
	}
	membership, ok := membershipFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, apperr.WorkspaceNotFound())
		return domain.Workspace{}, domain.Membership{}, false
	}
	return workspace, membership, true
}

func (s *Server) handleListAgents(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	agents, err := s.agents.List(r.Context(), workspace.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]agentDTO, 0, len(agents))
	for _, agent := range agents {
		items = append(items, toAgentDTO(agent))
	}
	writeData(w, http.StatusOK, agentsResponse{Agents: items})
}

func (s *Server) handleCreateAgent(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以管理智能体。"))
		return
	}

	var req createAgentRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	agent, err := s.agents.Create(r.Context(), workspace.ID, membership.UserID, service.AgentCreateInput{
		Name:         req.Name,
		Color:        req.Color,
		Initials:     req.Initials,
		Instructions: req.Instructions,
		RuntimeID:    req.RuntimeID,
		OwnerUserID:  req.OwnerUserID,
		AdapterID:    req.AdapterID,
	})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, toAgentDTO(agent))
}

func (s *Server) handleGetAgent(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	agent, err := s.agents.Get(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toAgentDTO(agent))
}

func (s *Server) handleUpdateAgent(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以管理智能体。"))
		return
	}

	var req updateAgentRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	agent, err := s.agents.Update(r.Context(), workspace.ID, membership.UserID, r.PathValue("id"), service.AgentPatch{
		Name:               req.Name,
		Color:              req.Color,
		Initials:           req.Initials,
		Instructions:       req.Instructions,
		Enabled:            req.Enabled,
		RuntimeID:          req.RuntimeID,
		OwnerUserID:        req.OwnerUserID,
		AdapterID:          req.AdapterID,
		Model:              req.Model,
		TurnTimeoutMinutes: req.TurnTimeoutMinutes,
		MentionEnabled:     req.MentionEnabled,
		MaxConcurrency:     req.MaxConcurrency,
	})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toAgentDTO(agent))
}

func (s *Server) handleDeleteAgent(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以管理智能体。"))
		return
	}
	if err := s.agents.Delete(r.Context(), workspace.ID, membership.UserID, r.PathValue("id")); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}

type agentActivityRunDTO struct {
	ID         string     `json:"id"`
	IssueID    string     `json:"issue_id"`
	IssueTitle string     `json:"issue_title"`
	Status     string     `json:"status"`
	StartedAt  *time.Time `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

type agentActivityResponse struct {
	Runs      []agentActivityRunDTO `json:"runs"`
	Succeeded int                   `json:"succeeded"`
	Failed    int                   `json:"failed"`
}

func (s *Server) handleAgentActivity(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	activity, err := s.agents.Activity(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	runs := make([]agentActivityRunDTO, 0, len(activity.Runs))
	for _, run := range activity.Runs {
		runs = append(runs, agentActivityRunDTO{
			ID: run.ID, IssueID: run.IssueID, IssueTitle: run.IssueTitle,
			Status: run.Status, StartedAt: run.StartedAt,
			FinishedAt: run.FinishedAt, CreatedAt: run.CreatedAt,
		})
	}
	writeData(w, http.StatusOK, agentActivityResponse{
		Runs: runs, Succeeded: activity.Succeeded, Failed: activity.Failed,
	})
}

type agentDefaultRequest struct {
	Default bool `json:"default"`
}

func (s *Server) handleSetAgentDefault(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以设置默认承接人。"))
		return
	}
	var req agentDefaultRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	updated, err := s.agents.SetDefault(r.Context(), workspace.ID, r.PathValue("id"), req.Default)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, map[string]any{
		"default_agent_id": updated.DefaultAgentID,
	})
}
