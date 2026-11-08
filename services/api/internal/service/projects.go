package service

import (
	"context"
	"strings"
	"unicode/utf8"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

type Projects struct {
	Store *store.Store
}

func NewProjects(st *store.Store) *Projects {
	return &Projects{Store: st}
}

type ProjectCreateInput struct {
	Name              string
	Description       string
	DefaultPlaybookID string
}

type ProjectPatch struct {
	Name              *string
	Description       *string
	DefaultPlaybookID *string
}

func (p *Projects) List(
	ctx context.Context, workspaceID, status string,
	limit int, before *store.ProjectCursor,
) ([]domain.Project, bool, error) {
	if status != "" && status != "active" && status != "archived" {
		return nil, false, apperr.Validation(map[string]string{
			"status": "status 只能是 active 或 archived。",
		})
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	projects, err := p.Store.ListProjects(ctx, p.Store.Pool, workspaceID, status, limit+1, before)
	if err != nil {
		return nil, false, apperr.Cause(err)
	}
	hasMore := len(projects) > limit
	if hasMore {
		projects = projects[:limit]
	}
	return projects, hasMore, nil
}

func (p *Projects) Get(ctx context.Context, workspaceID, projectID string) (domain.Project, error) {
	project, err := p.Store.ProjectByID(ctx, p.Store.Pool, workspaceID, projectID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Project{}, apperr.NotFound("project_not_found", "找不到项目")
		}
		return domain.Project{}, apperr.Cause(err)
	}
	return project, nil
}

func (p *Projects) Create(
	ctx context.Context, workspaceID, actorID string, input ProjectCreateInput,
) (domain.Project, error) {
	name, description, playbookID, fields, err := p.normalize(ctx, workspaceID, input)
	if err != nil {
		return domain.Project{}, err
	}
	if len(fields) > 0 {
		return domain.Project{}, apperr.Validation(fields)
	}
	project, err := p.Store.CreateProject(
		ctx, p.Store.Pool, workspaceID, name, description, playbookID, actorID,
	)
	if err != nil {
		if store.IsUniqueViolation(err) {
			return domain.Project{}, apperr.Conflict("project_name_taken", "同名项目已经存在。")
		}
		return domain.Project{}, apperr.Cause(err)
	}
	return project, nil
}

func (p *Projects) Update(
	ctx context.Context, workspaceID, projectID string, patch ProjectPatch,
) (domain.Project, error) {
	existing, err := p.Get(ctx, workspaceID, projectID)
	if err != nil {
		return domain.Project{}, err
	}
	name := existing.Name
	if patch.Name != nil {
		name = *patch.Name
	}
	description := existing.Description
	if patch.Description != nil {
		description = *patch.Description
	}
	playbook := ""
	if existing.DefaultPlaybookID != nil {
		playbook = *existing.DefaultPlaybookID
	}
	if patch.DefaultPlaybookID != nil {
		playbook = *patch.DefaultPlaybookID
	}
	normalized, normalizedDescription, playbookID, fields, err := p.normalize(
		ctx, workspaceID, ProjectCreateInput{
			Name: name, Description: description, DefaultPlaybookID: playbook,
		},
	)
	if err != nil {
		return domain.Project{}, err
	}
	if len(fields) > 0 {
		return domain.Project{}, apperr.Validation(fields)
	}
	updated, err := p.Store.UpdateProject(
		ctx, p.Store.Pool, workspaceID, projectID, normalized, normalizedDescription, playbookID,
	)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Project{}, apperr.NotFound("project_not_found", "找不到项目")
		}
		if store.IsUniqueViolation(err) {
			return domain.Project{}, apperr.Conflict("project_name_taken", "同名项目已经存在。")
		}
		return domain.Project{}, apperr.Cause(err)
	}
	return updated, nil
}

