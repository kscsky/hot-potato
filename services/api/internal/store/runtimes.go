package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"hotpotato/api/internal/domain"
)

const runtimeColumns = `
	r.id::text, r.workspace_id::text, r.name, r.token_hash, r.token_prefix, r.status, r.version,
	r.last_seen_at, r.last_rotated_at, COALESCE(r.created_by::text, ''), r.revoked_at,
	r.created_at, r.updated_at, r.capabilities, r.adapters, r.adapter_versions,
	r.disabled_adapters, r.sandbox_kind, r.sandbox_ref
`

const runtimeReturningColumns = `
	id::text, workspace_id::text, name, token_hash, token_prefix, status, version,
	last_seen_at, last_rotated_at, COALESCE(created_by::text, ''), revoked_at,
	created_at, updated_at, capabilities, adapters, adapter_versions,
	disabled_adapters, sandbox_kind, sandbox_ref
`

func scanRuntime(row interface {
	Scan(dest ...any) error
}, runtime *domain.Runtime) error {
	var capabilities []byte
	var adapterVersions []byte
	err := row.Scan(
		&runtime.ID, &runtime.WorkspaceID, &runtime.Name, &runtime.TokenHash,
		&runtime.TokenPrefix, &runtime.Status, &runtime.Version, &runtime.LastSeenAt,
		&runtime.LastRotatedAt, &runtime.CreatedBy, &runtime.RevokedAt, &runtime.CreatedAt,
		&runtime.UpdatedAt, &capabilities, &runtime.Adapters, &adapterVersions,
		&runtime.DisabledAdapters, &runtime.SandboxKind, &runtime.SandboxRef,
	)
	if err != nil {
		return err
	}
	runtime.Capabilities = map[string]bool{}
	_ = json.Unmarshal(capabilities, &runtime.Capabilities)
	runtime.AdapterVersions = map[string]string{}
	_ = json.Unmarshal(adapterVersions, &runtime.AdapterVersions)
	return nil
}

func (s *Store) CreateRuntime(
	ctx context.Context,
	db DB,
	workspaceID, name, tokenHash, tokenPrefix, createdBy string,
) (domain.Runtime, error) {
	var runtime domain.Runtime
	err := scanRuntime(db.QueryRow(ctx, `
		INSERT INTO runtimes (workspace_id, name, token_hash, token_prefix, created_by)
		VALUES ($1::uuid, $2, $3, $4, $5::uuid)
		RETURNING `+runtimeReturningColumns,
		workspaceID, name, tokenHash, tokenPrefix, createdBy,
	), &runtime)
	return runtime, err
}

func (s *Store) RotateRuntimeToken(
	ctx context.Context,
	db DB,
	workspaceID, runtimeID, tokenHash, tokenPrefix string,
) (domain.Runtime, error) {
	var runtime domain.Runtime
	err := scanRuntime(db.QueryRow(ctx, `
		UPDATE runtimes
		SET token_hash = $3, token_prefix = $4, last_rotated_at = now(),
		    status = 'offline', version = '', updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND revoked_at IS NULL
		RETURNING `+runtimeReturningColumns,
		runtimeID, workspaceID, tokenHash, tokenPrefix,
	), &runtime)
	return runtime, err
}

