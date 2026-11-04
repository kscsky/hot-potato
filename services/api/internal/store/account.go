package store

import (
	"context"
	"time"
)

type OwnedWorkspace struct {
	ID           string
	OtherMembers int
}

type ExportedWorkspace struct {
	ID        string
	Name      string
	Slug      string
	Role      string
	CreatedAt time.Time
}

type ExportedIssue struct {
	ID            string
	WorkspaceID   string
	WorkspaceName string
	WorkspaceSlug string
	Title         string
	Description   string
	Status        string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type ExportedHandoff struct {
	ID            string
	TurnID        string
	IssueID       string
	IssueTitle    string
	WorkspaceSlug string
	Summary       string
	NextBrief     string
	OpenQuestions []string
	CreatedAt     time.Time
}

type ExportedInvitation struct {
	ID          string
	WorkspaceID string
	Email       string
	Role        string
	ExpiresAt   time.Time
	AcceptedAt  *time.Time
	RevokedAt   *time.Time
	CreatedAt   time.Time
}

func (s *Store) LockOwnedWorkspaces(ctx context.Context, db DB, userID string) ([]OwnedWorkspace, error) {
	rows, err := db.Query(ctx, `
		SELECT w.id::text,
		       (SELECT count(*) FROM memberships m2
		        WHERE m2.workspace_id = w.id AND m2.user_id <> $1::uuid)::int
		FROM workspaces w
		JOIN memberships m ON m.workspace_id = w.id
		WHERE m.user_id = $1::uuid AND m.role = 'owner'
		FOR UPDATE OF w
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	owned := []OwnedWorkspace{}
	for rows.Next() {
		var workspace OwnedWorkspace
		if err := rows.Scan(&workspace.ID, &workspace.OtherMembers); err != nil {
			return nil, err
		}
		owned = append(owned, workspace)
	}
	return owned, rows.Err()
}

func (s *Store) OwnerSuccessor(ctx context.Context, db DB, workspaceID, excludingUserID string) (string, error) {
	var userID string
	err := db.QueryRow(ctx, `
		SELECT m.user_id::text
		FROM memberships m
		WHERE m.workspace_id = $1::uuid AND m.user_id <> $2::uuid
		ORDER BY CASE m.role WHEN 'owner' THEN 0 WHEN 'admin' THEN 1 ELSE 2 END, m.created_at ASC
		LIMIT 1
	`, workspaceID, excludingUserID).Scan(&userID)
	return userID, err
}

func (s *Store) TransferWorkspaceOwner(ctx context.Context, db DB, workspaceID, userID string) error {
	_, err := db.Exec(ctx, `
		UPDATE memberships SET role = 'owner'
		WHERE workspace_id = $1::uuid AND user_id = $2::uuid
	`, workspaceID, userID)
	return err
}

func (s *Store) DeleteWorkspaceByID(ctx context.Context, db DB, workspaceID string) error {
	_, err := db.Exec(ctx, `DELETE FROM workspaces WHERE id = $1::uuid`, workspaceID)
	return err
}

func (s *Store) CreatedWorkspacesByUser(ctx context.Context, db DB, userID string) ([]ExportedWorkspace, error) {
	rows, err := db.Query(ctx, `
		SELECT w.id::text, w.name, w.slug, COALESCE(m.role, ''), w.created_at
		FROM workspaces w
		LEFT JOIN memberships m ON m.workspace_id = w.id AND m.user_id = $1::uuid
		WHERE w.created_by = $1::uuid
		ORDER BY w.created_at ASC, w.id ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []ExportedWorkspace{}
	for rows.Next() {
		var item ExportedWorkspace
		if err := rows.Scan(&item.ID, &item.Name, &item.Slug, &item.Role, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) CreatedIssuesByUser(ctx context.Context, db DB, userID string) ([]ExportedIssue, error) {
	rows, err := db.Query(ctx, `
		SELECT i.id::text, i.workspace_id::text, w.name, w.slug,
		       i.title, i.description, i.status, i.created_at, i.updated_at
		FROM issues i
		JOIN workspaces w ON w.id = i.workspace_id
		WHERE i.created_by = $1::uuid
		ORDER BY i.created_at ASC, i.id ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []ExportedIssue{}
	for rows.Next() {
		var item ExportedIssue
		if err := rows.Scan(
			&item.ID, &item.WorkspaceID, &item.WorkspaceName, &item.WorkspaceSlug,
			&item.Title, &item.Description, &item.Status, &item.CreatedAt, &item.UpdatedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) MemberHandoffsByUser(ctx context.Context, db DB, userID string) ([]ExportedHandoff, error) {
	rows, err := db.Query(ctx, `
		SELECT h.id::text, h.turn_id::text, i.id::text, i.title, w.slug,
		       h.summary, h.next_brief, h.open_questions, h.created_at
		FROM handoffs h
		JOIN turns t ON t.id = h.turn_id
		JOIN issues i ON i.id = t.issue_id
		JOIN workspaces w ON w.id = i.workspace_id
		WHERE h.author_kind = 'member' AND h.author_id = $1::uuid
		ORDER BY h.created_at ASC, h.id ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []ExportedHandoff{}
	for rows.Next() {
		var item ExportedHandoff
		if err := rows.Scan(
			&item.ID, &item.TurnID, &item.IssueID, &item.IssueTitle, &item.WorkspaceSlug,
			&item.Summary, &item.NextBrief, &item.OpenQuestions, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) InvitationsSentByUser(ctx context.Context, db DB, userID string) ([]ExportedInvitation, error) {
	rows, err := db.Query(ctx, `
		SELECT id::text, workspace_id::text, email, role, expires_at,
		       accepted_at, revoked_at, created_at
		FROM workspace_invitations
		WHERE invited_by = $1::uuid
		ORDER BY created_at ASC, id ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []ExportedInvitation{}
	for rows.Next() {
		var item ExportedInvitation
		if err := rows.Scan(
			&item.ID, &item.WorkspaceID, &item.Email, &item.Role, &item.ExpiresAt,
			&item.AcceptedAt, &item.RevokedAt, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
