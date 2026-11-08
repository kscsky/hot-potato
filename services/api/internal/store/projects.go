package store

import (
	"context"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"hotpotato/api/internal/domain"
)

const projectColumns = `
	p.id::text, p.workspace_id::text, p.name, p.description, p.status,
	COALESCE(p.default_playbook_id::text, ''), COALESCE(pb.name, ''),
	COALESCE(pr.repository_id::text, ''), COALESCE(r.name, ''),
	(SELECT count(*) FROM issues i
	 WHERE i.project_id = p.id AND i.status = 'active')::int,
	(SELECT count(*) FROM issues i
	 WHERE i.project_id = p.id AND EXISTS (
	     SELECT 1 FROM turns t WHERE t.issue_id = i.id AND t.state = 'review'
	 ))::int,
	(SELECT count(*) FROM issues i
	 WHERE i.project_id = p.id AND i.status = 'done')::int,
	COALESCE(p.created_by::text, ''), p.created_at, p.updated_at, p.archived_at
`

const projectFrom = `
	FROM projects p
	LEFT JOIN playbooks pb ON pb.id = p.default_playbook_id
	LEFT JOIN project_repositories pr ON pr.project_id = p.id AND pr.is_default
	LEFT JOIN repositories r ON r.id = pr.repository_id
`

func scanProject(row interface {
	Scan(dest ...any) error
}, project *domain.Project) error {
	var playbookID, repositoryID string
	if err := row.Scan(
		&project.ID, &project.WorkspaceID, &project.Name, &project.Description,
		&project.Status, &playbookID, &project.DefaultPlaybookName,
		&repositoryID, &project.DefaultRepositoryName,
		&project.IssueCounts.Active, &project.IssueCounts.Review, &project.IssueCounts.Done,
		&project.CreatedBy, &project.CreatedAt, &project.UpdatedAt, &project.ArchivedAt,
	); err != nil {
		return err
	}
	if playbookID != "" {
		project.DefaultPlaybookID = &playbookID
	}
	if repositoryID != "" {
		project.DefaultRepositoryID = &repositoryID
	}
	return nil
}

func (s *Store) CreateProject(
	ctx context.Context, db DB,
	workspaceID, name, description string,
	defaultPlaybookID *string,
	createdBy string,
) (domain.Project, error) {
	var projectID string
	err := db.QueryRow(ctx, `
		INSERT INTO projects (workspace_id, name, description, default_playbook_id, created_by)
		VALUES ($1::uuid, $2, $3, $4::uuid, $5::uuid)
		RETURNING id::text
	`, workspaceID, name, description, defaultPlaybookID, createdBy).Scan(&projectID)
	if err != nil {
		return domain.Project{}, err
	}
	return s.ProjectByID(ctx, db, workspaceID, projectID)
}

func (s *Store) ProjectByID(
	ctx context.Context, db DB, workspaceID, projectID string,
) (domain.Project, error) {
	var project domain.Project
	err := scanProject(db.QueryRow(ctx, `
		SELECT `+projectColumns+projectFrom+`
		WHERE p.id = $1::uuid AND p.workspace_id = $2::uuid
	`, projectID, workspaceID), &project)
	return project, err
}

type ProjectCursor struct {
	CreatedAt time.Time
	ID        string
}

func (s *Store) ListProjects(
	ctx context.Context, db DB, workspaceID, status string,
	limit int, before *ProjectCursor,
) ([]domain.Project, error) {
	query := `SELECT ` + projectColumns + projectFrom + `
		WHERE p.workspace_id = $1::uuid`
	args := []any{workspaceID}
	if status != "" {
		query += ` AND p.status = $2`
		args = append(args, status)
	}
	next := len(args) + 1
	if before != nil {
		query += ` AND (p.created_at, p.id) < ($` + strconv.Itoa(next) +
			`::timestamptz, $` + strconv.Itoa(next+1) + `::uuid)`
		args = append(args, before.CreatedAt, before.ID)
		next += 2
	}
	query += ` ORDER BY p.created_at DESC, p.id DESC LIMIT $` + strconv.Itoa(next)
	args = append(args, limit)

	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	projects := []domain.Project{}
	for rows.Next() {
		var project domain.Project
		if err := scanProject(rows, &project); err != nil {
			return nil, err
		}
		projects = append(projects, project)
	}
	return projects, rows.Err()
}

