package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"hotpotato/api/internal/domain"
)

const vcsConnectionColumns = `
	c.id::text, c.workspace_id::text, c.provider, c.account_login,
	c.access_token, c.scopes, c.status, c.created_at, c.updated_at
`

func scanVCSConnection(row interface {
	Scan(dest ...any) error
}, connection *domain.VCSConnection) error {
	return row.Scan(
		&connection.ID, &connection.WorkspaceID, &connection.Provider,
		&connection.AccountLogin, &connection.AccessToken, &connection.Scopes,
		&connection.Status, &connection.CreatedAt, &connection.UpdatedAt,
	)
}

func (s *Store) UpsertVCSConnection(
	ctx context.Context, db DB,
	workspaceID, provider, login, encryptedToken string, scopes []string, createdBy string,
) (domain.VCSConnection, error) {
	var id string
	err := db.QueryRow(ctx, `
		INSERT INTO vcs_connections (
			workspace_id, provider, account_login, access_token, scopes, created_by
		)
		VALUES ($1::uuid, $2, $3, $4, $5, $6::uuid)
		ON CONFLICT (workspace_id, provider) DO UPDATE
		SET account_login = EXCLUDED.account_login,
		    access_token = EXCLUDED.access_token,
		    scopes = EXCLUDED.scopes,
		    status = 'connected',
		    updated_at = now()
		RETURNING id::text
	`, workspaceID, provider, login, encryptedToken, scopes, createdBy).Scan(&id)
	if err != nil {
		return domain.VCSConnection{}, err
	}
	return s.VCSConnectionByID(ctx, db, workspaceID, id)
}

func (s *Store) VCSConnectionByID(
	ctx context.Context, db DB, workspaceID, connectionID string,
) (domain.VCSConnection, error) {
	var connection domain.VCSConnection
	err := scanVCSConnection(db.QueryRow(ctx, `
		SELECT `+vcsConnectionColumns+`
		FROM vcs_connections c
		WHERE c.id = $1::uuid AND c.workspace_id = $2::uuid
	`, connectionID, workspaceID), &connection)
	return connection, err
}

func (s *Store) VCSConnectionForProvider(
	ctx context.Context, db DB, workspaceID, provider string,
) (domain.VCSConnection, error) {
	var connection domain.VCSConnection
	err := scanVCSConnection(db.QueryRow(ctx, `
		SELECT `+vcsConnectionColumns+`
		FROM vcs_connections c
		WHERE c.workspace_id = $1::uuid AND c.provider = $2
	`, workspaceID, provider), &connection)
	return connection, err
}

func (s *Store) SetVCSConnectionStatus(
	ctx context.Context, db DB, connectionID, status string,
) error {
	_, err := db.Exec(ctx, `
		UPDATE vcs_connections SET status = $2, updated_at = now() WHERE id = $1::uuid
	`, connectionID, status)
	return err
}

func (s *Store) DeleteVCSConnection(
	ctx context.Context, db DB, workspaceID, provider string,
) error {
	_, err := db.Exec(ctx, `
		DELETE FROM vcs_connections WHERE workspace_id = $1::uuid AND provider = $2
	`, workspaceID, provider)
	return err
}

func (s *Store) CreateVCSOAuthState(
	ctx context.Context, db DB,
	state, workspaceID, userID string, expiresAt time.Time,
) error {
	_, err := db.Exec(ctx, `
		INSERT INTO vcs_oauth_states (state, workspace_id, user_id, expires_at)
		VALUES ($1, $2::uuid, $3::uuid, $4)
	`, state, workspaceID, userID, expiresAt)
	return err
}

func (s *Store) ConsumeVCSOAuthState(
	ctx context.Context, db DB, state string,
) (workspaceID, userID string, err error) {
	err = db.QueryRow(ctx, `
		DELETE FROM vcs_oauth_states
		WHERE state = $1 AND expires_at > now()
		RETURNING workspace_id::text, user_id::text
	`, state).Scan(&workspaceID, &userID)
	return workspaceID, userID, err
}

func (s *Store) CreateRepositoryVCS(
	ctx context.Context, db DB,
	repositoryID, connectionID, externalID, owner, name, cloneURL string,
) (domain.RepositoryVCS, error) {
	_, err := db.Exec(ctx, `
		INSERT INTO repository_vcs (
			repository_id, connection_id, external_id, owner, name, clone_url
		)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6)
		ON CONFLICT (repository_id) DO UPDATE
		SET connection_id = EXCLUDED.connection_id, external_id = EXCLUDED.external_id,
		    owner = EXCLUDED.owner, name = EXCLUDED.name, clone_url = EXCLUDED.clone_url
	`, repositoryID, connectionID, externalID, owner, name, cloneURL)
	if err != nil {
		return domain.RepositoryVCS{}, err
	}
	return s.RepositoryVCSByRepository(ctx, db, repositoryID)
}

