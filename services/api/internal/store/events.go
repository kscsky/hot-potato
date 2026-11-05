package store

import (
	"context"
	"time"
)

type OutboxEvent struct {
	ID           int64
	WorkspaceID  string
	IssueID      string
	UserID       string
	Type         string
	Payload      map[string]any
	CreatedAt    time.Time
	DispatchedAt *time.Time
}

func (s *Store) UnpublishedEvents(ctx context.Context, limit int) ([]OutboxEvent, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, workspace_id::text, issue_id::text, COALESCE(user_id::text, ''), type, payload, created_at, dispatched_at
		FROM outbox_events
		WHERE dispatched_at IS NULL
		ORDER BY id ASC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := []OutboxEvent{}
	for rows.Next() {
		var event OutboxEvent
		if err := rows.Scan(
			&event.ID, &event.WorkspaceID, &event.IssueID, &event.UserID, &event.Type,
			&event.Payload, &event.CreatedAt, &event.DispatchedAt,
		); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func (s *Store) LatestOutboxEventID(ctx context.Context) (int64, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `SELECT COALESCE(MAX(id), 0) FROM outbox_events`).Scan(&id)
	return id, err
}

func (s *Store) EventsAfterGlobalID(ctx context.Context, afterID int64, limit int) ([]OutboxEvent, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, workspace_id::text, issue_id::text, COALESCE(user_id::text, ''), type, payload, created_at, dispatched_at
		FROM outbox_events
		WHERE id > $1
		ORDER BY id ASC
		LIMIT $2
	`, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := []OutboxEvent{}
	for rows.Next() {
		var event OutboxEvent
		if err := rows.Scan(
			&event.ID, &event.WorkspaceID, &event.IssueID, &event.UserID, &event.Type,
			&event.Payload, &event.CreatedAt, &event.DispatchedAt,
		); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func (s *Store) MarkEventsDispatched(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := s.Pool.Exec(ctx, `
		UPDATE outbox_events SET dispatched_at = now()
		WHERE id = ANY($1) AND dispatched_at IS NULL
	`, ids)
	return err
}

func (s *Store) EventsAfter(ctx context.Context, issueID string, afterID int64) ([]OutboxEvent, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, workspace_id::text, issue_id::text, COALESCE(user_id::text, ''), type, payload, created_at, dispatched_at
		FROM outbox_events
		WHERE issue_id = $1::uuid AND id > $2
		ORDER BY id ASC
		LIMIT 500
	`, issueID, afterID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := []OutboxEvent{}
	for rows.Next() {
		var event OutboxEvent
		if err := rows.Scan(
			&event.ID, &event.WorkspaceID, &event.IssueID, &event.UserID, &event.Type,
			&event.Payload, &event.CreatedAt, &event.DispatchedAt,
		); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func (s *Store) EventByID(ctx context.Context, issueID string, id int64) (OutboxEvent, error) {
	var event OutboxEvent
	err := s.Pool.QueryRow(ctx, `
		SELECT id, workspace_id::text, issue_id::text, COALESCE(user_id::text, ''), type, payload, created_at, dispatched_at
		FROM outbox_events
		WHERE issue_id = $1::uuid AND id = $2
	`, issueID, id).Scan(
		&event.ID, &event.WorkspaceID, &event.IssueID, &event.UserID, &event.Type,
		&event.Payload, &event.CreatedAt, &event.DispatchedAt,
	)
	return event, err
}

func (s *Store) LatestEventID(ctx context.Context, issueID string) (int64, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `
		SELECT COALESCE(MAX(id), 0) FROM outbox_events WHERE issue_id = $1::uuid
	`, issueID).Scan(&id)
	return id, err
}

func (s *Store) LatestUserEventID(ctx context.Context, userID string) (int64, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `
		SELECT COALESCE(MAX(id), 0) FROM outbox_events WHERE user_id = $1::uuid
	`, userID).Scan(&id)
	return id, err
}

func (s *Store) UserEventsAfter(ctx context.Context, userID string, afterID int64) ([]OutboxEvent, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT id, workspace_id::text, issue_id::text, COALESCE(user_id::text, ''), type, payload, created_at, dispatched_at
		FROM outbox_events
		WHERE user_id = $1::uuid AND id > $2
		ORDER BY id ASC
		LIMIT 500
	`, userID, afterID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := []OutboxEvent{}
	for rows.Next() {
		var event OutboxEvent
		if err := rows.Scan(
			&event.ID, &event.WorkspaceID, &event.IssueID, &event.UserID, &event.Type,
			&event.Payload, &event.CreatedAt, &event.DispatchedAt,
		); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func (s *Store) CleanupOutbox(ctx context.Context, retention time.Duration) error {
	_, err := s.Pool.Exec(ctx, `
		DELETE FROM outbox_events
		WHERE dispatched_at IS NOT NULL AND dispatched_at < now() - $1::interval
	`, retention.String())
	return err
}
