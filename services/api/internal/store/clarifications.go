package store

import (
	"context"
)

const clarifyActiveStatuses = `('checking', 'questions', 'confirm', 'clear', 'failed')`

func (s *Store) TurnClarification(
	ctx context.Context, db DB, workspaceID, issueID, turnID string,
) ([]byte, error) {
	var raw []byte
	err := db.QueryRow(ctx, `
		SELECT session
		FROM turn_clarifications
		WHERE turn_id = $1::uuid AND issue_id = $2::uuid AND workspace_id = $3::uuid
	`, turnID, issueID, workspaceID).Scan(&raw)
	return raw, err
}

func (s *Store) LatestTurnClarificationForIssue(
	ctx context.Context, db DB, workspaceID, issueID string,
) (turnID string, raw []byte, err error) {
	err = db.QueryRow(ctx, `
		SELECT turn_id::text, session
		FROM turn_clarifications
		WHERE issue_id = $1::uuid AND workspace_id = $2::uuid
		ORDER BY updated_at DESC
		LIMIT 1
	`, issueID, workspaceID).Scan(&turnID, &raw)
	return turnID, raw, err
}

func (s *Store) ActiveTurnClarificationForIssue(
	ctx context.Context, db DB, workspaceID, issueID string,
) (turnID string, raw []byte, err error) {
	err = db.QueryRow(ctx, `
		SELECT turn_id::text, session
		FROM turn_clarifications
		WHERE issue_id = $1::uuid AND workspace_id = $2::uuid
		  AND session->>'status' IN `+clarifyActiveStatuses+`
		ORDER BY updated_at DESC
		LIMIT 1
	`, issueID, workspaceID).Scan(&turnID, &raw)
	return turnID, raw, err
}

func (s *Store) TurnClarificationByInvocation(
	ctx context.Context, db DB, workspaceID, issueID, invocationID string,
) (turnID string, raw []byte, err error) {
	err = db.QueryRow(ctx, `
		SELECT turn_id::text, session
		FROM turn_clarifications
		WHERE issue_id = $1::uuid AND workspace_id = $2::uuid
		  AND session->>'invocation_id' = $3
		LIMIT 1
	`, issueID, workspaceID, invocationID).Scan(&turnID, &raw)
	return turnID, raw, err
}

func (s *Store) TurnClarificationByInvocationForUpdate(
	ctx context.Context, db DB, workspaceID, issueID, invocationID string,
) (turnID string, raw []byte, err error) {
	err = db.QueryRow(ctx, `
		SELECT turn_id::text, session
		FROM turn_clarifications
		WHERE issue_id = $1::uuid AND workspace_id = $2::uuid
		  AND session->>'invocation_id' = $3
		FOR UPDATE
	`, issueID, workspaceID, invocationID).Scan(&turnID, &raw)
	return turnID, raw, err
}

func (s *Store) SetTurnClarification(
	ctx context.Context, db DB, workspaceID, issueID, turnID string, raw []byte,
) error {
	_, err := db.Exec(ctx, `
		WITH upsert AS (
			INSERT INTO turn_clarifications (turn_id, issue_id, workspace_id, session, updated_at)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4::jsonb, now())
			ON CONFLICT (turn_id) DO UPDATE
			SET session = EXCLUDED.session, updated_at = now()
			RETURNING issue_id
		)
		UPDATE issues SET updated_at = now()
		WHERE id = (SELECT issue_id FROM upsert)
	`, turnID, issueID, workspaceID, raw)
	return err
}
