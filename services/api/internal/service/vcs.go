package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

type VCS struct {
	Store         *store.Store
	Box           *SecretBox
	ClientID      string
	ClientSecret  string
	WebhookSecret string
	APIBase       string
	OAuthBase     string
	PublicURL     string
	WebOrigin     string
	Client        *http.Client
}

func NewVCS(
	st *store.Store, sessionSecret []byte,
	clientID, clientSecret, webhookSecret, apiBase, oauthBase, publicURL, webOrigin string,
) *VCS {
	return &VCS{
		Store: st, Box: NewSecretBox(sessionSecret),
		ClientID: clientID, ClientSecret: clientSecret, WebhookSecret: webhookSecret,
		APIBase: strings.TrimRight(apiBase, "/"), OAuthBase: strings.TrimRight(oauthBase, "/"),
		PublicURL: strings.TrimRight(publicURL, "/"), WebOrigin: strings.TrimRight(webOrigin, "/"),
		Client: &http.Client{Timeout: 15 * time.Second},
	}
}

type GitHubStatus struct {
	Connected    bool
	Configured   bool
	AccountLogin string
	Scopes       []string
	Status       string
}

type GitHubStart struct {
	AuthorizeURL string
	ExpiresAt    time.Time
}

type GitHubRepository struct {
	ID            int64  `json:"id"`
	FullName      string `json:"full_name"`
	Owner         string
	Name          string
	CloneURL      string `json:"clone_url"`
	DefaultBranch string `json:"default_branch"`
	Private       bool   `json:"private"`
}

func (v *VCS) Status(ctx context.Context, workspaceID string) (GitHubStatus, error) {
	status := GitHubStatus{Configured: v.ClientID != "" && v.ClientSecret != ""}
	connection, err := v.Store.VCSConnectionForProvider(ctx, v.Store.Pool, workspaceID, "github")
	if err != nil {
		if store.IsNotFound(err) {
			return status, nil
		}
		return GitHubStatus{}, apperr.Cause(err)
	}
	status.Connected = true
	status.AccountLogin = connection.AccountLogin
	status.Scopes = connection.Scopes
	status.Status = connection.Status
	return status, nil
}

func (v *VCS) Start(ctx context.Context, workspaceID, userID string) (GitHubStart, error) {
	if v.ClientID == "" || v.ClientSecret == "" {
		return GitHubStart{}, apperr.New(503, "github_not_configured", "GitHub 集成未配置。")
	}
	state, err := randomHex(24)
	if err != nil {
		return GitHubStart{}, apperr.Internal()
	}
	expiresAt := time.Now().Add(10 * time.Minute)
	if err := v.Store.CreateVCSOAuthState(ctx, v.Store.Pool, state, workspaceID, userID, expiresAt); err != nil {
		return GitHubStart{}, apperr.Cause(err)
	}
	query := url.Values{}
	query.Set("client_id", v.ClientID)
	query.Set("redirect_uri", v.PublicURL+"/api/vcs/github/callback")
	query.Set("scope", "repo read:user")
	query.Set("state", state)
	return GitHubStart{
		AuthorizeURL: v.OAuthBase + "/login/oauth/authorize?" + query.Encode(),
		ExpiresAt:    expiresAt,
	}, nil
}

type githubTokenResponse struct {
	AccessToken string `json:"access_token"`
	Scope       string `json:"scope"`
	TokenType   string `json:"token_type"`
}

func (v *VCS) Callback(ctx context.Context, code, state string) (string, error) {
	if v.ClientID == "" || v.ClientSecret == "" {
		return "", apperr.NotFound("github_not_configured", "GitHub 集成未配置。")
	}
	workspaceID, userID, err := v.Store.ConsumeVCSOAuthState(ctx, v.Store.Pool, state)
	if err != nil {
		return "", apperr.BadRequest("invalid_state", "OAuth state 无效或已过期。")
	}
	form := url.Values{}
	form.Set("client_id", v.ClientID)
	form.Set("client_secret", v.ClientSecret)
	form.Set("code", code)
	form.Set("redirect_uri", v.PublicURL+"/api/vcs/github/callback")
	req, err := http.NewRequestWithContext(
		ctx, http.MethodPost, v.OAuthBase+"/login/oauth/access_token",
		strings.NewReader(form.Encode()),
	)
	if err != nil {
		return "", apperr.Internal()
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := v.Client.Do(req)
	if err != nil {
		return "", apperr.New(502, "github_unavailable", "GitHub 授权失败。")
	}
	defer res.Body.Close()
	var token githubTokenResponse
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&token); err != nil || token.AccessToken == "" {
		return "", apperr.New(502, "github_unavailable", "GitHub 授权失败。")
	}
	login, err := v.githubLogin(ctx, token.AccessToken)
	if err != nil {
		return "", err
	}
	encrypted, err := v.Box.Encrypt(token.AccessToken)
	if err != nil {
		return "", apperr.Internal()
	}
	scopes := []string{}
	for _, scope := range strings.Split(token.Scope, ",") {
		if trimmed := strings.TrimSpace(scope); trimmed != "" {
			scopes = append(scopes, trimmed)
		}
	}
	if _, err := v.Store.UpsertVCSConnection(
		ctx, v.Store.Pool, workspaceID, "github", login, encrypted, scopes, userID,
	); err != nil {
		return "", apperr.Cause(err)
	}
	workspace, err := v.Store.WorkspaceByIdentifier(ctx, v.Store.Pool, workspaceID)
	if err != nil {
		return v.WebOrigin, nil
	}
	return v.WebOrigin + "/w/" + workspace.Slug + "/settings?github=connected", nil
}

