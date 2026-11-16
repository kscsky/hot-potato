package store

import (
	"context"
	"time"

	"hotpotato/api/internal/domain"
)

const repositoryColumns = `
	r.id::text, r.workspace_id::text, r.name, r.kind, r.provider, r.remote_url,
	r.default_branch, r.execution_mode, COALESCE(r.created_by::text, ''),
	r.created_at, r.archived_at
`

func scanRepository(row interface{ Scan(...any) error }) (domain.Repository, error) {
	var repository domain.Repository
	var createdBy string
	err := row.Scan(
		&repository.ID, &repository.WorkspaceID, &repository.Name, &repository.Kind, &repository.Provider,
		&repository.RemoteURL, &repository.DefaultBranch, &repository.ExecutionMode,
		&createdBy, &repository.CreatedAt, &repository.ArchivedAt,
	)
	if err != nil {
		return domain.Repository{}, err
	}
	if createdBy != "" {
		repository.CreatedBy = &createdBy
	}
	return repository, nil
}

func (s *Store) CreateRepository(
	ctx context.Context, db DB,
	workspaceID, name, kind, provider, remoteURL, defaultBranch, executionMode string,
	createdBy string,
) (domain.Repository, error) {
	var id string
	err := db.QueryRow(ctx, `
		INSERT INTO repositories (
			workspace_id, name, kind, provider, remote_url, default_branch, execution_mode, created_by
		)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8::uuid)
		RETURNING id::text
	`, workspaceID, name, kind, provider, remoteURL, defaultBranch, executionMode, createdBy).Scan(&id)
	if err != nil {
		return domain.Repository{}, err
	}
	return s.RepositoryByID(ctx, db, workspaceID, id)
}

