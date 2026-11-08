package httpapi

import (
	"io"
	"net/http"
	"strconv"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
)

type githubStatusDTO struct {
	Configured   bool     `json:"configured"`
	Connected    bool     `json:"connected"`
	AccountLogin string   `json:"account_login"`
	Scopes       []string `json:"scopes"`
	Status       string   `json:"status"`
}

type githubStartDTO struct {
	AuthorizeURL   string    `json:"authorize_url"`
	StateExpiresAt time.Time `json:"state_expires_at"`
}

type githubRepositoryDTO struct {
	ExternalID    string `json:"external_id"`
	FullName      string `json:"full_name"`
	Owner         string `json:"owner"`
	Name          string `json:"name"`
	CloneURL      string `json:"clone_url"`
	DefaultBranch string `json:"default_branch"`
	Private       bool   `json:"private"`
}

type githubRepositoriesResponse struct {
	Repositories []githubRepositoryDTO `json:"repositories"`
}

type pullRequestDTO struct {
	ID           string     `json:"id"`
	IssueID      string     `json:"issue_id"`
	RepositoryID string     `json:"repository_id"`
	ExternalID   string     `json:"external_id"`
	Number       int        `json:"number"`
	URL          string     `json:"url"`
	Title        string     `json:"title"`
	State        string     `json:"state"`
	HeadBranch   string     `json:"head_branch"`
	BaseBranch   string     `json:"base_branch"`
	ChecksState  string     `json:"checks_state"`
	MergedAt     *time.Time `json:"merged_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type pullRequestsResponse struct {
	PullRequests []pullRequestDTO `json:"pull_requests"`
}

func toPullRequestDTO(pr domain.PullRequest) pullRequestDTO {
	return pullRequestDTO{
		ID: pr.ID, IssueID: pr.IssueID, RepositoryID: pr.RepositoryID,
		ExternalID: pr.ExternalID, Number: pr.Number, URL: pr.URL,
		Title: pr.Title, State: pr.State, HeadBranch: pr.HeadBranch,
		BaseBranch: pr.BaseBranch, ChecksState: pr.ChecksState,
		MergedAt: pr.MergedAt, CreatedAt: pr.CreatedAt, UpdatedAt: pr.UpdatedAt,
	}
}

func (s *Server) handleGitHubStatus(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	status, err := s.vcs.Status(r.Context(), workspace.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	scopes := status.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	writeData(w, http.StatusOK, githubStatusDTO{
		Configured: status.Configured, Connected: status.Connected,
		AccountLogin: status.AccountLogin, Scopes: scopes, Status: status.Status,
	})
}

func (s *Server) handleGitHubStart(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以连接 GitHub。"))
		return
	}
	start, err := s.vcs.Start(r.Context(), workspace.ID, membership.UserID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, githubStartDTO{
		AuthorizeURL: start.AuthorizeURL, StateExpiresAt: start.ExpiresAt,
	})
}

func (s *Server) handleGitHubCallback(w http.ResponseWriter, r *http.Request) {
	redirect, err := s.vcs.Callback(
		r.Context(), r.URL.Query().Get("code"), r.URL.Query().Get("state"),
	)
	if err != nil {
		http.Redirect(w, r, s.cfg.WebOrigin+"/settings?github=error", http.StatusFound)
		return
	}
	http.Redirect(w, r, redirect, http.StatusFound)
}

func (s *Server) handleGitHubDisconnect(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以断开 GitHub。"))
		return
	}
	if err := s.vcs.Disconnect(r.Context(), workspace.ID); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleGitHubRepositories(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以导入仓库。"))
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("cursor"))
	items, err := s.vcs.ListRemoteRepositories(
		r.Context(), workspace.ID, r.URL.Query().Get("query"), page,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	views := make([]githubRepositoryDTO, 0, len(items))
	for _, item := range items {
		views = append(views, githubRepositoryDTO{
			ExternalID: strconv.FormatInt(item.ID, 10), FullName: item.FullName,
			Owner: item.Owner, Name: item.Name, CloneURL: item.CloneURL,
			DefaultBranch: item.DefaultBranch, Private: item.Private,
		})
	}
	writeData(w, http.StatusOK, githubRepositoriesResponse{Repositories: views})
}

func (s *Server) handleGitHubImport(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以导入仓库。"))
		return
	}
	var req struct {
		ExternalIDs []string `json:"external_ids"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	repositories, err := s.vcs.ImportRepositories(
		r.Context(), workspace.ID, membership.UserID, req.ExternalIDs,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	views := make([]repositoryDTO, 0, len(repositories))
	for _, repository := range repositories {
		views = append(views, toRepositoryDTO(repository))
	}
	writeData(w, http.StatusOK, repositoriesResponse{Repositories: views})
}

func (s *Server) handleListPullRequests(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	items, err := s.vcs.PullRequests(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	views := make([]pullRequestDTO, 0, len(items))
	for _, item := range items {
		views = append(views, toPullRequestDTO(item))
	}
	writeData(w, http.StatusOK, pullRequestsResponse{PullRequests: views})
}

func (s *Server) handleCreatePullRequest(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	pr, err := s.vcs.CreatePullRequest(
		r.Context(), workspace.ID, r.PathValue("id"), membership.UserID,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, toPullRequestDTO(pr))
}

func (s *Server) handleGetPullRequest(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	pr, err := s.vcs.GetPullRequest(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toPullRequestDTO(pr))
}

func (s *Server) handleGitHubWebhook(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_body", "请求体无效。"))
		return
	}
	if err := s.vcs.HandleWebhook(
		r.Context(), r.Header.Get("X-GitHub-Event"),
		r.Header.Get("X-Hub-Signature-256"), raw,
	); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}