func (s *Store) RepositoryVCSByRepository(
	ctx context.Context, db DB, repositoryID string,
) (domain.RepositoryVCS, error) {
	var item domain.RepositoryVCS
	err := db.QueryRow(ctx, `
		SELECT repository_id::text, connection_id::text, external_id, owner, name, clone_url
		FROM repository_vcs WHERE repository_id = $1::uuid
	`, repositoryID).Scan(
		&item.RepositoryID, &item.ConnectionID, &item.ExternalID,
		&item.Owner, &item.Name, &item.CloneURL,
	)
	return item, err
}

func (s *Store) RepositoryVCSByExternal(
	ctx context.Context, db DB, connectionID, externalID string,
) (domain.RepositoryVCS, error) {
	var item domain.RepositoryVCS
	err := db.QueryRow(ctx, `
		SELECT repository_id::text, connection_id::text, external_id, owner, name, clone_url
		FROM repository_vcs WHERE connection_id = $1::uuid AND external_id = $2
	`, connectionID, externalID).Scan(
		&item.RepositoryID, &item.ConnectionID, &item.ExternalID,
		&item.Owner, &item.Name, &item.CloneURL,
	)
	return item, err
}

func (s *Store) RepositoryVCSByExternalAny(
	ctx context.Context, db DB, externalID string,
) (domain.RepositoryVCS, error) {
	var item domain.RepositoryVCS
	err := db.QueryRow(ctx, `
		SELECT repository_id::text, connection_id::text, external_id, owner, name, clone_url
		FROM repository_vcs WHERE external_id = $1 LIMIT 1
	`, externalID).Scan(
		&item.RepositoryID, &item.ConnectionID, &item.ExternalID,
		&item.Owner, &item.Name, &item.CloneURL,
	)
	return item, err
}

func (s *Store) UpsertPullRequest(
	ctx context.Context, db DB,
	workspaceID, issueID, repositoryID string,
	number int, externalID, url, title, state, head, base, checks string,
	mergedAt *time.Time,
) (domain.PullRequest, error) {
	var id string
	err := db.QueryRow(ctx, `
		INSERT INTO pull_requests (
			workspace_id, issue_id, repository_id, external_id, number, url,
			title, state, head_branch, base_branch, checks_state, merged_at
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		ON CONFLICT (repository_id, number) DO UPDATE
		SET title = EXCLUDED.title, state = EXCLUDED.state, url = EXCLUDED.url,
		    head_branch = EXCLUDED.head_branch, base_branch = EXCLUDED.base_branch,
		    checks_state = EXCLUDED.checks_state, merged_at = EXCLUDED.merged_at,
		    updated_at = now()
		RETURNING id::text
	`, workspaceID, issueID, repositoryID, externalID, number, url, title,
		state, head, base, checks, mergedAt).Scan(&id)
	if err != nil {
		return domain.PullRequest{}, err
	}
	return s.PullRequestByID(ctx, db, workspaceID, id)
}

const pullRequestColumns = `
	pr.id::text, pr.workspace_id::text, pr.issue_id::text, pr.repository_id::text,
	pr.external_id, pr.number, pr.url, pr.title, pr.state, pr.head_branch,
	pr.base_branch, pr.checks_state, pr.merged_at, pr.created_at, pr.updated_at
`

func scanPullRequest(row interface {
	Scan(dest ...any) error
}, pr *domain.PullRequest) error {
	return row.Scan(
		&pr.ID, &pr.WorkspaceID, &pr.IssueID, &pr.RepositoryID,
		&pr.ExternalID, &pr.Number, &pr.URL, &pr.Title, &pr.State,
		&pr.HeadBranch, &pr.BaseBranch, &pr.ChecksState, &pr.MergedAt,
		&pr.CreatedAt, &pr.UpdatedAt,
	)
}

func (s *Store) PullRequestByID(
	ctx context.Context, db DB, workspaceID, pullRequestID string,
) (domain.PullRequest, error) {
	var pr domain.PullRequest
	err := scanPullRequest(db.QueryRow(ctx, `
		SELECT `+pullRequestColumns+`
		FROM pull_requests pr
		WHERE pr.id = $1::uuid AND pr.workspace_id = $2::uuid
	`, pullRequestID, workspaceID), &pr)
	return pr, err
}

func (s *Store) PullRequestsForIssue(
	ctx context.Context, db DB, issueID string,
) ([]domain.PullRequest, error) {
	rows, err := db.Query(ctx, `
		SELECT `+pullRequestColumns+`
		FROM pull_requests pr
		WHERE pr.issue_id = $1::uuid
		ORDER BY pr.created_at DESC
	`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.PullRequest{}
	for rows.Next() {
		var pr domain.PullRequest
		if err := scanPullRequest(rows, &pr); err != nil {
			return nil, err
		}
		items = append(items, pr)
	}
	return items, rows.Err()
}

func (s *Store) PullRequestByRepoNumber(
	ctx context.Context, db DB, repositoryID string, number int,
) (domain.PullRequest, error) {
	var pr domain.PullRequest
	err := scanPullRequest(db.QueryRow(ctx, `
		SELECT `+pullRequestColumns+`
		FROM pull_requests pr
		WHERE pr.repository_id = $1::uuid AND pr.number = $2
	`, repositoryID, number), &pr)
	if err == pgx.ErrNoRows {
		return domain.PullRequest{}, pgx.ErrNoRows
	}
	return pr, err
}