func (s *Store) UpdateProject(
	ctx context.Context, db DB,
	workspaceID, projectID, name, description string,
	defaultPlaybookID *string,
) (domain.Project, error) {
	tag, err := db.Exec(ctx, `
		UPDATE projects
		SET name = $3, description = $4, default_playbook_id = $5::uuid, updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND status = 'active'
	`, projectID, workspaceID, name, description, defaultPlaybookID)
	if err != nil {
		return domain.Project{}, err
	}
	if tag.RowsAffected() == 0 {
		return domain.Project{}, pgx.ErrNoRows
	}
	return s.ProjectByID(ctx, db, workspaceID, projectID)
}

func (s *Store) ArchiveProject(
	ctx context.Context, db DB, workspaceID, projectID string,
) (domain.Project, error) {
	var archivedID string
	err := db.QueryRow(ctx, `
		UPDATE projects
		SET status = 'archived', archived_at = now(), updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND status = 'active'
		RETURNING id::text
	`, projectID, workspaceID).Scan(&archivedID)
	if err != nil {
		return domain.Project{}, err
	}
	return s.ProjectByID(ctx, db, workspaceID, archivedID)
}

func (s *Store) RestoreProject(
	ctx context.Context, db DB, workspaceID, projectID string,
) (domain.Project, error) {
	var restoredID string
	err := db.QueryRow(ctx, `
		UPDATE projects
		SET status = 'active', archived_at = NULL, updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND status = 'archived'
		RETURNING id::text
	`, projectID, workspaceID).Scan(&restoredID)
	if err != nil {
		return domain.Project{}, err
	}
	return s.ProjectByID(ctx, db, workspaceID, restoredID)
}

func (s *Store) ProjectRepositories(
	ctx context.Context, db DB, projectID string,
) ([]domain.ProjectRepository, error) {
	rows, err := db.Query(ctx, `
		SELECT pr.project_id::text, pr.repository_id::text, r.name,
		       r.execution_mode, pr.is_default
		FROM project_repositories pr
		JOIN repositories r ON r.id = pr.repository_id
		WHERE pr.project_id = $1::uuid
		ORDER BY pr.is_default DESC, r.name ASC
	`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []domain.ProjectRepository{}
	for rows.Next() {
		var item domain.ProjectRepository
		if err := rows.Scan(
			&item.ProjectID, &item.RepositoryID, &item.Name, &item.Mode, &item.IsDefault,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) ReplaceProjectRepositories(
	ctx context.Context, db DB, projectID string,
	repositoryIDs []string, defaultRepositoryID string,
) error {
	if _, err := db.Exec(ctx, `DELETE FROM project_repositories WHERE project_id = $1::uuid`, projectID); err != nil {
		return err
	}
	for _, repositoryID := range repositoryIDs {
		if _, err := db.Exec(ctx, `
			INSERT INTO project_repositories (project_id, repository_id, is_default)
			VALUES ($1::uuid, $2::uuid, $3)
		`, projectID, repositoryID, repositoryID == defaultRepositoryID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ProjectDefaultRepository(
	ctx context.Context, db DB, projectID string,
) (*string, error) {
	var repositoryID string
	err := db.QueryRow(ctx, `
		SELECT repository_id::text FROM project_repositories
		WHERE project_id = $1::uuid AND is_default
		LIMIT 1
	`, projectID).Scan(&repositoryID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &repositoryID, nil
}
