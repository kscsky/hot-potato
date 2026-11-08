package store

import (
	"context"
	"time"

	"hotpotato/api/internal/domain"
)

const tokenColumns = `
	t.id::text, t.user_id::text, t.name, t.token_hash, t.token_prefix,
	t.scopes, t.expires_at, t.last_used_at, t.revoked_at, t.created_at
`

func scanToken(row interface {
	Scan(dest ...any) error
}, token *domain.PersonalAccessToken) error {
	return row.Scan(
		&token.ID, &token.UserID, &token.Name, &token.TokenHash,
		&token.TokenPrefix, &token.Scopes, &token.ExpiresAt,
		&token.LastUsedAt, &token.RevokedAt, &token.CreatedAt,
	)
}

func (s *Store) CreatePersonalAccessToken(
	ctx context.Context, db DB,
	userID, name, tokenHash, prefix string, scopes []string, expiresAt *time.Time,
) (domain.PersonalAccessToken, error) {
	var id string
	err := db.QueryRow(ctx, `
		INSERT INTO personal_access_tokens (user_id, name, token_hash, token_prefix, scopes, expires_at)
		VALUES ($1::uuid, $2, $3, $4, $5, $6)
		RETURNING id::text
	`, userID, name, tokenHash, prefix, scopes, expiresAt).Scan(&id)
	if err != nil {
		return domain.PersonalAccessToken{}, err
	}
	return s.PersonalAccessTokenByID(ctx, db, userID, id)
}

func (s *Store) PersonalAccessTokenByID(
	ctx context.Context, db DB, userID, tokenID string,
) (domain.PersonalAccessToken, error) {
	var token domain.PersonalAccessToken
	err := scanToken(db.QueryRow(ctx, `
		SELECT `+tokenColumns+`
		FROM personal_access_tokens t
		WHERE t.id = $1::uuid AND t.user_id = $2::uuid
	`, tokenID, userID), &token)
	return token, err
}

func (s *Store) PersonalAccessTokenByHash(
	ctx context.Context, db DB, tokenHash string,
) (domain.PersonalAccessToken, error) {
	var token domain.PersonalAccessToken
	err := scanToken(db.QueryRow(ctx, `
		SELECT `+tokenColumns+`
		FROM personal_access_tokens t
		WHERE t.token_hash = $1 AND t.revoked_at IS NULL
	`, tokenHash), &token)
	return token, err
}

func (s *Store) ListPersonalAccessTokens(
	ctx context.Context, db DB, userID string,
) ([]domain.PersonalAccessToken, error) {
	rows, err := db.Query(ctx, `
		SELECT `+tokenColumns+`
		FROM personal_access_tokens t
		WHERE t.user_id = $1::uuid AND t.revoked_at IS NULL
		ORDER BY t.created_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.PersonalAccessToken{}
	for rows.Next() {
		var token domain.PersonalAccessToken
		if err := scanToken(rows, &token); err != nil {
			return nil, err
		}
		items = append(items, token)
	}
	return items, rows.Err()
}

func (s *Store) RevokePersonalAccessToken(
	ctx context.Context, db DB, userID, tokenID string,
) error {
	_, err := db.Exec(ctx, `
		UPDATE personal_access_tokens SET revoked_at = now()
		WHERE id = $1::uuid AND user_id = $2::uuid AND revoked_at IS NULL
	`, tokenID, userID)
	return err
}

func (s *Store) TouchPersonalAccessToken(ctx context.Context, db DB, tokenID string) error {
	_, err := db.Exec(ctx, `
		UPDATE personal_access_tokens SET last_used_at = now() WHERE id = $1::uuid
	`, tokenID)
	return err
}
