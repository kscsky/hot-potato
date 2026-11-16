package httpapi

import (
	"net/http"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/service"
)

type repositoryDTO struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Kind          string     `json:"kind"`
	Provider      string     `json:"provider"`
	RemoteURL     string     `json:"remote_url"`
	DefaultBranch string     `json:"default_branch"`
	ExecutionMode string     `json:"execution_mode"`
	CreatedAt     time.Time  `json:"created_at"`
	ArchivedAt    *time.Time `json:"archived_at"`
}

type repositoriesResponse struct {
	Repositories []repositoryDTO `json:"repositories"`
}

type repositoryRequest struct {
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	Provider      string `json:"provider"`
	RemoteURL     string `json:"remote_url"`
	DefaultBranch string `json:"default_branch"`
	ExecutionMode string `json:"execution_mode"`
}

type repositoryRuntimeDTO struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Online     bool       `json:"online"`
	Worktree   bool       `json:"worktree"`
	Git        bool       `json:"git"`
	Path       string     `json:"path"`
	ReportedAt *time.Time `json:"reported_at"`
}

type repositoryStatusResponse struct {
	Repository     repositoryDTO          `json:"repository"`
	Runtimes       []repositoryRuntimeDTO `json:"runtimes"`
	BusyIssueID    *string                `json:"busy_issue_id"`
	BusyIssueTitle string                 `json:"busy_issue_title"`
	BusySince      *time.Time             `json:"busy_since"`
	QueuedRuns     int                    `json:"queued_runs"`
}

func toRepositoryDTO(repository domain.Repository) repositoryDTO {
	return repositoryDTO{
		ID: repository.ID, Name: repository.Name, Kind: repository.Kind, Provider: repository.Provider,
		RemoteURL: repository.RemoteURL, DefaultBranch: repository.DefaultBranch,
		ExecutionMode: repository.ExecutionMode, CreatedAt: repository.CreatedAt,
		ArchivedAt: repository.ArchivedAt,
	}
}

func toRepositoryInput(req repositoryRequest) service.RepositoryInput {
	return service.RepositoryInput{
		Name: req.Name, Kind: req.Kind, Provider: req.Provider, RemoteURL: req.RemoteURL,
		DefaultBranch: req.DefaultBranch, ExecutionMode: req.ExecutionMode,
	}
}

func (s *Server) handleListRepositories(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	repositories, err := s.repositories.List(r.Context(), workspace.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]repositoryDTO, 0, len(repositories))
	for _, repository := range repositories {
		items = append(items, toRepositoryDTO(repository))
	}
	writeData(w, http.StatusOK, repositoriesResponse{Repositories: items})
}

func (s *Server) handleCreateRepository(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以登记仓库。"))
		return
	}
	var req repositoryRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	repository, err := s.repositories.Create(
		r.Context(), workspace.ID, membership.UserID, toRepositoryInput(req),
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, toRepositoryDTO(repository))
}

func (s *Server) handleGetRepository(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	repository, err := s.repositories.Get(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toRepositoryDTO(repository))
}

func (s *Server) handleUpdateRepository(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以修改仓库。"))
		return
	}
	var req repositoryRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	repository, err := s.repositories.Update(
		r.Context(), workspace.ID, r.PathValue("id"), toRepositoryInput(req),
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toRepositoryDTO(repository))
}

func (s *Server) handleArchiveRepository(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以归档仓库。"))
		return
	}
	if err := s.repositories.Archive(r.Context(), workspace.ID, r.PathValue("id")); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, map[string]bool{"archived": true})
}

func (s *Server) handleRepositoryStatus(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	status, err := s.repositories.Status(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	runtimes := make([]repositoryRuntimeDTO, 0, len(status.Runtimes))
	for _, runtime := range status.Runtimes {
		runtimes = append(runtimes, repositoryRuntimeDTO{
			ID: runtime.ID, Name: runtime.Name, Online: runtime.Online,
			Worktree: runtime.Worktree, Git: runtime.Git,
			Path: runtime.Path, ReportedAt: runtime.ReportedAt,
		})
	}
	writeData(w, http.StatusOK, repositoryStatusResponse{
		Repository: toRepositoryDTO(status.Repository), Runtimes: runtimes,
		BusyIssueID: status.BusyIssueID, BusyIssueTitle: status.BusyIssueTitle,
		BusySince: status.BusySince, QueuedRuns: status.QueuedRuns,
	})
}
