package service

import (
	"context"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

type Repositories struct {
	Store *store.Store
}

func NewRepositories(st *store.Store) *Repositories {
	return &Repositories{Store: st}
}

type RepositoryInput struct {
	Name          string
	Kind          string
	Provider      string
	RemoteURL     string
	DefaultBranch string
	ExecutionMode string
}

type RepositoryStatus struct {
	Repository     domain.Repository   `json:"repository"`
	Runtimes       []RepositoryRuntime `json:"runtimes"`
	BusyIssueID    *string             `json:"busy_issue_id"`
	BusyIssueTitle string              `json:"busy_issue_title"`
	BusySince      *time.Time          `json:"busy_since"`
	QueuedRuns     int                 `json:"queued_runs"`
}

type RepositoryRuntime struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Online     bool       `json:"online"`
	Worktree   bool       `json:"worktree"`
	Git        bool       `json:"git"`
	Path       string     `json:"path"`
	ReportedAt *time.Time `json:"reported_at"`
}

func (r *Repositories) List(ctx context.Context, workspaceID string) ([]domain.Repository, error) {
	repositories, err := r.Store.ListRepositories(ctx, r.Store.Pool, workspaceID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return repositories, nil
}

func (r *Repositories) Get(ctx context.Context, workspaceID, repositoryID string) (domain.Repository, error) {
	repository, err := r.Store.RepositoryByID(ctx, r.Store.Pool, workspaceID, repositoryID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Repository{}, apperr.NotFound("repository_not_found", "找不到仓库")
		}
		return domain.Repository{}, apperr.Internal()
	}
	return repository, nil
}

func (r *Repositories) Create(
	ctx context.Context, workspaceID, actorID string, input RepositoryInput,
) (domain.Repository, error) {
	name, kind, provider, remoteURL, branch, mode, fields := normalizeRepository(input)
	if len(fields) > 0 {
		return domain.Repository{}, apperr.Validation(fields)
	}
	repository, err := r.Store.CreateRepository(
		ctx, r.Store.Pool, workspaceID, name, kind, provider, remoteURL, branch, mode, actorID,
	)
	if err != nil {
		if store.IsUniqueViolation(err) {
			return domain.Repository{}, apperr.Conflict("repository_exists", "同名仓库已经存在。")
		}
		return domain.Repository{}, apperr.Cause(err)
	}
	return repository, nil
}

func (r *Repositories) Update(
	ctx context.Context, workspaceID, repositoryID string, input RepositoryInput,
) (domain.Repository, error) {
	if _, err := r.Get(ctx, workspaceID, repositoryID); err != nil {
		return domain.Repository{}, err
	}
	name, kind, provider, remoteURL, branch, mode, fields := normalizeRepository(input)
	if len(fields) > 0 {
		return domain.Repository{}, apperr.Validation(fields)
	}
	repository, err := r.Store.UpdateRepository(
		ctx, r.Store.Pool, workspaceID, repositoryID, name, kind, provider, remoteURL, branch, mode,
	)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Repository{}, apperr.NotFound("repository_not_found", "找不到仓库")
		}
		if store.IsUniqueViolation(err) {
			return domain.Repository{}, apperr.Conflict("repository_exists", "同名仓库已经存在。")
		}
		return domain.Repository{}, apperr.Cause(err)
	}
	return repository, nil
}

func (r *Repositories) Archive(ctx context.Context, workspaceID, repositoryID string) error {
	archived, err := r.Store.ArchiveRepository(ctx, r.Store.Pool, workspaceID, repositoryID)
	if err != nil {
		return apperr.Internal()
	}
	if !archived {
		return apperr.NotFound("repository_not_found", "找不到仓库")
	}
	return nil
}