func (s *Store) ListRuntimes(ctx context.Context, db DB, workspaceID string) ([]domain.Runtime, error) {
	defaultID, err := s.WorkspaceDefaultRuntimeID(ctx, db, workspaceID)
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(ctx, `
		SELECT `+runtimeColumns+`,
		       (SELECT count(*) FROM agents a
		        WHERE a.runtime_id = r.id AND a.deleted_at IS NULL)::int AS agent_count
		FROM runtimes r
		WHERE r.workspace_id = $1::uuid AND r.revoked_at IS NULL
		ORDER BY r.created_at ASC, r.id ASC
	`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	runtimes := []domain.Runtime{}
	for rows.Next() {
		var runtime domain.Runtime
		var capabilities []byte
		var adapterVersions []byte
		if err := rows.Scan(
			&runtime.ID, &runtime.WorkspaceID, &runtime.Name, &runtime.TokenHash,
			&runtime.TokenPrefix, &runtime.Status, &runtime.Version, &runtime.LastSeenAt,
			&runtime.LastRotatedAt, &runtime.CreatedBy, &runtime.RevokedAt, &runtime.CreatedAt,
			&runtime.UpdatedAt, &capabilities, &runtime.Adapters, &adapterVersions,
			&runtime.DisabledAdapters, &runtime.SandboxKind, &runtime.SandboxRef,
			&runtime.AgentCount,
		); err != nil {
			return nil, err
		}
		runtime.Capabilities = map[string]bool{}
		_ = json.Unmarshal(capabilities, &runtime.Capabilities)
		runtime.AdapterVersions = map[string]string{}
		_ = json.Unmarshal(adapterVersions, &runtime.AdapterVersions)
		runtime.IsDefault = defaultID != nil && *defaultID == runtime.ID
		runtimes = append(runtimes, runtime)
	}
	return runtimes, rows.Err()
}

func (s *Store) RuntimeByID(ctx context.Context, db DB, workspaceID, runtimeID string) (domain.Runtime, error) {
	var runtime domain.Runtime
	err := scanRuntime(db.QueryRow(ctx, `
		SELECT `+runtimeColumns+`
		FROM runtimes r
		WHERE r.id = $1::uuid AND r.workspace_id = $2::uuid
	`, runtimeID, workspaceID), &runtime)
	if err != nil {
		return runtime, err
	}
	defaultID, err := s.WorkspaceDefaultRuntimeID(ctx, db, workspaceID)
	if err != nil {
		return domain.Runtime{}, err
	}
	runtime.IsDefault = defaultID != nil && *defaultID == runtime.ID
	return runtime, nil
}

func (s *Store) WorkspaceDefaultRuntimeID(ctx context.Context, db DB, workspaceID string) (*string, error) {
	var defaultID *string
	err := db.QueryRow(ctx, `
		SELECT default_runtime_id::text
		FROM workspaces
		WHERE id = $1::uuid
	`, workspaceID).Scan(&defaultID)
	return defaultID, err
}

func (s *Store) SetWorkspaceDefaultRuntime(ctx context.Context, db DB, workspaceID, runtimeID string) error {
	_, err := db.Exec(ctx, `
		UPDATE workspaces
		SET default_runtime_id = $2::uuid
		WHERE id = $1::uuid
		  AND EXISTS (
		    SELECT 1 FROM runtimes r
		    WHERE r.id = $2::uuid AND r.workspace_id = $1::uuid AND r.revoked_at IS NULL
		  )
	`, workspaceID, runtimeID)
	return err
}

func (s *Store) SetWorkspaceDefaultRuntimeIfEmpty(ctx context.Context, db DB, workspaceID, runtimeID string) (bool, error) {
	tag, err := db.Exec(ctx, `
		UPDATE workspaces
		SET default_runtime_id = $2::uuid
		WHERE id = $1::uuid
		  AND default_runtime_id IS NULL
		  AND EXISTS (
		    SELECT 1 FROM runtimes r
		    WHERE r.id = $2::uuid AND r.workspace_id = $1::uuid AND r.revoked_at IS NULL
		  )
	`, workspaceID, runtimeID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) ClearWorkspaceDefaultRuntime(ctx context.Context, db DB, workspaceID, runtimeID string) error {
	_, err := db.Exec(ctx, `
		UPDATE workspaces
		SET default_runtime_id = NULL
		WHERE id = $1::uuid AND default_runtime_id = $2::uuid
	`, workspaceID, runtimeID)
	return err
}

func (s *Store) RuntimeByTokenHash(ctx context.Context, db DB, tokenHash string) (domain.Runtime, error) {
	var runtime domain.Runtime
	err := scanRuntime(db.QueryRow(ctx, `
		SELECT `+runtimeColumns+`
		FROM runtimes r
		WHERE r.token_hash = $1 AND r.revoked_at IS NULL
	`, tokenHash), &runtime)
	return runtime, err
}

func (s *Store) SetRuntimeOnline(
	ctx context.Context, db DB, runtimeID, version string, seenAt time.Time,
	capabilities map[string]bool, adapters []string, adapterVersions map[string]string,
	sandboxKind, sandboxRef string,
) error {
	raw, err := json.Marshal(capabilities)
	if err != nil {
		return err
	}
	if adapterVersions == nil {
		adapterVersions = map[string]string{}
	}
	versions, err := json.Marshal(adapterVersions)
	if err != nil {
		return err
	}
	if adapters == nil {
		adapters = []string{}
	}
	_, err = db.Exec(ctx, `
		UPDATE runtimes
		SET status = 'online', version = $2, last_seen_at = $3,
		    capabilities = $4::jsonb, adapters = $5, adapter_versions = $6::jsonb,
		    sandbox_kind = $7, sandbox_ref = $8,
		    updated_at = now()
		WHERE id = $1::uuid AND revoked_at IS NULL
	`, runtimeID, version, seenAt, string(raw), adapters, string(versions), sandboxKind, sandboxRef)
	return err
}

func (s *Store) SetRuntimeDisabledAdapters(
	ctx context.Context, db DB, workspaceID, runtimeID string, disabled []string,
) error {
	if disabled == nil {
		disabled = []string{}
	}
	tag, err := db.Exec(ctx, `
		UPDATE runtimes
		SET disabled_adapters = $3, updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND revoked_at IS NULL
	`, runtimeID, workspaceID, disabled)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (s *Store) TouchRuntime(ctx context.Context, db DB, runtimeID string) error {
	_, err := db.Exec(ctx, `
		UPDATE runtimes
		SET status = 'online', last_seen_at = now(), updated_at = now()
		WHERE id = $1::uuid AND revoked_at IS NULL
	`, runtimeID)
	return err
}

func (s *Store) SetRuntimeOffline(ctx context.Context, db DB, runtimeID string) error {
	_, err := db.Exec(ctx, `
		UPDATE runtimes
		SET status = 'offline', updated_at = now()
		WHERE id = $1::uuid AND revoked_at IS NULL
	`, runtimeID)
	return err
}

func (s *Store) RevokeRuntime(ctx context.Context, db DB, workspaceID, runtimeID string) (domain.Runtime, error) {
	var runtime domain.Runtime
	err := scanRuntime(db.QueryRow(ctx, `
		UPDATE runtimes
		SET revoked_at = now(), status = 'offline', updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND revoked_at IS NULL
		RETURNING `+runtimeReturningColumns,
		runtimeID, workspaceID,
	), &runtime)
	return runtime, err
}

func (s *Store) StaleRuntimes(ctx context.Context) ([]domain.Runtime, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT `+runtimeColumns+`
		FROM runtimes r
		WHERE r.status = 'online'
		  AND r.revoked_at IS NULL
		  AND (r.last_seen_at IS NULL OR r.last_seen_at < now() - interval '30 seconds')
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	runtimes := []domain.Runtime{}
	for rows.Next() {
		var runtime domain.Runtime
		if err := scanRuntime(rows, &runtime); err != nil {
			return nil, err
		}
		runtimes = append(runtimes, runtime)
	}
	return runtimes, rows.Err()
}
