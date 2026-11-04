package store

import (
	"context"

	"hotpotato/api/internal/domain"
)

func (s *Store) CreateUser(ctx context.Context, db DB, email, passwordHash, displayName string) (domain.User, error) {
	var user domain.User
	err := db.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, display_name)
		VALUES ($1, $2, $3)
		RETURNING id::text, email, password_hash, display_name, created_at
	`, email, passwordHash, displayName).Scan(
		&user.ID, &user.Email, &user.PasswordHash, &user.DisplayName, &user.CreatedAt,
	)
	return user, err
}

func (s *Store) DeleteUser(ctx context.Context, userID string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM users WHERE id = $1::uuid`, userID)
	return err
}

func (s *Store) UserByEmail(ctx context.Context, db DB, email string) (domain.User, error) {
	var user domain.User
	err := db.QueryRow(ctx, `
		SELECT id::text, email, password_hash, display_name, created_at
		FROM users
		WHERE email = $1
	`, email).Scan(
		&user.ID, &user.Email, &user.PasswordHash, &user.DisplayName, &user.CreatedAt,
	)
	return user, err
}
