package store

import (
	"context"
	"encoding/json"

	"hotpotato/api/internal/domain"
)

func (s *Store) InsertInvocationEvents(
	ctx context.Context, db DB, invocationID string, events []domain.InvocationEvent,
) (int, error) {
	accepted := 0
	for _, event := range events {
		payload := event.Payload
		if payload == nil {
			payload = map[string]any{}
		}
		body, err := json.Marshal(payload)
		if err != nil {
			return accepted, err
		}
		tag, err := db.Exec(ctx, `
			INSERT INTO invocation_events (invocation_id, seq, kind, content, payload)
			VALUES ($1::uuid, $2, $3, $4, $5::jsonb)
			ON CONFLICT (invocation_id, seq) DO NOTHING
		`, invocationID, event.Seq, event.Kind, event.Content, string(body))
		if err != nil {
			return accepted, err
		}
		accepted += int(tag.RowsAffected())
	}
	return accepted, nil
}

func (s *Store) InvocationEventsAfter(
	ctx context.Context, db DB, invocationID string, after int64, limit int,
) ([]domain.InvocationEvent, error) {
	rows, err := db.Query(ctx, `
		SELECT id, invocation_id::text, seq, kind, content, payload, created_at
		FROM invocation_events
		WHERE invocation_id = $1::uuid AND seq > $2
		ORDER BY seq ASC
		LIMIT $3
	`, invocationID, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := []domain.InvocationEvent{}
	for rows.Next() {
		var event domain.InvocationEvent
		if err := rows.Scan(
			&event.ID, &event.InvocationID, &event.Seq, &event.Kind,
			&event.Content, &event.Payload, &event.CreatedAt,
		); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}