func (v *VCS) Disconnect(ctx context.Context, workspaceID string) error {
	if err := v.Store.DeleteVCSConnection(ctx, v.Store.Pool, workspaceID, "github"); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func (v *VCS) ListRemoteRepositories(
	ctx context.Context, workspaceID, query string, page int,
) ([]GitHubRepository, error) {
	connection, err := v.connection(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	if page <= 0 {
		page = 1
	}
	endpoint := fmt.Sprintf("%s/user/repos?per_page=50&page=%d&sort=updated", v.APIBase, page)
	var repositories []GitHubRepository
	if err := v.githubJSON(ctx, connection, http.MethodGet, endpoint, nil, &repositories); err != nil {
		return nil, err
	}
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return repositories, nil
	}
	filtered := repositories[:0]
	for _, repository := range repositories {
		if strings.Contains(strings.ToLower(repository.FullName), query) {
			filtered = append(filtered, repository)
		}
	}
	return filtered, nil
}

func (v *VCS) ImportRepositories(
	ctx context.Context, workspaceID, actorID string, externalIDs []string,
) ([]domain.Repository, error) {
	connection, err := v.connection(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	imported := make([]domain.Repository, 0, len(externalIDs))
	for _, externalID := range externalIDs {
		externalID = strings.TrimSpace(externalID)
		if externalID == "" {
			continue
		}
		if existing, err := v.Store.RepositoryVCSByExternal(
			ctx, v.Store.Pool, connection.ID, externalID,
		); err == nil {
			repository, err := v.Store.RepositoryByID(
				ctx, v.Store.Pool, workspaceID, existing.RepositoryID,
			)
			if err != nil {
				return nil, apperr.Cause(err)
			}
			imported = append(imported, repository)
			continue
		}
		var remote GitHubRepository
		endpoint := v.APIBase + "/repositories/" + url.PathEscape(externalID)
		if err := v.githubJSON(ctx, connection, http.MethodGet, endpoint, nil, &remote); err != nil {
			return nil, err
		}
		owner, name := splitFullName(remote.FullName)
		defaultBranch := remote.DefaultBranch
		if defaultBranch == "" {
			defaultBranch = "main"
		}
		repository, err := v.Store.CreateRepository(
			ctx, v.Store.Pool, workspaceID, name, "git", "git",
			remote.CloneURL, defaultBranch, "worktree", actorID,
		)
		if err != nil {
			if store.IsUniqueViolation(err) {
				return nil, apperr.Conflict("repository_exists", "同名仓库已经存在。")
			}
			return nil, apperr.Cause(err)
		}
		if _, err := v.Store.CreateRepositoryVCS(
			ctx, v.Store.Pool, repository.ID, connection.ID,
			strconv.FormatInt(remote.ID, 10), owner, name, remote.CloneURL,
		); err != nil {
			return nil, apperr.Cause(err)
		}
		imported = append(imported, repository)
	}
	return imported, nil
}

func (v *VCS) PullRequests(
	ctx context.Context, workspaceID, issueID string,
) ([]domain.PullRequest, error) {
	if _, err := v.Store.IssueByID(ctx, v.Store.Pool, workspaceID, issueID); err != nil {
		if store.IsNotFound(err) {
			return nil, apperr.NotFound("issue_not_found", "找不到任务")
		}
		return nil, apperr.Cause(err)
	}
	items, err := v.Store.PullRequestsForIssue(ctx, v.Store.Pool, issueID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return items, nil
}

func (v *VCS) GetPullRequest(
	ctx context.Context, workspaceID, pullRequestID string,
) (domain.PullRequest, error) {
	pr, err := v.Store.PullRequestByID(ctx, v.Store.Pool, workspaceID, pullRequestID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.PullRequest{}, apperr.NotFound("pull_request_not_found", "找不到 Pull Request")
		}
		return domain.PullRequest{}, apperr.Cause(err)
	}
	return pr, nil
}

func (v *VCS) CreatePullRequest(
	ctx context.Context, workspaceID, issueID, actorID string,
) (domain.PullRequest, error) {
	issue, err := v.Store.IssueByID(ctx, v.Store.Pool, workspaceID, issueID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.PullRequest{}, apperr.NotFound("issue_not_found", "找不到任务")
		}
		return domain.PullRequest{}, apperr.Cause(err)
	}
	if issue.RepositoryID == nil {
		return domain.PullRequest{}, apperr.Validation(map[string]string{
			"repository_id": "任务还没有绑定仓库。",
		})
	}
	mapping, err := v.Store.RepositoryVCSByRepository(
		ctx, v.Store.Pool, *issue.RepositoryID,
	)
	if err != nil {
		return domain.PullRequest{}, apperr.Validation(map[string]string{
			"repository_id": "这个仓库没有关联 GitHub。",
		})
	}
	run, err := v.Store.LatestRunForIssue(ctx, v.Store.Pool, issueID)
	if err != nil || run.Status != "succeeded" || run.RepositoryBranch == "" {
		return domain.PullRequest{}, apperr.Conflict(
			"run_not_finished", "需要一次成功的运行和已推送的分支才能创建 Pull Request。",
		)
	}
	connection, err := v.connection(ctx, workspaceID)
	if err != nil {
		return domain.PullRequest{}, err
	}
	repository, err := v.Store.RepositoryByID(
		ctx, v.Store.Pool, workspaceID, *issue.RepositoryID,
	)
	if err != nil {
		return domain.PullRequest{}, apperr.Cause(err)
	}
	payload := map[string]any{
		"title": issue.Title, "head": run.RepositoryBranch,
		"base": repository.DefaultBranch, "body": issue.Description,
	}
	var response struct {
		ID      int64  `json:"id"`
		Number  int    `json:"number"`
		HTMLURL string `json:"html_url"`
		Title   string `json:"title"`
		State   string `json:"state"`
	}
	endpoint := v.APIBase + "/repos/" + mapping.Owner + "/" + mapping.Name + "/pulls"
	if err := v.githubJSON(ctx, connection, http.MethodPost, endpoint, payload, &response); err != nil {
		return domain.PullRequest{}, err
	}
	return v.Store.UpsertPullRequest(
		ctx, v.Store.Pool, workspaceID, issueID, repository.ID,
		response.Number, strconv.FormatInt(response.ID, 10), response.HTMLURL,
		response.Title, response.State, run.RepositoryBranch, repository.DefaultBranch,
		"unknown", nil,
	)
}

func (v *VCS) HandleWebhook(
	ctx context.Context, event, signature string, rawBody []byte,
) error {
	if v.WebhookSecret == "" {
		return apperr.New(503, "github_not_configured", "GitHub webhook 未配置。")
	}
	if err := verifyGitHubSignature(v.WebhookSecret, signature, rawBody); err != nil {
		return err
	}
	switch event {
	case "pull_request":
		return v.handlePullRequestEvent(ctx, rawBody)
	case "check_run", "check_suite":
		return v.handleCheckEvent(ctx, rawBody)
	default:
		return nil
	}
}

func (v *VCS) handlePullRequestEvent(ctx context.Context, rawBody []byte) error {
	var payload struct {
		Action      string `json:"action"`
		Number      int    `json:"number"`
		PullRequest struct {
			ID       int64      `json:"id"`
			HTMLURL  string     `json:"html_url"`
			Title    string     `json:"title"`
			State    string     `json:"state"`
			Merged   bool       `json:"merged"`
			MergedAt *time.Time `json:"merged_at"`
			Head     struct {
				Ref string `json:"ref"`
			} `json:"head"`
			Base struct {
				Ref string `json:"ref"`
			} `json:"base"`
		} `json:"pull_request"`
		Repository struct {
			ID int64 `json:"id"`
		} `json:"repository"`
	}
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return apperr.BadRequest("invalid_json", "webhook 负载无效。")
	}
	mapping, err := v.Store.RepositoryVCSByExternalAny(
		ctx, v.Store.Pool, strconv.FormatInt(payload.Repository.ID, 10),
	)
	if err != nil {
		return nil
	}
	existing, err := v.Store.PullRequestByRepoNumber(
		ctx, v.Store.Pool, mapping.RepositoryID, payload.Number,
	)
	if err != nil {
		return nil
	}
	state := payload.PullRequest.State
	if payload.PullRequest.Merged {
		state = "merged"
	}
	_, err = v.Store.UpsertPullRequest(
		ctx, v.Store.Pool, existing.WorkspaceID, existing.IssueID, mapping.RepositoryID,
		payload.Number, strconv.FormatInt(payload.PullRequest.ID, 10),
		payload.PullRequest.HTMLURL, payload.PullRequest.Title, state,
		payload.PullRequest.Head.Ref, payload.PullRequest.Base.Ref,
		existing.ChecksState, payload.PullRequest.MergedAt,
	)
	return err
}