func (r *Repositories) Status(ctx context.Context, workspaceID, repositoryID string) (RepositoryStatus, error) {
	repository, err := r.Get(ctx, workspaceID, repositoryID)
	if err != nil {
		return RepositoryStatus{}, err
	}
	runtimes, err := r.Store.ListRuntimes(ctx, r.Store.Pool, workspaceID)
	if err != nil {
		return RepositoryStatus{}, apperr.Cause(err)
	}
	mappings, err := r.Store.RuntimeRepositoryMappings(ctx, r.Store.Pool, repositoryID)
	if err != nil {
		return RepositoryStatus{}, apperr.Cause(err)
	}
	mappingByRuntime := map[string]store.RuntimeRepositoryMapping{}
	for _, mapping := range mappings {
		mappingByRuntime[mapping.RuntimeID] = mapping
	}
	occupation, err := r.Store.RepositoryOccupation(ctx, r.Store.Pool, repositoryID)
	if err != nil {
		return RepositoryStatus{}, apperr.Cause(err)
	}
	status := RepositoryStatus{
		Repository: repository, Runtimes: []RepositoryRuntime{},
		BusyIssueTitle: occupation.IssueTitle,
		BusySince:      occupation.Since,
		QueuedRuns:     occupation.Queued,
	}
	if occupation.IssueID != "" {
		status.BusyIssueID = &occupation.IssueID
	}
	for _, runtime := range runtimes {
		if runtime.RevokedAt != nil {
			continue
		}
		mapping, mapped := mappingByRuntime[runtime.ID]
		if !mapped {
			// 只展示为这个仓库显式绑定过本地路径的运行时。
			continue
		}
		reportedAt := mapping.ReportedAt
		status.Runtimes = append(status.Runtimes, RepositoryRuntime{
			ID: runtime.ID, Name: runtime.Name,
			Online:   runtime.IsOnline(time.Now()),
			Worktree: runtime.Capabilities["worktree"],
			Git:      runtime.Capabilities["git"],
			Path:     mapping.Path, ReportedAt: &reportedAt,
		})
	}
	return status, nil
}

func normalizeRepository(input RepositoryInput) (string, string, string, string, string, string, map[string]string) {
	fields := map[string]string{}
	name := strings.TrimSpace(input.Name)
	kind := strings.TrimSpace(input.Kind)
	provider := strings.TrimSpace(input.Provider)
	remoteURL := strings.TrimSpace(input.RemoteURL)
	branch := strings.TrimSpace(input.DefaultBranch)
	mode := strings.TrimSpace(input.ExecutionMode)
	if name == "" {
		fields["name"] = "请填写名称。"
	} else if utf8.RuneCountInString(name) > 80 {
		fields["name"] = "名称最多 80 个字符。"
	}
	if kind == "" {
		kind = "git"
	}
	if kind != "git" && kind != "workdir" {
		fields["kind"] = "kind 只能是 git 或 workdir。"
	}
	if provider != "local" && provider != "git" {
		fields["provider"] = "provider 只能是 local 或 git。"
	}
	if remoteURL != "" {
		parsed, err := url.Parse(remoteURL)
		if err != nil || parsed.Host == "" {
			fields["remote_url"] = "远端地址无效。"
		}
	}
	if branch == "" {
		branch = "main"
	}
	if mode == "" {
		mode = "worktree"
	}
	if mode != "direct" && mode != "worktree" {
		fields["execution_mode"] = "execution_mode 只能是 direct 或 worktree。"
	}
	if kind == "workdir" {
		// 工作目录不做 git 校验：直接执行，分支与 worktree 字段仅作展示占位。
		mode = "direct"
	}
	return name, kind, provider, remoteURL, branch, mode, fields
}

// SetKind 由 daemon 绑定流程调用：把位置从 git 降级为 workdir（或反向升级）。
func (r *Repositories) SetKind(
	ctx context.Context, workspaceID, repositoryID, kind string,
) (domain.Repository, error) {
	if kind != "git" && kind != "workdir" {
		return domain.Repository{}, apperr.Validation(map[string]string{
			"kind": "kind 只能是 git 或 workdir。",
		})
	}
	repository, err := r.Get(ctx, workspaceID, repositoryID)
	if err != nil {
		return domain.Repository{}, err
	}
	changed, err := r.Store.SetRepositoryKind(ctx, r.Store.Pool, workspaceID, repositoryID, kind)
	if err != nil {
		return domain.Repository{}, apperr.Cause(err)
	}
	if !changed {
		return domain.Repository{}, apperr.NotFound("repository_not_found", "找不到仓库")
	}
	if kind == "workdir" && repository.ExecutionMode != "direct" {
		// 工作目录只能直接执行，顺带把展示用的执行模式归位。
		if _, err := r.Store.UpdateRepository(
			ctx, r.Store.Pool, workspaceID, repositoryID,
			repository.Name, kind, repository.Provider, repository.RemoteURL,
			repository.DefaultBranch, "direct",
		); err != nil {
			return domain.Repository{}, apperr.Cause(err)
		}
	}
	return r.Get(ctx, workspaceID, repositoryID)
}

func repositoryBranch(issueID string) string {
	clean := strings.ReplaceAll(issueID, "-", "")
	if len(clean) > 12 {
		clean = clean[:12]
	}
	return "hotpotato/" + clean
}
