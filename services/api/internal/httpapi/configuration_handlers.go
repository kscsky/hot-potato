package httpapi

import (
	"net/http"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/service"
)

type squadMemberDTO struct {
	UserID      string  `json:"user_id"`
	DisplayName string  `json:"display_name"`
	AgentID     *string `json:"agent_id"`
	AgentName   string  `json:"agent_name"`
	AgentColor  string  `json:"agent_color"`
}

type squadDTO struct {
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	Description string           `json:"description"`
	CreatedAt   time.Time        `json:"created_at"`
	UpdatedAt   time.Time        `json:"updated_at"`
	Members     []squadMemberDTO `json:"members"`
}

type squadsResponse struct {
	Squads []squadDTO `json:"squads"`
}

type squadRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type squadMemberRequest struct {
	UserID  string  `json:"user_id"`
	AgentID *string `json:"agent_id"`
}

type squadMembersRequest struct {
	Members []squadMemberRequest `json:"members"`
}

type playbookStepDTO struct {
	ID           string `json:"id"`
	Position     int    `json:"position"`
	Title        string `json:"title"`
	Brief        string `json:"brief"`
	AssigneeKind string `json:"assignee_kind"`
	AssigneeID   string `json:"assignee_id"`
	AssigneeName string `json:"assignee_name"`
}

type playbookDTO struct {
	ID                string            `json:"id"`
	SquadID           *string           `json:"squad_id"`
	SquadName         string            `json:"squad_name"`
	RepositoryID      *string           `json:"repository_id"`
	RepositoryName    string            `json:"repository_name"`
	Name              string            `json:"name"`
	Description       string            `json:"description"`
	KnowledgeDisabled bool              `json:"knowledge_disabled"`
	Version           int               `json:"version"`
	CreatedAt         time.Time         `json:"created_at"`
	UpdatedAt         time.Time         `json:"updated_at"`
	Steps             []playbookStepDTO `json:"steps"`
}

type playbooksResponse struct {
	Playbooks []playbookDTO `json:"playbooks"`
}

type playbookStepRequest struct {
	Title        string `json:"title"`
	Brief        string `json:"brief"`
	AssigneeKind string `json:"assignee_kind"`
	AssigneeID   string `json:"assignee_id"`
}

type playbookRequest struct {
	Name              string                `json:"name"`
	Description       string                `json:"description"`
	SquadID           *string               `json:"squad_id"`
	RepositoryID      *string               `json:"repository_id"`
	KnowledgeDisabled bool                  `json:"knowledge_disabled"`
	Steps             []playbookStepRequest `json:"steps"`
}

type dispatchRequest struct {
	Title       string  `json:"title"`
	Description string  `json:"description"`
	SquadID     *string `json:"squad_id"`
}

func toSquadDTO(squad domain.Squad) squadDTO {
	members := make([]squadMemberDTO, 0, len(squad.Members))
	for _, member := range squad.Members {
		members = append(members, squadMemberDTO{
			UserID: member.UserID, DisplayName: member.DisplayName,
			AgentID: member.AgentID, AgentName: member.AgentName,
			AgentColor: member.AgentColor,
		})
	}
	return squadDTO{
		ID: squad.ID, Name: squad.Name, Description: squad.Description,
		CreatedAt: squad.CreatedAt, UpdatedAt: squad.UpdatedAt, Members: members,
	}
}

func toPlaybookDTO(playbook domain.Playbook) playbookDTO {
	steps := make([]playbookStepDTO, 0, len(playbook.Steps))
	for _, step := range playbook.Steps {
		steps = append(steps, playbookStepDTO{
			ID: step.ID, Position: step.Position, Title: step.Title, Brief: step.Brief,
			AssigneeKind: step.AssigneeKind, AssigneeID: step.AssigneeID,
			AssigneeName: step.AssigneeName,
		})
	}
	return playbookDTO{
		ID: playbook.ID, SquadID: playbook.SquadID, SquadName: playbook.SquadName,
		RepositoryID: playbook.RepositoryID, RepositoryName: playbook.RepositoryName,
		Name: playbook.Name, Description: playbook.Description,
		KnowledgeDisabled: playbook.KnowledgeDisabled, Version: playbook.Version,
		CreatedAt: playbook.CreatedAt, UpdatedAt: playbook.UpdatedAt, Steps: steps,
	}
}