func (v *VCS) handleCheckEvent(ctx context.Context, rawBody []byte) error {
	var payload struct {
		CheckRun struct {
			Conclusion   string `json:"conclusion"`
			Status       string `json:"status"`
			PullRequests []struct {
				Number int `json:"number"`
			} `json:"pull_requests"`
		} `json:"check_run"`
		CheckSuite struct {
			Conclusion   string `json:"conclusion"`
			Status       string `json:"status"`
			PullRequests []struct {
				Number int `json:"number"`
			} `json:"pull_requests"`
		} `json:"check_suite"`
		Repository struct {
			ID int64 `json:"id"`
		} `json:"repository"`
	}
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return apperr.BadRequest("invalid_json", "webhook 负载无效。")
	}
	mapping, err := v.Store.RepositoryVCSByExternalAny(
		ctx, v.Store.Pool, strconv.FormatInt(payload.Repository.ID, 10),
	)
	if err != nil {
		return nil
	}
	checks := "unknown"
	status := payload.CheckRun.Status
	conclusion := payload.CheckRun.Conclusion
	if status == "" {
		status = payload.CheckSuite.Status
		conclusion = payload.CheckSuite.Conclusion
	}
	switch {
	case status != "completed":
		checks = "pending"
	case conclusion == "success":
		checks = "success"
	case conclusion != "":
		checks = "failure"
	}
	numbers := []int{}
	for _, pr := range payload.CheckRun.PullRequests {
		numbers = append(numbers, pr.Number)
	}
	for _, pr := range payload.CheckSuite.PullRequests {
		numbers = append(numbers, pr.Number)
	}
	for _, number := range numbers {
		existing, err := v.Store.PullRequestByRepoNumber(
			ctx, v.Store.Pool, mapping.RepositoryID, number,
		)
		if err != nil {
			continue
		}
		_, _ = v.Store.UpsertPullRequest(
			ctx, v.Store.Pool, existing.WorkspaceID, existing.IssueID,
			mapping.RepositoryID, existing.Number, existing.ExternalID,
			existing.URL, existing.Title, existing.State, existing.HeadBranch,
			existing.BaseBranch, checks, existing.MergedAt,
		)
	}
	return nil
}

