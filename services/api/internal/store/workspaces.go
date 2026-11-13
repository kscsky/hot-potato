package store

import (
	"context"

	"hotpotato/api/internal/domain"
)

func (s *Store) CreateWorkspace(ctx context.Context, db DB, name, slug, createdBy string) (domain.Workspace, error) {
	var workspace domain.Workspace
	var defaultAgentID string
	err := db.QueryRow(ctx, `
		INSERT INTO workspaces (name, slug, created_by)
		VALUES ($1, $2, $3::uuid)
		RETURNING id::text, name, slug, COALESCE(created_by::text, ''), created_at, COALESCE(default_agent_id::text, '')
	`, name, slug, createdBy).Scan(
		&workspace.ID, &workspace.Name, &workspace.Slug, &workspace.CreatedBy, &workspace.CreatedAt,
		&defaultAgentID,
	)
	if err == nil && defaultAgentID != "" {
		workspace.DefaultAgentID = &defaultAgentID
	}
	return workspace, err
}

func (s *Store) CreateMembership(ctx context.Context, db DB, workspaceID, userID, role string) error {
	_, err := db.Exec(ctx, `
		INSERT INTO memberships (workspace_id, user_id, role)
		VALUES ($1::uuid, $2::uuid, $3)
	`, workspaceID, userID, role)
	return err
}

func (s *Store) WorkspaceByID(ctx context.Context, db DB, workspaceID string) (domain.Workspace, error) {
	var workspace domain.Workspace
	var defaultAgentID string
	err := db.QueryRow(ctx, `
		SELECT id::text, name, slug, COALESCE(created_by::text, ''), created_at, COALESCE(default_agent_id::text, '')
		FROM workspaces
		WHERE id = $1::uuid
	`, workspaceID).Scan(
		&workspace.ID, &workspace.Name, &workspace.Slug,
		&workspace.CreatedBy, &workspace.CreatedAt, &defaultAgentID,
	)
	if err == nil && defaultAgentID != "" {
		workspace.DefaultAgentID = &defaultAgentID
	}
	return workspace, err
}

func (s *Store) WorkspaceByIdentifier(ctx context.Context, db DB, identifier string) (domain.Workspace, error) {
	var workspace domain.Workspace
	var defaultAgentID string
	err := db.QueryRow(ctx, `
		SELECT id::text, name, slug, COALESCE(created_by::text, ''), created_at, COALESCE(default_agent_id::text, '')
		FROM workspaces
		WHERE slug = $1 OR id::text = $1
	`, identifier).Scan(
		&workspace.ID, &workspace.Name, &workspace.Slug, &workspace.CreatedBy, &workspace.CreatedAt,
		&defaultAgentID,
	)
	if err == nil && defaultAgentID != "" {
		workspace.DefaultAgentID = &defaultAgentID
	}
	return workspace, err
}

func (s *Store) MembershipFor(ctx context.Context, db DB, workspaceID, userID string) (domain.Membership, error) {
	var membership domain.Membership
	err := db.QueryRow(ctx, `
		SELECT workspace_id::text, user_id::text, role, created_at
		FROM memberships
		WHERE workspace_id = $1::uuid AND user_id = $2::uuid
	`, workspaceID, userID).Scan(
		&membership.WorkspaceID, &membership.UserID, &membership.Role, &membership.CreatedAt,
	)
	return membership, err
}

