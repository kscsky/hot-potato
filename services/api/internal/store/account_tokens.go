package store

import (
	"context"
	"time"
)

func (s *Store) CreateEmailVerificationToken(
	ctx context.Context, db DB, userID, tokenHash string, expiresAt time.Time,
) error {
	if _, err := db.Exec(ctx, `
		UPDATE email_verification_tokens
		SET used_at = now()
		WHERE user_id = $1::uuid AND used_at IS NULL
	`, userID); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `
		INSERT INTO email_verification_tokens (user_id, token_hash, expires_at)
		VALUES ($1::uuid, $2, $3)
	`, userID, tokenHash, expiresAt)
	return err
}

func (s *Store) UseEmailVerificationToken(ctx context.Context, db DB, tokenHash string) (string, error) {
	var userID string
	err := db.QueryRow(ctx, `
		UPDATE email_verification_tokens
		SET used_at = now()
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
		RETURNING user_id::text
	`, tokenHash).Scan(&userID)
	return userID, err
}

func (s *Store) CreatePasswordResetToken(
	ctx context.Context, db DB, userID, tokenHash string, expiresAt time.Time,
) error {
	if _, err := db.Exec(ctx, `
		UPDATE password_reset_tokens
		SET used_at = now()
		WHERE user_id = $1::uuid AND used_at IS NULL
	`, userID); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `
		INSERT INTO password_reset_tokens (user_id, token_hash, expires_at)
		VALUES ($1::uuid, $2, $3)
	`, userID, tokenHash, expiresAt)
	return err
}

func (s *Store) UsePasswordResetToken(ctx context.Context, db DB, tokenHash string) (string, error) {
	var userID string
	err := db.QueryRow(ctx, `
		UPDATE password_reset_tokens
		SET used_at = now()
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
		RETURNING user_id::text
	`, tokenHash).Scan(&userID)
	return userID, err
}
