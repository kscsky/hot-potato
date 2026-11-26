package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"hotpotato/api/internal/domain"
)

const knowledgeModelColumns = `
	id::text, workspace_id::text, provider, base_url, model, dims,
	api_key_ciphertext, api_key_hint, active, last_tested_at,
	COALESCE(last_test_error, ''), COALESCE(created_by::text, ''), created_at, updated_at
`

func scanKnowledgeModelProfile(row interface{ Scan(...any) error }) (domain.KnowledgeModelProfile, error) {
	var profile domain.KnowledgeModelProfile
	var createdBy string
	if err := row.Scan(
		&profile.ID, &profile.WorkspaceID, &profile.Provider, &profile.BaseURL,
		&profile.Model, &profile.Dims, &profile.APIKeyCipher, &profile.APIKeyHint,
		&profile.Active, &profile.LastTestedAt, &profile.LastTestError, &createdBy,
		&profile.CreatedAt, &profile.UpdatedAt,
	); err != nil {
		return domain.KnowledgeModelProfile{}, err
	}
	if createdBy != "" {
		profile.CreatedBy = &createdBy
	}
	return profile, nil
}

func (s *Store) ListKnowledgeModelProfiles(
	ctx context.Context, db DB, workspaceID string,
) ([]domain.KnowledgeModelProfile, error) {
	rows, err := db.Query(ctx, `
		SELECT `+knowledgeModelColumns+`
		FROM knowledge_model_profiles
		WHERE workspace_id = $1::uuid
		ORDER BY active DESC, created_at ASC
	`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.KnowledgeModelProfile{}
	for rows.Next() {
		profile, err := scanKnowledgeModelProfile(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, profile)
	}
	return items, rows.Err()
}

func (s *Store) KnowledgeModelProfileByID(
	ctx context.Context, db DB, workspaceID, profileID string,
) (domain.KnowledgeModelProfile, error) {
	return scanKnowledgeModelProfile(db.QueryRow(ctx, `
		SELECT `+knowledgeModelColumns+`
		FROM knowledge_model_profiles
		WHERE id = $1::uuid AND workspace_id = $2::uuid
	`, profileID, workspaceID))
}

func (s *Store) ActiveKnowledgeModelProfile(
	ctx context.Context, db DB, workspaceID string,
) (domain.KnowledgeModelProfile, error) {
	return scanKnowledgeModelProfile(db.QueryRow(ctx, `
		SELECT `+knowledgeModelColumns+`
		FROM knowledge_model_profiles
		WHERE workspace_id = $1::uuid AND active
	`, workspaceID))
}

func (s *Store) CreateKnowledgeModelProfile(
	ctx context.Context, db DB, profile domain.KnowledgeModelProfile, actorID string,
) (domain.KnowledgeModelProfile, error) {
	var id string
	err := db.QueryRow(ctx, `
		INSERT INTO knowledge_model_profiles (
			workspace_id, provider, base_url, model, dims, api_key_ciphertext,
			api_key_hint, last_tested_at, created_by
		)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, '')::uuid)
		RETURNING id::text
	`, profile.WorkspaceID, profile.Provider, profile.BaseURL, profile.Model,
		profile.Dims, profile.APIKeyCipher, profile.APIKeyHint,
		profile.LastTestedAt, actorID).Scan(&id)
	if err != nil {
		return domain.KnowledgeModelProfile{}, err
	}
	return s.KnowledgeModelProfileByID(ctx, db, profile.WorkspaceID, id)
}

func (s *Store) SetKnowledgeModelTestResult(
	ctx context.Context, db DB, workspaceID, profileID, testErr string, testedAt time.Time,
) error {
	_, err := db.Exec(ctx, `
		UPDATE knowledge_model_profiles
		SET last_tested_at = $3, last_test_error = NULLIF($4, ''), updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid
	`, profileID, workspaceID, testedAt, testErr)
	return err
}

func (s *Store) ActivateKnowledgeModelProfile(
	ctx context.Context, workspaceID, profileID string,
) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `
		UPDATE knowledge_model_profiles SET active = false, updated_at = now()
		WHERE workspace_id = $1::uuid AND active
	`, workspaceID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE knowledge_model_profiles SET active = true, updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid
	`, profileID, workspaceID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return pgx.ErrNoRows
	}
	return tx.Commit(ctx)
}

func (s *Store) DeleteKnowledgeModelProfile(
	ctx context.Context, db DB, workspaceID, profileID string,
) (bool, error) {
	tag, err := db.Exec(ctx, `
		DELETE FROM knowledge_model_profiles
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND NOT active
	`, profileID, workspaceID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}