func (s *Store) ListRepositories(ctx context.Context, db DB, workspaceID string) ([]domain.Repository, error) {
	rows, err := db.Query(ctx, `
		SELECT `+repositoryColumns+`
		FROM repositories r
		WHERE r.workspace_id = $1::uuid AND r.archived_at IS NULL
		ORDER BY r.name ASC
	`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	repositories := []domain.Repository{}
	for rows.Next() {
		repository, err := scanRepository(rows)
		if err != nil {
			return nil, err
		}
		repositories = append(repositories, repository)
	}
	return repositories, rows.Err()
}

func (s *Store) RepositoryByID(ctx context.Context, db DB, workspaceID, repositoryID string) (domain.Repository, error) {
	return scanRepository(db.QueryRow(ctx, `
		SELECT `+repositoryColumns+`
		FROM repositories r
		WHERE r.id = $1::uuid AND r.workspace_id = $2::uuid AND r.archived_at IS NULL
	`, repositoryID, workspaceID))
}

func (s *Store) UpdateRepository(
	ctx context.Context, db DB,
	workspaceID, repositoryID, name, kind, provider, remoteURL, defaultBranch, executionMode string,
) (domain.Repository, error) {
	var id string
	err := db.QueryRow(ctx, `
		UPDATE repositories
		SET name = $3, kind = $4, provider = $5, remote_url = $6, default_branch = $7,
		    execution_mode = $8
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND archived_at IS NULL
		RETURNING id::text
	`, repositoryID, workspaceID, name, kind, provider, remoteURL, defaultBranch, executionMode).Scan(&id)
	if err != nil {
		return domain.Repository{}, err
	}
	return s.RepositoryByID(ctx, db, workspaceID, id)
}

func (s *Store) ArchiveRepository(ctx context.Context, db DB, workspaceID, repositoryID string) (bool, error) {
	tag, err := db.Exec(ctx, `
		UPDATE repositories SET archived_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND archived_at IS NULL
	`, repositoryID, workspaceID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// SetRepositoryKind 由 daemon 在绑定流程里显式变更位置类型
// （例如选了普通目录后从 git 降级为 workdir）。
func (s *Store) SetRepositoryKind(
	ctx context.Context, db DB,
	workspaceID, repositoryID, kind string,
) (bool, error) {
	tag, err := db.Exec(ctx, `
		UPDATE repositories SET kind = $3
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND archived_at IS NULL
	`, repositoryID, workspaceID, kind)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

type RuntimeRepositoryMapping struct {
	RuntimeID  string
	Path       string
	ReportedAt time.Time
}

// ReplaceRuntimeRepositories swaps the runtime's reported repo mappings in one
// transaction. Paths come from the daemon's explicit local bindings; mappings
// for repositories outside the runtime's workspace are ignored.
func (s *Store) ReplaceRuntimeRepositories(
	ctx context.Context, db DB,
	runtimeID, workspaceID string, mappings map[string]string,
) error {
	if _, err := db.Exec(ctx, `
		DELETE FROM runtime_repositories WHERE runtime_id = $1::uuid
	`, runtimeID); err != nil {
		return err
	}
	for repositoryID, path := range mappings {
		if _, err := db.Exec(ctx, `
			INSERT INTO runtime_repositories (runtime_id, repository_id, path, reported_at)
			SELECT $1::uuid, r.id, $3, now()
			FROM repositories r
			WHERE r.id = $2::uuid AND r.workspace_id = $4::uuid AND r.archived_at IS NULL
		`, runtimeID, repositoryID, path, workspaceID); err != nil {
			return err
		}
	}
	return nil
}

// RuntimeRepositoryMappings lists, per runtime, the local path reported for
// one repository. Runtimes that never mapped this repository do not appear.
func (s *Store) RuntimeRepositoryMappings(
	ctx context.Context, db DB, repositoryID string,
) ([]RuntimeRepositoryMapping, error) {
	rows, err := db.Query(ctx, `
		SELECT runtime_id::text, path, reported_at
		FROM runtime_repositories
		WHERE repository_id = $1::uuid
	`, repositoryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	mappings := []RuntimeRepositoryMapping{}
	for rows.Next() {
		var mapping RuntimeRepositoryMapping
		if err := rows.Scan(&mapping.RuntimeID, &mapping.Path, &mapping.ReportedAt); err != nil {
			return nil, err
		}
		mappings = append(mappings, mapping)
	}
	return mappings, rows.Err()
}

type RepositoryOccupation struct {
	IssueID    string
	IssueTitle string
	Since      *time.Time
	Queued     int
}

func (s *Store) RepositoryOccupation(
	ctx context.Context, db DB, repositoryID string,
) (RepositoryOccupation, error) {
	var occupation RepositoryOccupation
	err := db.QueryRow(ctx, `
		SELECT COALESCE((
		            SELECT i.id::text
		            FROM runs r JOIN issues i ON i.id = r.issue_id
		            WHERE i.repository_id = $1::uuid AND r.status = 'running'
		            ORDER BY r.started_at ASC NULLS LAST
		            LIMIT 1
		        ), ''),
		       COALESCE((
		            SELECT i.title
		            FROM runs r JOIN issues i ON i.id = r.issue_id
		            WHERE i.repository_id = $1::uuid AND r.status = 'running'
		            ORDER BY r.started_at ASC NULLS LAST
		            LIMIT 1
		        ), ''),
		       (
		            SELECT r.started_at
		            FROM runs r JOIN issues i ON i.id = r.issue_id
		            WHERE i.repository_id = $1::uuid AND r.status = 'running'
		            ORDER BY r.started_at ASC NULLS LAST
		            LIMIT 1
		       ),
		       (
		            SELECT count(*)::int
		            FROM runs r JOIN issues i ON i.id = r.issue_id
		            WHERE i.repository_id = $1::uuid AND r.status = 'queued'
		       )
	`, repositoryID).Scan(
		&occupation.IssueID, &occupation.IssueTitle,
		&occupation.Since, &occupation.Queued,
	)
	return occupation, err
}

func (s *Store) SetIssueRepository(
	ctx context.Context, db DB,
	workspaceID, issueID string, repositoryID *string, branch, baseline string,
) error {
	_, err := db.Exec(ctx, `
		UPDATE issues
		SET repository_id = $3::uuid, repository_branch = $4, repository_baseline = $5,
		    updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid
	`, issueID, workspaceID, repositoryID, nullString(branch), nullString(baseline))
	return err
}

func nullString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func (s *Store) RepositoryIDForIssue(
	ctx context.Context, db DB, issueID string,
) (string, error) {
	var repositoryID string
	err := db.QueryRow(ctx, `
		SELECT COALESCE(repository_id::text, '') FROM issues WHERE id = $1::uuid
	`, issueID).Scan(&repositoryID)
	return repositoryID, err
}

type BusyTurn struct {
	TurnID      string
	IssueID     string
	WorkspaceID string
	IssueTitle  string
	AgentID     string
	Position    int
}

func (s *Store) NextRepositoryBusyTurn(
	ctx context.Context, db DB, repositoryID string,
) (*BusyTurn, error) {
	var turn BusyTurn
	err := db.QueryRow(ctx, `
		SELECT t.id::text, t.issue_id::text, i.workspace_id::text, i.title,
		       t.holder_id::text, t.position
		FROM turns t
		JOIN issues i ON i.id = t.issue_id
		WHERE i.repository_id = $1::uuid
		  AND t.state = 'waiting' AND t.waiting_reason = 'repository_busy'
		  AND NOT EXISTS (
		      SELECT 1 FROM runs r
		      JOIN issues busy_issue ON busy_issue.id = r.issue_id
		      WHERE busy_issue.repository_id = $1::uuid
		        AND r.status IN ('queued', 'running')
		  )
		ORDER BY t.created_at ASC
		LIMIT 1
		FOR UPDATE OF t
	`, repositoryID).Scan(
		&turn.TurnID, &turn.IssueID, &turn.WorkspaceID, &turn.IssueTitle,
		&turn.AgentID, &turn.Position,
	)
	if err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return &turn, nil
}