func toPlaybookInput(req playbookRequest) service.PlaybookInput {
	steps := make([]service.PlaybookStepInput, 0, len(req.Steps))
	for _, step := range req.Steps {
		steps = append(steps, service.PlaybookStepInput{
			Title: step.Title, Brief: step.Brief,
			AssigneeKind: step.AssigneeKind, AssigneeID: step.AssigneeID,
		})
	}
	return service.PlaybookInput{
		Name: req.Name, Description: req.Description, SquadID: req.SquadID,
		RepositoryID:      req.RepositoryID,
		KnowledgeDisabled: req.KnowledgeDisabled, Steps: steps,
	}
}

func (s *Server) handleListSquads(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	squads, err := s.squads.List(r.Context(), workspace.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]squadDTO, 0, len(squads))
	for _, squad := range squads {
		items = append(items, toSquadDTO(squad))
	}
	writeData(w, http.StatusOK, squadsResponse{Squads: items})
}

func (s *Server) handleCreateSquad(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以创建小队。"))
		return
	}
	var req squadRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	squad, err := s.squads.Create(r.Context(), workspace.ID, membership.UserID, service.SquadInput{
		Name: req.Name, Description: req.Description,
	})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, toSquadDTO(squad))
}

func (s *Server) handleGetSquad(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	squad, err := s.squads.Get(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toSquadDTO(squad))
}

func (s *Server) handleUpdateSquad(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以修改小队。"))
		return
	}
	var req squadRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	squad, err := s.squads.Update(r.Context(), workspace.ID, r.PathValue("id"), service.SquadInput{
		Name: req.Name, Description: req.Description,
	})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toSquadDTO(squad))
}

func (s *Server) handleDeleteSquad(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以删除小队。"))
		return
	}
	if err := s.squads.Delete(r.Context(), workspace.ID, r.PathValue("id")); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *Server) handleReplaceSquadMembers(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以调整小队成员。"))
		return
	}
	var req squadMembersRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	inputs := make([]service.SquadMemberInput, 0, len(req.Members))
	for _, member := range req.Members {
		inputs = append(inputs, service.SquadMemberInput{
			UserID: member.UserID, AgentID: member.AgentID,
		})
	}
	squad, err := s.squads.ReplaceMembers(
		r.Context(), workspace.ID, r.PathValue("id"), inputs,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toSquadDTO(squad))
}

func (s *Server) handleListPlaybooks(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	playbooks, err := s.playbooks.List(r.Context(), workspace.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]playbookDTO, 0, len(playbooks))
	for _, playbook := range playbooks {
		items = append(items, toPlaybookDTO(playbook))
	}
	writeData(w, http.StatusOK, playbooksResponse{Playbooks: items})
}

func (s *Server) handleCreatePlaybook(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以创建路线模板。"))
		return
	}
	var req playbookRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	playbook, err := s.playbooks.Create(
		r.Context(), workspace.ID, membership.UserID, toPlaybookInput(req),
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, toPlaybookDTO(playbook))
}

func (s *Server) handleGetPlaybook(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	playbook, err := s.playbooks.Get(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toPlaybookDTO(playbook))
}

func (s *Server) handleUpdatePlaybook(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以修改路线模板。"))
		return
	}
	var req playbookRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	playbook, err := s.playbooks.Update(
		r.Context(), workspace.ID, r.PathValue("id"), toPlaybookInput(req),
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toPlaybookDTO(playbook))
}

func (s *Server) handleDeletePlaybook(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以删除路线模板。"))
		return
	}
	if err := s.playbooks.Delete(r.Context(), workspace.ID, r.PathValue("id")); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *Server) handleDispatchPlaybook(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	actor, ok := s.issueActor(r)
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	var req dispatchRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	issueID, err := s.playbooks.Dispatch(
		r.Context(), workspace.ID, actor, r.PathValue("id"),
		service.DispatchInput{
			Title: req.Title, Description: req.Description, SquadID: req.SquadID,
		},
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	detail, err := s.issues.Get(r.Context(), workspace.ID, issueID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, toIssueDetailDTO(detail))
}