func (v *VCS) connection(
	ctx context.Context, workspaceID string,
) (domain.VCSConnection, error) {
	connection, err := v.Store.VCSConnectionForProvider(
		ctx, v.Store.Pool, workspaceID, "github",
	)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.VCSConnection{}, apperr.Validation(map[string]string{
				"provider": "请先连接 GitHub。",
			})
		}
		return domain.VCSConnection{}, apperr.Cause(err)
	}
	token, err := v.Box.Decrypt(connection.AccessToken)
	if err != nil {
		return domain.VCSConnection{}, apperr.Internal()
	}
	connection.AccessToken = token
	return connection, nil
}

func (v *VCS) githubLogin(ctx context.Context, token string) (string, error) {
	var user struct {
		Login string `json:"login"`
	}
	if err := v.githubJSON(ctx, domain.VCSConnection{AccessToken: token},
		http.MethodGet, v.APIBase+"/user", nil, &user); err != nil {
		return "", err
	}
	if user.Login == "" {
		return "", apperr.New(502, "github_unavailable", "无法读取 GitHub 账号。")
	}
	return user.Login, nil
}

func (v *VCS) githubJSON(
	ctx context.Context, connection domain.VCSConnection,
	method, endpoint string, payload any, out any,
) error {
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return apperr.Internal()
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return apperr.Internal()
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+connection.AccessToken)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := v.Client.Do(req)
	if err != nil {
		return apperr.New(502, "github_unavailable", "GitHub 暂时不可用。")
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		return apperr.New(502, "github_unavailable", "GitHub 响应读取失败。")
	}
	if res.StatusCode == http.StatusUnauthorized {
		return apperr.New(401, "github_token_invalid", "GitHub 授权已失效，请重新连接。")
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return apperr.New(502, "github_request_failed",
			fmt.Sprintf("GitHub 返回 %d。", res.StatusCode))
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return apperr.New(502, "github_response_invalid", "GitHub 响应格式无效。")
		}
	}
	return nil
}

func splitFullName(value string) (string, string) {
	owner, name, found := strings.Cut(value, "/")
	if !found {
		return "", value
	}
	return owner, name
}

func verifyGitHubSignature(secret, signature string, rawBody []byte) error {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(rawBody)
	provided := strings.TrimPrefix(strings.TrimSpace(signature), "sha256=")
	decoded, err := hex.DecodeString(provided)
	if err != nil || !hmac.Equal(decoded, mac.Sum(nil)) {
		return apperr.New(401, "webhook_signature_invalid", "webhook 签名无效。")
	}
	return nil
}
