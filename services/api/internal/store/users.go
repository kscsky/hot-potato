package store

import (
	"context"

	"hotpotato/api/internal/domain"
)

const userColumns = `id::text, email, password_hash, display_name, email_verified_at, created_at`

func scanUser(row interface{ Scan(...any) error }) (domain.User, error) {
	var user domain.User
	err := row.Scan(
		&user.ID, &user.Email, &user.PasswordHash, &user.DisplayName,
		&user.EmailVerifiedAt, &user.CreatedAt,
	)
	return user, err
}

func (s *Store) CreateUser(ctx context.Context, db DB, email, passwordHash, displayName string) (domain.User, error) {
	row := db.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, display_name)
		VALUES ($1, $2, $3)
		RETURNING `+userColumns,
		email, passwordHash, displayName)
	return scanUser(row)
}

func (s *Store) MarkEmailVerified(ctx context.Context, db DB, userID string) error {
	_, err := db.Exec(ctx, `
		UPDATE users SET email_verified_at = COALESCE(email_verified_at, now())
		WHERE id = $1::uuid
	`, userID)
	return err
}

func (s *Store) UpdatePassword(ctx context.Context, db DB, userID, passwordHash string) error {
	_, err := db.Exec(ctx, `
		UPDATE users SET password_hash = $2 WHERE id = $1::uuid
	`, userID, passwordHash)
	return err
}

func (s *Store) DeleteUser(ctx context.Context, db DB, userID string) error {
	_, err := db.Exec(ctx, `DELETE FROM users WHERE id = $1::uuid`, userID)
	return err
}

func (s *Store) UserByEmail(ctx context.Context, db DB, email string) (domain.User, error) {
	row := db.QueryRow(ctx, `
		SELECT `+userColumns+`
		FROM users
		WHERE email = $1
	`, email)
	return scanUser(row)
}

func (s *Store) UserByID(ctx context.Context, db DB, userID string) (domain.User, error) {
	row := db.QueryRow(ctx, `
		SELECT `+userColumns+`
		FROM users
		WHERE id = $1::uuid
	`, userID)
	return scanUser(row)
}

func (s *Store) LockUser(ctx context.Context, db DB, userID string) error {
	var id string
	return db.QueryRow(ctx, `SELECT id::text FROM users WHERE id = $1::uuid FOR UPDATE`, userID).Scan(&id)
}

func (s *Store) PasswordHashByUserID(ctx context.Context, db DB, userID string) (string, error) {
	var hash string
	err := db.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1::uuid`, userID).Scan(&hash)
	return hash, err
}
