package store

import (
	"context"
	"encoding/json"
)

func (s *Store) InsertActivity(
	ctx context.Context,
	db DB,
	workspaceID, issueID, actorKind string,
	actorID *string,
	verb string,
	payload map[string]any,
) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		INSERT INTO activities (workspace_id, issue_id, actor_kind, actor_id, verb, payload)
		VALUES ($1::uuid, $2::uuid, $3, $4::uuid, $5, $6::jsonb)
	`, workspaceID, issueID, actorKind, actorID, verb, string(body))
	return err
}

func (s *Store) InsertOutboxEvent(
	ctx context.Context,
	db DB,
	workspaceID, issueID, eventType string,
	payload map[string]any,
) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		INSERT INTO outbox_events (workspace_id, issue_id, type, payload)
		VALUES ($1::uuid, $2::uuid, $3, $4::jsonb)
	`, workspaceID, issueID, eventType, string(body))
	return err
}

func (s *Store) InsertUserOutboxEvent(
	ctx context.Context,
	db DB,
	workspaceID, issueID, userID, eventType string,
	payload map[string]any,
) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		INSERT INTO outbox_events (workspace_id, issue_id, user_id, type, payload)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5::jsonb)
	`, workspaceID, issueID, userID, eventType, string(body))
	return err
}
