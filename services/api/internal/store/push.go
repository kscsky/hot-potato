package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

func (s *Store) ClaimPushDelivery(
	ctx context.Context, db DB, tokenID string, outboxEventID int64,
) (bool, error) {
	var id int64
	err := db.QueryRow(ctx, `
		INSERT INTO push_deliveries (token_id, outbox_event_id)
		VALUES ($1::uuid, $2)
		ON CONFLICT (token_id, outbox_event_id) DO NOTHING
		RETURNING id
	`, tokenID, outboxEventID).Scan(&id)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

func (s *Store) FinishPushDelivery(
	ctx context.Context, db DB, tokenID string, outboxEventID int64,
	status, deliveryError string,
) error {
	_, err := db.Exec(ctx, `
		UPDATE push_deliveries
		SET status = $3, error = NULLIF($4, ''), finished_at = now()
		WHERE token_id = $1::uuid AND outbox_event_id = $2
	`, tokenID, outboxEventID, status, deliveryError)
	return err
}
