package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/service"
	"hotpotato/api/internal/store"
)

type projectIssueCountsDTO struct {
	Active int `json:"active"`
	Review int `json:"review"`
	Done   int `json:"done"`
}

type projectDTO struct {
	ID                    string                `json:"id"`
	WorkspaceID           string                `json:"workspace_id"`
	Name                  string                `json:"name"`
	Description           string                `json:"description"`
	Status                string                `json:"status"`
	DefaultPlaybookID     *string               `json:"default_playbook_id"`
	DefaultPlaybookName   string                `json:"default_playbook_name"`
	DefaultRepositoryID   *string               `json:"default_repository_id"`
	DefaultRepositoryName string                `json:"default_repository_name"`
	IssueCounts           projectIssueCountsDTO `json:"issue_counts"`
	CreatedAt             time.Time             `json:"created_at"`
	UpdatedAt             time.Time             `json:"updated_at"`
	ArchivedAt            *time.Time            `json:"archived_at"`
}

type projectsResponse struct {
	Projects   []projectDTO `json:"projects"`
	NextCursor *string      `json:"next_cursor"`
}

type projectRepositoryDTO struct {
	RepositoryID string `json:"repository_id"`
	Name         string `json:"name"`
	Mode         string `json:"mode"`
	IsDefault    bool   `json:"is_default"`
}

type projectRepositoriesResponse struct {
	Repositories []projectRepositoryDTO `json:"repositories"`
}

type createProjectRequest struct {
	Name              string `json:"name"`
	Description       string `json:"description"`
	DefaultPlaybookID string `json:"default_playbook_id"`
}

type updateProjectRequest struct {
	Name              *string `json:"name"`
	Description       *string `json:"description"`
	DefaultPlaybookID *string `json:"default_playbook_id"`
}

type replaceProjectRepositoriesRequest struct {
	RepositoryIDs       []string `json:"repository_ids"`
	DefaultRepositoryID string   `json:"default_repository_id"`
}

func toProjectDTO(project domain.Project) projectDTO {
	return projectDTO{
		ID: project.ID, WorkspaceID: project.WorkspaceID, Name: project.Name,
		Description: project.Description, Status: project.Status,
		DefaultPlaybookID:     project.DefaultPlaybookID,
		DefaultPlaybookName:   project.DefaultPlaybookName,
		DefaultRepositoryID:   project.DefaultRepositoryID,
		DefaultRepositoryName: project.DefaultRepositoryName,
		IssueCounts: projectIssueCountsDTO{
			Active: project.IssueCounts.Active,
			Review: project.IssueCounts.Review,
			Done:   project.IssueCounts.Done,
		},
		CreatedAt: project.CreatedAt, UpdatedAt: project.UpdatedAt,
		ArchivedAt: project.ArchivedAt,
	}
}

func (s *Server) projectContext(w http.ResponseWriter, r *http.Request) (domain.Workspace, domain.Membership, bool) {
	return s.agentContext(w, r)
}

func (s *Server) handleListProjects(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.projectContext(w, r)
	if !ok {
		return
	}
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 50 {
			s.writeServiceError(w, r, apperr.BadRequest("invalid_limit", "limit 必须在 1 到 50 之间。"))
			return
		}
		limit = parsed
	}
	var before *store.ProjectCursor
	if raw := r.URL.Query().Get("cursor"); raw != "" {
		cursor, err := decodeProjectCursor(raw)
		if err != nil {
			s.writeServiceError(w, r, apperr.BadRequest("invalid_cursor", "分页游标无效。"))
			return
		}
		before = cursor
	}
	projects, hasMore, err := s.projects.List(
		r.Context(), workspace.ID, r.URL.Query().Get("status"), limit, before,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]projectDTO, 0, len(projects))
	for _, project := range projects {
		items = append(items, toProjectDTO(project))
	}
	response := projectsResponse{Projects: items}
	if hasMore && len(projects) > 0 {
		last := projects[len(projects)-1]
		cursor := encodeProjectCursor(last.CreatedAt, last.ID)
		response.NextCursor = &cursor
	}
	writeData(w, http.StatusOK, response)
}

