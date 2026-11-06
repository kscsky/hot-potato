package httpapi

import (
	"net/http"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/service"
)

type skillDTO struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Content     string     `json:"content"`
	ArchivedAt  *time.Time `json:"archived_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	AgentNames  []string   `json:"agent_names"`
}

type skillsResponse struct {
	Skills []skillDTO `json:"skills"`
}

type skillRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Content     string `json:"content"`
}

type skillBindingsRequest struct {
	SkillIDs []string `json:"skill_ids"`
}

func toSkillDTO(skill domain.Skill) skillDTO {
	agentNames := skill.AgentNames
	if agentNames == nil {
		agentNames = []string{}
	}
	return skillDTO{
		ID: skill.ID, Name: skill.Name, Description: skill.Description,
		Content: skill.Content, ArchivedAt: skill.ArchivedAt,
		CreatedAt: skill.CreatedAt, UpdatedAt: skill.UpdatedAt,
		AgentNames: agentNames,
	}
}

func (s *Server) handleListSkills(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	skills, err := s.skills.List(r.Context(), workspace.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]skillDTO, 0, len(skills))
	for _, skill := range skills {
		items = append(items, toSkillDTO(skill))
	}
	writeData(w, http.StatusOK, skillsResponse{Skills: items})
}

func (s *Server) handleCreateSkill(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以创建技能。"))
		return
	}
	var req skillRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	skill, err := s.skills.Create(r.Context(), workspace.ID, membership.UserID,
		service.SkillInput{Name: req.Name, Description: req.Description, Content: req.Content})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, toSkillDTO(skill))
}

func (s *Server) handleGetSkill(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	skill, err := s.skills.Get(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toSkillDTO(skill))
}

func (s *Server) handleUpdateSkill(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以修改技能。"))
		return
	}
	var req skillRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	skill, err := s.skills.Update(r.Context(), workspace.ID, r.PathValue("id"),
		service.SkillInput{Name: req.Name, Description: req.Description, Content: req.Content})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toSkillDTO(skill))
}

func (s *Server) handleArchiveSkill(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以归档技能。"))
		return
	}
	if err := s.skills.Archive(r.Context(), workspace.ID, r.PathValue("id")); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, map[string]bool{"archived": true})
}

func (s *Server) handleGetAgentSkills(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	skills, err := s.skills.Bindings(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]skillDTO, 0, len(skills))
	for _, skill := range skills {
		items = append(items, toSkillDTO(skill))
	}
	writeData(w, http.StatusOK, skillsResponse{Skills: items})
}

func (s *Server) handleReplaceAgentSkills(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以绑定技能。"))
		return
	}
	var req skillBindingsRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	skills, err := s.skills.ReplaceBindings(
		r.Context(), workspace.ID, r.PathValue("id"), req.SkillIDs,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]skillDTO, 0, len(skills))
	for _, skill := range skills {
		items = append(items, toSkillDTO(skill))
	}
	writeData(w, http.StatusOK, skillsResponse{Skills: items})
}
