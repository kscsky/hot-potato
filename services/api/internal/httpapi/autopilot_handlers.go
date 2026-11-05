package httpapi

import (
	"net/http"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/service"
)

type autopilotDTO struct {
	ID           string     `json:"id"`
	PlaybookID   string     `json:"playbook_id"`
	PlaybookName string     `json:"playbook_name"`
	Name         string     `json:"name"`
	Cron         string     `json:"cron"`
	Timezone     string     `json:"timezone"`
	Enabled      bool       `json:"enabled"`
	NextRunAt    *time.Time `json:"next_run_at"`
	LastRunAt    *time.Time `json:"last_run_at"`
	LastResult   string     `json:"last_result"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type autopilotsResponse struct {
	Autopilots []autopilotDTO `json:"autopilots"`
}

type autopilotRequest struct {
	Name       string `json:"name"`
	Cron       string `json:"cron"`
	Timezone   string `json:"timezone"`
	PlaybookID string `json:"playbook_id"`
	Enabled    bool   `json:"enabled"`
}

type autopilotPatchRequest struct {
	Name       *string `json:"name"`
	Cron       *string `json:"cron"`
	Timezone   *string `json:"timezone"`
	PlaybookID *string `json:"playbook_id"`
	Enabled    *bool   `json:"enabled"`
}

func toAutopilotDTO(autopilot domain.Autopilot) autopilotDTO {
	return autopilotDTO{
		ID: autopilot.ID, PlaybookID: autopilot.PlaybookID,
		PlaybookName: autopilot.PlaybookName, Name: autopilot.Name,
		Cron: autopilot.Cron, Timezone: autopilot.Timezone,
		Enabled: autopilot.Enabled, NextRunAt: autopilot.NextRunAt,
		LastRunAt: autopilot.LastRunAt, LastResult: autopilot.LastResult,
		CreatedAt: autopilot.CreatedAt, UpdatedAt: autopilot.UpdatedAt,
	}
}

func (s *Server) handleListAutopilots(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	autopilots, err := s.autopilots.List(r.Context(), workspace.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]autopilotDTO, 0, len(autopilots))
	for _, autopilot := range autopilots {
		items = append(items, toAutopilotDTO(autopilot))
	}
	writeData(w, http.StatusOK, autopilotsResponse{Autopilots: items})
}

func (s *Server) handleCreateAutopilot(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以创建自动派发。"))
		return
	}
	var req autopilotRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	autopilot, err := s.autopilots.Create(r.Context(), workspace.ID, membership.UserID,
		service.AutopilotInput{
			Name: req.Name, Cron: req.Cron, Timezone: req.Timezone,
			PlaybookID: req.PlaybookID, Enabled: req.Enabled,
		})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, toAutopilotDTO(autopilot))
}

func (s *Server) handleUpdateAutopilot(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以修改自动派发。"))
		return
	}
	var req autopilotPatchRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	autopilot, err := s.autopilots.Update(r.Context(), workspace.ID, r.PathValue("id"),
		service.AutopilotPatch{
			Name: req.Name, Cron: req.Cron, Timezone: req.Timezone,
			PlaybookID: req.PlaybookID, Enabled: req.Enabled,
		})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toAutopilotDTO(autopilot))
}

func (s *Server) handleDeleteAutopilot(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以删除自动派发。"))
		return
	}
	if err := s.autopilots.Delete(r.Context(), workspace.ID, r.PathValue("id")); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *Server) handleRunAutopilot(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以立即运行。"))
		return
	}
	issueID, err := s.autopilots.RunNow(r.Context(), workspace.ID, r.PathValue("id"))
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

func (s *Server) handlePauseAutopilot(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以暂停自动派发。"))
		return
	}
	autopilot, err := s.autopilots.Pause(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toAutopilotDTO(autopilot))
}
