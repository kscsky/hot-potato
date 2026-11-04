package store

import (
	"context"
	"time"

	"hotpotato/api/internal/domain"
)

const invitationColumns = `
	id::text, workspace_id::text, email, role, invited_by::text,
	expires_at, accepted_at, revoked_at, created_at
`

func scanInvitation(row interface{ Scan(...any) error }) (domain.Invitation, error) {
	var invitation domain.Invitation
	err := row.Scan(
		&invitation.ID, &invitation.WorkspaceID, &invitation.Email, &invitation.Role,
		&invitation.InvitedBy, &invitation.ExpiresAt, &invitation.AcceptedAt,
		&invitation.RevokedAt, &invitation.CreatedAt,
	)
	return invitation, err
}

func (s *Store) CreateInvitation(
	ctx context.Context, db DB,
	workspaceID, email, role, invitedBy, tokenHash string,
	expiresAt time.Time,
) (domain.Invitation, error) {
	row := db.QueryRow(ctx, `
		INSERT INTO workspace_invitations (workspace_id, email, role, invited_by, token_hash, expires_at)
		VALUES ($1::uuid, $2, $3, $4::uuid, $5, $6)
		RETURNING `+invitationColumns,
		workspaceID, email, role, invitedBy, tokenHash, expiresAt,
	)
	return scanInvitation(row)
}

func (s *Store) ListPendingInvitations(ctx context.Context, db DB, workspaceID string) ([]domain.Invitation, error) {
	rows, err := db.Query(ctx, `
		SELECT `+invitationColumns+`
		FROM workspace_invitations
		WHERE workspace_id = $1::uuid AND accepted_at IS NULL AND revoked_at IS NULL
		ORDER BY created_at DESC, id DESC
	`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	invitations := []domain.Invitation{}
	for rows.Next() {
		invitation, err := scanInvitation(rows)
		if err != nil {
			return nil, err
		}
		invitations = append(invitations, invitation)
	}
	return invitations, rows.Err()
}

func (s *Store) RevokeInvitation(ctx context.Context, db DB, workspaceID, invitationID string) error {
	var id string
	return db.QueryRow(ctx, `
		UPDATE workspace_invitations
		SET revoked_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid
		  AND accepted_at IS NULL AND revoked_at IS NULL
		RETURNING id::text
	`, invitationID, workspaceID).Scan(&id)
}

func (s *Store) InvitationByTokenHashForUpdate(ctx context.Context, db DB, tokenHash string) (domain.Invitation, error) {
	row := db.QueryRow(ctx, `
		SELECT `+invitationColumns+`
		FROM workspace_invitations
		WHERE token_hash = $1
		FOR UPDATE
	`, tokenHash)
	return scanInvitation(row)
}

func (s *Store) MarkInvitationAccepted(ctx context.Context, db DB, invitationID, userID string) error {
	_, err := db.Exec(ctx, `
		UPDATE workspace_invitations
		SET accepted_at = now(), accepted_by = $2::uuid
		WHERE id = $1::uuid AND accepted_at IS NULL AND revoked_at IS NULL
	`, invitationID, userID)
	return err
}

func (s *Store) HasMembership(ctx context.Context, db DB, workspaceID, userID string) (bool, error) {
	var exists bool
	err := db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM memberships WHERE workspace_id = $1::uuid AND user_id = $2::uuid
		)
	`, workspaceID, userID).Scan(&exists)
	return exists, err
}
