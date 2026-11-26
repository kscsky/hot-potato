package httpapi

import (
	"net/http"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/service"
)

type knowledgeModelProfileDTO struct {
	ID            string     `json:"id"`
	Provider      string     `json:"provider"`
	BaseURL       string     `json:"base_url"`
	Model         string     `json:"model"`
	Dims          int        `json:"dims"`
	APIKeyHint    string     `json:"api_key_hint"`
	Active        bool       `json:"active"`
	LastTestedAt  *time.Time `json:"last_tested_at"`
	LastTestError string     `json:"last_test_error"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func toKnowledgeModelProfileDTO(profile domain.KnowledgeModelProfile) knowledgeModelProfileDTO {
	return knowledgeModelProfileDTO{
		ID: profile.ID, Provider: profile.Provider, BaseURL: profile.BaseURL,
		Model: profile.Model, Dims: profile.Dims, APIKeyHint: profile.APIKeyHint,
		Active: profile.Active, LastTestedAt: profile.LastTestedAt,
		LastTestError: profile.LastTestError, CreatedAt: profile.CreatedAt, UpdatedAt: profile.UpdatedAt,
	}
}

func (s *Server) knowledgeModelContext(
	w http.ResponseWriter, r *http.Request,
) (domain.Workspace, domain.Membership, bool) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return domain.Workspace{}, domain.Membership{}, false
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以管理向量模型。"))
		return domain.Workspace{}, domain.Membership{}, false
	}
	return workspace, membership, true
}

func (s *Server) handleListKnowledgeModels(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	profiles, err := s.knowledge.Models(r.Context(), workspace.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]knowledgeModelProfileDTO, 0, len(profiles))
	for _, profile := range profiles {
		items = append(items, toKnowledgeModelProfileDTO(profile))
	}
	writeData(w, http.StatusOK, map[string]any{"profiles": items})
}

func (s *Server) handleTestKnowledgeModel(w http.ResponseWriter, r *http.Request) {
	_, _, ok := s.knowledgeModelContext(w, r)
	if !ok {
		return
	}
	var input service.KnowledgeModelInput
	if err := decodeJSON(w, r, &input); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	result, err := s.knowledge.TestModel(r.Context(), input)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, result)
}

func (s *Server) handleCreateKnowledgeModel(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.knowledgeModelContext(w, r)
	if !ok {
		return
	}
	var input service.KnowledgeModelInput
	if err := decodeJSON(w, r, &input); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	profile, err := s.knowledge.CreateModel(r.Context(), workspace.ID, membership.UserID, input)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	response := map[string]any{"profile": toKnowledgeModelProfileDTO(profile)}
	if s.knowledge.Memory != nil {
		job, jobErr := s.knowledge.Memory.StartReindexProfile(
			r.Context(), workspace.ID, membership.UserID, profile.ID,
		)
		if jobErr != nil {
			s.writeServiceError(w, r, jobErr)
			return
		}
		response["job"] = toReindexJobDTO(job)
	}
	writeData(w, http.StatusCreated, response)
}

func (s *Server) handleTestSavedKnowledgeModel(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.knowledgeModelContext(w, r)
	if !ok {
		return
	}
	result, err := s.knowledge.TestSavedModel(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, result)
}

func (s *Server) handleActivateKnowledgeModel(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.knowledgeModelContext(w, r)
	if !ok {
		return
	}
	if s.knowledge.Memory == nil {
		s.writeServiceError(w, r, apperr.New(503, "semantic_memory_disabled", "语义索引未启用。"))
		return
	}
	profileID := r.PathValue("id")
	if _, err := s.knowledge.TestSavedModel(r.Context(), workspace.ID, profileID); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	job, err := s.knowledge.Memory.StartReindexProfile(
		r.Context(), workspace.ID, membership.UserID, profileID,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusAccepted, map[string]any{"job": toReindexJobDTO(job)})
}

func (s *Server) handleDeleteKnowledgeModel(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.knowledgeModelContext(w, r)
	if !ok {
		return
	}
	if err := s.knowledge.DeleteModel(r.Context(), workspace.ID, r.PathValue("id")); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, map[string]bool{"deleted": true})
}
