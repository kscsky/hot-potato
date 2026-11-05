package store

import (
	"context"

	"hotpotato/api/internal/domain"
)

func (s *Store) InboxItems(
	ctx context.Context, db DB, workspaceID, userID string, canManage bool,
) ([]domain.InboxItem, error) {
	rows, err := db.Query(ctx, `
		SELECT
			t.id::text, t.issue_id::text, i.title, t.title, t.position,
			t.state, t.waiting_reason, t.holder_kind, t.holder_label_snapshot, t.updated_at,
			CASE
				WHEN t.state = 'review' AND t.holder_kind = 'agent' THEN 'review'
				WHEN t.holder_kind = 'member' AND t.holder_id = $2::uuid
				     AND t.state IN ('ready', 'running') THEN 'mine'
				WHEN t.state = 'waiting' AND t.waiting_reason = 'agent_failed' THEN 'failed'
				WHEN t.state = 'waiting' AND t.waiting_reason IN ('runtime_offline', 'no_runtime') THEN 'offline'
				ELSE ''
			END AS kind
		FROM turns t
		JOIN issues i ON i.id = t.issue_id
		WHERE i.workspace_id = $1::uuid
		  AND (
			(t.holder_kind = 'member' AND t.holder_id = $2::uuid
			 AND t.state IN ('ready', 'running'))
			OR (t.state = 'review' AND t.holder_kind = 'agent'
			    AND ($3::boolean OR i.created_by = $2::uuid))
			OR (t.state = 'waiting' AND t.waiting_reason IN ('agent_failed', 'runtime_offline', 'no_runtime')
			    AND ($3::boolean OR i.created_by = $2::uuid))
		  )
		ORDER BY t.updated_at DESC
	`, workspaceID, userID, canManage)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []domain.InboxItem{}
	for rows.Next() {
		var item domain.InboxItem
		if err := rows.Scan(
			&item.TurnID, &item.IssueID, &item.IssueTitle, &item.TurnTitle, &item.Position,
			&item.State, &item.WaitingReason, &item.HolderKind, &item.HolderLabel,
			&item.UpdatedAt, &item.Kind,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
