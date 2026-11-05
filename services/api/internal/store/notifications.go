package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"hotpotato/api/internal/domain"
)

const notificationColumns = `
	n.id::text, n.workspace_id::text, n.user_id::text, n.kind,
	COALESCE(n.issue_id::text, ''), COALESCE(n.comment_id::text, ''),
	n.actor_kind, COALESCE(n.actor_id::text, ''), n.read_at, n.created_at,
	COALESCE(i.title, '') AS issue_title, COALESCE(w.slug, '') AS workspace_slug,
	COALESCE(CASE n.actor_kind
		WHEN 'user' THEN u.display_name
		WHEN 'agent' THEN a.name
		ELSE '系统'
	END, '') AS actor_label
`

const notificationJoins = `
	LEFT JOIN issues i ON i.id = n.issue_id
	LEFT JOIN workspaces w ON w.id = n.workspace_id
	LEFT JOIN users u ON n.actor_kind = 'user' AND u.id = n.actor_id
	LEFT JOIN agents a ON n.actor_kind = 'agent' AND a.id = n.actor_id
`

func scanNotification(row interface{ Scan(...any) error }) (domain.Notification, error) {
	var notification domain.Notification
	err := row.Scan(
		&notification.ID, &notification.WorkspaceID, &notification.UserID, &notification.Kind,
		&notification.IssueID, &notification.CommentID, &notification.ActorKind,
		&notification.ActorID, &notification.ReadAt, &notification.CreatedAt,
		&notification.IssueTitle, &notification.WorkspaceSlug, &notification.ActorLabel,
	)
	return notification, err
}

func (s *Store) InsertNotification(
	ctx context.Context, db DB,
	workspaceID, userID, kind string,
	issueID, commentID *string,
	actorKind string, actorID *string,
) (string, bool, error) {
	var id string
	err := db.QueryRow(ctx, `
		INSERT INTO notifications
			(workspace_id, user_id, kind, issue_id, comment_id, actor_kind, actor_id)
		SELECT $1::uuid, $2::uuid, $3, $4::uuid, $5::uuid, $6, $7::uuid
		WHERE NOT EXISTS (
			SELECT 1 FROM notifications
			WHERE user_id = $2::uuid AND kind = $3 AND issue_id = $4::uuid
			  AND read_at IS NULL AND created_at > now() - interval '5 minutes'
		)
		RETURNING id::text
	`, workspaceID, userID, kind, issueID, commentID, actorKind, actorID).Scan(&id)
	if err != nil {
		if err == pgx.ErrNoRows {
			return "", false, nil
		}
		return "", false, err
	}
	return id, true, nil
}

func (s *Store) ListNotifications(
	ctx context.Context, db DB,
	userID string, workspaceID *string, unread bool, before *time.Time, limit int,
) ([]domain.Notification, error) {
	rows, err := db.Query(ctx, `
		SELECT `+notificationColumns+`
		FROM notifications n
		`+notificationJoins+`
		WHERE n.user_id = $1::uuid
		  AND ($2::uuid IS NULL OR n.workspace_id = $2::uuid)
		  AND ($3::boolean = false OR n.read_at IS NULL)
		  AND ($4::timestamptz IS NULL OR n.created_at < $4)
		ORDER BY n.created_at DESC, n.id DESC
		LIMIT $5
	`, userID, workspaceID, unread, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	notifications := []domain.Notification{}
	for rows.Next() {
		notification, err := scanNotification(rows)
		if err != nil {
			return nil, err
		}
		notifications = append(notifications, notification)
	}
	return notifications, rows.Err()
}

func (s *Store) UnreadNotificationCount(
	ctx context.Context, db DB, userID string, workspaceID *string,
) (int, error) {
	var count int
	err := db.QueryRow(ctx, `
		SELECT count(*)::int FROM notifications
		WHERE user_id = $1::uuid AND read_at IS NULL
		  AND ($2::uuid IS NULL OR workspace_id = $2::uuid)
	`, userID, workspaceID).Scan(&count)
	return count, err
}

func (s *Store) MarkNotificationRead(ctx context.Context, db DB, userID, notificationID string) (bool, error) {
	tag, err := db.Exec(ctx, `
		UPDATE notifications SET read_at = COALESCE(read_at, now())
		WHERE id = $1::uuid AND user_id = $2::uuid
	`, notificationID, userID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (s *Store) MarkAllNotificationsRead(
	ctx context.Context, db DB, userID string, workspaceID *string,
) (int, error) {
	tag, err := db.Exec(ctx, `
		UPDATE notifications SET read_at = now()
		WHERE user_id = $1::uuid AND read_at IS NULL
		  AND ($2::uuid IS NULL OR workspace_id = $2::uuid)
	`, userID, workspaceID)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

func (s *Store) IssueCreatorID(ctx context.Context, db DB, issueID string) (string, error) {
	var creator string
	err := db.QueryRow(ctx, `
		SELECT COALESCE(created_by::text, '') FROM issues WHERE id = $1::uuid
	`, issueID).Scan(&creator)
	return creator, err
}

func (s *Store) WorkspaceOwnerIDs(ctx context.Context, db DB, workspaceID string) ([]string, error) {
	rows, err := db.Query(ctx, `
		SELECT user_id::text FROM memberships
		WHERE workspace_id = $1::uuid AND role = 'owner'
		ORDER BY created_at ASC
	`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	owners := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		owners = append(owners, id)
	}
	return owners, rows.Err()
}

func (s *Store) HumanHolderAfter(
	ctx context.Context, db DB, issueID string, position int,
) (string, error) {
	var holder string
	err := db.QueryRow(ctx, `
		SELECT COALESCE(holder_id::text, '')
		FROM turns
		WHERE issue_id = $1::uuid AND holder_kind = 'member' AND position > $2
		  AND state NOT IN ('done', 'skipped')
		ORDER BY position ASC
		LIMIT 1
	`, issueID, position).Scan(&holder)
	if err == pgx.ErrNoRows {
		return "", nil
	}
	return holder, err
}

func (s *Store) ActiveMemberHolder(ctx context.Context, db DB, issueID string) (string, error) {
	var holder string
	err := db.QueryRow(ctx, `
		SELECT COALESCE(holder_id::text, '')
		FROM turns
		WHERE issue_id = $1::uuid AND holder_kind = 'member'
		  AND state IN ('ready', 'running', 'review', 'waiting')
		ORDER BY position ASC
		LIMIT 1
	`, issueID).Scan(&holder)
	if err == pgx.ErrNoRows {
		return "", nil
	}
	return holder, err
}
