package store

import (
	"context"
	"time"
)

type IdempotencyRecord struct {
	UserID         string
	Key            string
	Method         string
	Path           string
	RequestHash    string
	ResponseStatus int
	ResponseBody   []byte
	ExpiresAt      time.Time
}

func (s *Store) ReserveIdempotencyKey(
	ctx context.Context,
	userID, key, method, path, requestHash string,
	expiresAt time.Time,
) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `
		INSERT INTO idempotency_keys (user_id, key, method, path, request_hash, response_status, response_body, expires_at)
		VALUES ($1::uuid, $2, $3, $4, $5, 0, '{}'::jsonb, $6)
		ON CONFLICT (user_id, key) DO NOTHING
	`, userID, key, method, path, requestHash, expiresAt)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (s *Store) IdempotencyKey(ctx context.Context, userID, key string) (IdempotencyRecord, error) {
	var record IdempotencyRecord
	err := s.Pool.QueryRow(ctx, `
		SELECT user_id::text, key, method, path, request_hash, response_status, response_body, expires_at
		FROM idempotency_keys
		WHERE user_id = $1::uuid AND key = $2
	`, userID, key).Scan(
		&record.UserID, &record.Key, &record.Method, &record.Path,
		&record.RequestHash, &record.ResponseStatus, &record.ResponseBody, &record.ExpiresAt,
	)
	return record, err
}

func (s *Store) CompleteIdempotencyKey(ctx context.Context, userID, key string, status int, body []byte) error {
	if len(body) == 0 {
		body = []byte("{}")
	}
	_, err := s.Pool.Exec(ctx, `
		UPDATE idempotency_keys
		SET response_status = $3, response_body = $4::jsonb
		WHERE user_id = $1::uuid AND key = $2
	`, userID, key, status, string(body))
	return err
}

func (s *Store) DeleteIdempotencyKey(ctx context.Context, userID, key string) error {
	_, err := s.Pool.Exec(ctx, `
		DELETE FROM idempotency_keys WHERE user_id = $1::uuid AND key = $2
	`, userID, key)
	return err
}

func (s *Store) DeleteExpiredIdempotencyKey(ctx context.Context, userID, key string) error {
	_, err := s.Pool.Exec(ctx, `
		DELETE FROM idempotency_keys
		WHERE user_id = $1::uuid AND key = $2 AND expires_at < now()
	`, userID, key)
	return err
}

func (s *Store) CleanupIdempotency(ctx context.Context) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM idempotency_keys WHERE expires_at < now()`)
	return err
}
