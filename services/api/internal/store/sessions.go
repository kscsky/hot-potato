package store

import (
	"context"
	"time"

	"hotpotato/api/internal/domain"
)

func (s *Store) CreateSession(ctx context.Context, db DB, userID, tokenHash string, expiresAt time.Time) (domain.Session, error) {
	var session domain.Session
	err := db.QueryRow(ctx, `
		INSERT INTO sessions (user_id, token_hash, expires_at)
		VALUES ($1::uuid, $2, $3)
		RETURNING id::text, user_id::text, token_hash, expires_at, created_at, last_seen_at
	`, userID, tokenHash, expiresAt).Scan(
		&session.ID, &session.UserID, &session.TokenHash,
		&session.ExpiresAt, &session.CreatedAt, &session.LastSeenAt,
	)
	return session, err
}

func (s *Store) SessionWithUser(ctx context.Context, db DB, tokenHash string) (domain.Session, domain.User, error) {
	var session domain.Session
	var user domain.User
	err := db.QueryRow(ctx, `
		SELECT s.id::text, s.user_id::text, s.token_hash, s.expires_at, s.created_at, s.last_seen_at,
		       u.id::text, u.email, u.password_hash, u.display_name, u.email_verified_at, u.created_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > now()
	`, tokenHash).Scan(
		&session.ID, &session.UserID, &session.TokenHash,
		&session.ExpiresAt, &session.CreatedAt, &session.LastSeenAt,
		&user.ID, &user.Email, &user.PasswordHash, &user.DisplayName, &user.EmailVerifiedAt, &user.CreatedAt,
	)
	return session, user, err
}

func (s *Store) TouchSession(ctx context.Context, db DB, sessionID string, expiresAt time.Time) error {
	_, err := db.Exec(ctx, `
		UPDATE sessions
		SET last_seen_at = now(), expires_at = $2
		WHERE id = $1::uuid
	`, sessionID, expiresAt)
	return err
}

func (s *Store) DeleteSessionByHash(ctx context.Context, db DB, tokenHash string) error {
	_, err := db.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash)
	return err
}

func (s *Store) DeleteSessionsForUser(ctx context.Context, db DB, userID string) error {
	_, err := db.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1::uuid`, userID)
	return err
}