func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.projectContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以创建项目。"))
		return
	}
	var req createProjectRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	project, err := s.projects.Create(r.Context(), workspace.ID, membership.UserID,
		service.ProjectCreateInput{
			Name: req.Name, Description: req.Description,
			DefaultPlaybookID: req.DefaultPlaybookID,
		})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, toProjectDTO(project))
}

func (s *Server) handleGetProject(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.projectContext(w, r)
	if !ok {
		return
	}
	project, err := s.projects.Get(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toProjectDTO(project))
}

func (s *Server) handleUpdateProject(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.projectContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以修改项目。"))
		return
	}
	var req updateProjectRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	project, err := s.projects.Update(r.Context(), workspace.ID, r.PathValue("id"),
		service.ProjectPatch{
			Name: req.Name, Description: req.Description,
			DefaultPlaybookID: req.DefaultPlaybookID,
		})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toProjectDTO(project))
}

func (s *Server) handleArchiveProject(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.projectContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以归档项目。"))
		return
	}
	project, err := s.projects.Archive(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toProjectDTO(project))
}

func (s *Server) handleRestoreProject(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.projectContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以恢复项目。"))
		return
	}
	project, err := s.projects.Restore(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toProjectDTO(project))
}

func (s *Server) handleListProjectRepositories(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.projectContext(w, r)
	if !ok {
		return
	}
	items, err := s.projects.Repositories(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	repositories := make([]projectRepositoryDTO, 0, len(items))
	for _, item := range items {
		repositories = append(repositories, projectRepositoryDTO{
			RepositoryID: item.RepositoryID, Name: item.Name,
			Mode: item.Mode, IsDefault: item.IsDefault,
		})
	}
	writeData(w, http.StatusOK, projectRepositoriesResponse{Repositories: repositories})
}

func (s *Server) handleReplaceProjectRepositories(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.projectContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以修改项目仓库。"))
		return
	}
	var req replaceProjectRepositoriesRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	items, err := s.projects.ReplaceRepositories(
		r.Context(), workspace.ID, r.PathValue("id"),
		req.RepositoryIDs, req.DefaultRepositoryID,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	repositories := make([]projectRepositoryDTO, 0, len(items))
	for _, item := range items {
		repositories = append(repositories, projectRepositoryDTO{
			RepositoryID: item.RepositoryID, Name: item.Name,
			Mode: item.Mode, IsDefault: item.IsDefault,
		})
	}
	writeData(w, http.StatusOK, projectRepositoriesResponse{Repositories: repositories})
}

func (s *Server) handleListProjectIssues(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.projectContext(w, r)
	if !ok {
		return
	}
	if _, err := s.projects.Get(r.Context(), workspace.ID, r.PathValue("id")); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 50 {
			s.writeServiceError(w, r, apperr.BadRequest("invalid_limit", "limit 必须在 1 到 50 之间。"))
			return
		}
		limit = parsed
	}
	var before *store.IssueCursor
	if raw := r.URL.Query().Get("cursor"); raw != "" {
		cursor, err := decodeIssueCursor(raw)
		if err != nil {
			s.writeServiceError(w, r, apperr.BadRequest("invalid_cursor", "分页游标无效。"))
			return
		}
		before = cursor
	}
	issues, hasMore, err := s.issues.List(
		r.Context(), workspace.ID, r.PathValue("id"), limit, before,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]issueSummaryDTO, 0, len(issues))
	for _, issue := range issues {
		items = append(items, toIssueSummaryDTO(issue))
	}
	response := issueListResponse{Issues: items}
	if hasMore && len(issues) > 0 {
		last := issues[len(issues)-1]
		cursor := encodeIssueCursor(last.CreatedAt, last.ID)
		response.NextCursor = &cursor
	}
	writeData(w, http.StatusOK, response)
}

func encodeProjectCursor(createdAt time.Time, id string) string {
	return encodeIssueCursor(createdAt, id)
}

func decodeProjectCursor(raw string) (*store.ProjectCursor, error) {
	parsed, err := decodeIssueCursor(raw)
	if err != nil {
		return nil, err
	}
	return &store.ProjectCursor{CreatedAt: parsed.CreatedAt, ID: parsed.ID}, nil
}