func (p *Projects) Archive(
	ctx context.Context, workspaceID, projectID string,
) (domain.Project, error) {
	project, err := p.Store.ArchiveProject(ctx, p.Store.Pool, workspaceID, projectID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Project{}, apperr.Conflict("project_not_archivable", "项目不存在或已经归档。")
		}
		return domain.Project{}, apperr.Cause(err)
	}
	return project, nil
}

func (p *Projects) Restore(
	ctx context.Context, workspaceID, projectID string,
) (domain.Project, error) {
	project, err := p.Store.RestoreProject(ctx, p.Store.Pool, workspaceID, projectID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Project{}, apperr.Conflict("project_not_restorable", "项目不存在或没有归档。")
		}
		return domain.Project{}, apperr.Cause(err)
	}
	return project, nil
}

func (p *Projects) Repositories(
	ctx context.Context, workspaceID, projectID string,
) ([]domain.ProjectRepository, error) {
	if _, err := p.Get(ctx, workspaceID, projectID); err != nil {
		return nil, err
	}
	items, err := p.Store.ProjectRepositories(ctx, p.Store.Pool, projectID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return items, nil
}

func (p *Projects) ReplaceRepositories(
	ctx context.Context, workspaceID, projectID string,
	repositoryIDs []string, defaultRepositoryID string,
) ([]domain.ProjectRepository, error) {
	if _, err := p.Get(ctx, workspaceID, projectID); err != nil {
		return nil, err
	}
	defaultRepositoryID = strings.TrimSpace(defaultRepositoryID)
	seen := map[string]bool{}
	unique := make([]string, 0, len(repositoryIDs))
	fields := map[string]string{}
	for _, raw := range repositoryIDs {
		repositoryID := strings.TrimSpace(raw)
		if repositoryID == "" || seen[repositoryID] {
			fields["repository_ids"] = "仓库列表不能为空或重复。"
			continue
		}
		if _, err := p.Store.RepositoryByID(ctx, p.Store.Pool, workspaceID, repositoryID); err != nil {
			if store.IsNotFound(err) {
				fields["repository_ids"] = "仓库必须属于当前工作区。"
				continue
			}
			return nil, apperr.Cause(err)
		}
		seen[repositoryID] = true
		unique = append(unique, repositoryID)
	}
	if defaultRepositoryID != "" && !seen[defaultRepositoryID] {
		fields["default_repository_id"] = "默认仓库必须包含在仓库列表中。"
	}
	if len(fields) > 0 {
		return nil, apperr.Validation(fields)
	}

	tx, err := p.Store.Pool.Begin(ctx)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := p.Store.ReplaceProjectRepositories(ctx, tx, projectID, unique, defaultRepositoryID); err != nil {
		return nil, apperr.Cause(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, apperr.Cause(err)
	}
	items, err := p.Store.ProjectRepositories(ctx, p.Store.Pool, projectID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return items, nil
}

func (p *Projects) normalize(
	ctx context.Context, workspaceID string, input ProjectCreateInput,
) (string, string, *string, map[string]string, error) {
	name := strings.TrimSpace(input.Name)
	description := strings.TrimSpace(input.Description)
	fields := map[string]string{}
	if name == "" {
		fields["name"] = "请填写项目名称。"
	} else if utf8.RuneCountInString(name) > 80 {
		fields["name"] = "名称最多 80 个字符。"
	}
	if utf8.RuneCountInString(description) > 2000 {
		fields["description"] = "说明最多 2000 个字符。"
	}
	playbookID := strings.TrimSpace(input.DefaultPlaybookID)
	var playbookPtr *string
	if playbookID != "" {
		if _, err := p.Store.PlaybookByID(ctx, p.Store.Pool, workspaceID, playbookID); err != nil {
			if store.IsNotFound(err) {
				fields["default_playbook_id"] = "请选择当前工作区的路线模板。"
			} else {
				return "", "", nil, nil, apperr.Cause(err)
			}
		} else {
			playbookPtr = &playbookID
		}
	}
	return name, description, playbookPtr, fields, nil
}