func (s *Store) MembershipsForUser(ctx context.Context, db DB, userID string) ([]domain.MeMembership, error) {
	rows, err := db.Query(ctx, `
		SELECT m.workspace_id::text, w.name, w.slug, m.role, w.created_at
		FROM memberships m
		JOIN workspaces w ON w.id = m.workspace_id
		WHERE m.user_id = $1::uuid
		ORDER BY w.created_at ASC, w.id ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	memberships := []domain.MeMembership{}
	for rows.Next() {
		var membership domain.MeMembership
		if err := rows.Scan(
			&membership.WorkspaceID, &membership.WorkspaceName,
			&membership.WorkspaceSlug, &membership.Role, &membership.WorkspaceCreatedAt,
		); err != nil {
			return nil, err
		}
		memberships = append(memberships, membership)
	}
	return memberships, rows.Err()
}

func (s *Store) UpdateWorkspaceName(
	ctx context.Context, db DB, workspaceID, name string,
) (domain.Workspace, error) {
	var workspace domain.Workspace
	var defaultAgentID string
	err := db.QueryRow(ctx, `
		UPDATE workspaces SET name = $2
		WHERE id = $1::uuid
		RETURNING id::text, name, slug, COALESCE(created_by::text, ''), created_at, COALESCE(default_agent_id::text, '')
	`, workspaceID, name).Scan(
		&workspace.ID, &workspace.Name, &workspace.Slug,
		&workspace.CreatedBy, &workspace.CreatedAt, &defaultAgentID,
	)
	if err == nil && defaultAgentID != "" {
		workspace.DefaultAgentID = &defaultAgentID
	}
	return workspace, err
}

// SetWorkspaceDefaultAgent pins (or clears, nil) the agent preselected for
// new issues in this workspace.
func (s *Store) SetWorkspaceDefaultAgent(
	ctx context.Context, db DB, workspaceID string, agentID *string,
) (domain.Workspace, error) {
	var workspace domain.Workspace
	var defaultAgentID string
	err := db.QueryRow(ctx, `
		UPDATE workspaces SET default_agent_id = $2::uuid
		WHERE id = $1::uuid
		RETURNING id::text, name, slug, COALESCE(created_by::text, ''), created_at, COALESCE(default_agent_id::text, '')
	`, workspaceID, agentID).Scan(
		&workspace.ID, &workspace.Name, &workspace.Slug,
		&workspace.CreatedBy, &workspace.CreatedAt, &defaultAgentID,
	)
	if err == nil && defaultAgentID != "" {
		workspace.DefaultAgentID = &defaultAgentID
	}
	return workspace, err
}

func (s *Store) UpdateMembershipRole(
	ctx context.Context, db DB, workspaceID, userID, role string,
) error {
	_, err := db.Exec(ctx, `
		UPDATE memberships SET role = $3
		WHERE workspace_id = $1::uuid AND user_id = $2::uuid
	`, workspaceID, userID, role)
	return err
}

func (s *Store) DeleteMembership(
	ctx context.Context, db DB, workspaceID, userID string,
) error {
	_, err := db.Exec(ctx, `
		DELETE FROM memberships WHERE workspace_id = $1::uuid AND user_id = $2::uuid
	`, workspaceID, userID)
	return err
}

func (s *Store) CountWorkspaceOwners(
	ctx context.Context, db DB, workspaceID string,
) (int, error) {
	var count int
	err := db.QueryRow(ctx, `
		SELECT count(*)::int FROM memberships
		WHERE workspace_id = $1::uuid AND role = 'owner'
	`, workspaceID).Scan(&count)
	return count, err
}

func (s *Store) DeleteWorkspaceBySlug(ctx context.Context, slug string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM workspaces WHERE slug = $1`, slug)
	return err
}

func (s *Store) DeleteWorkspacesByCreator(ctx context.Context, userID string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM workspaces WHERE created_by = $1::uuid`, userID)
	return err
}

func (s *Store) WorkspaceMemberByID(ctx context.Context, db DB, workspaceID, userID string) (domain.MemberView, error) {
	var member domain.MemberView
	err := db.QueryRow(ctx, `
		SELECT u.id::text, u.display_name, u.email, m.role, m.created_at
		FROM memberships m
		JOIN users u ON u.id = m.user_id
		WHERE m.workspace_id = $1::uuid AND m.user_id = $2::uuid
	`, workspaceID, userID).Scan(
		&member.UserID, &member.DisplayName, &member.Email, &member.Role, &member.CreatedAt,
	)
	return member, err
}

func (s *Store) WorkspaceMembers(ctx context.Context, db DB, workspaceID string) ([]domain.MemberView, error) {
	rows, err := db.Query(ctx, `
		SELECT u.id::text, u.display_name, u.email, m.role, m.created_at
		FROM memberships m
		JOIN users u ON u.id = m.user_id
		WHERE m.workspace_id = $1::uuid
		ORDER BY CASE m.role WHEN 'owner' THEN 0 WHEN 'admin' THEN 1 ELSE 2 END, u.display_name ASC
	`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	members := []domain.MemberView{}
	for rows.Next() {
		var member domain.MemberView
		if err := rows.Scan(
			&member.UserID, &member.DisplayName, &member.Email, &member.Role, &member.CreatedAt,
		); err != nil {
			return nil, err
		}
		members = append(members, member)
	}
	return members, rows.Err()
}
