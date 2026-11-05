package store

import (
	"context"

	"hotpotato/api/internal/domain"
)

const squadColumns = `
	s.id::text, s.workspace_id::text, s.name, s.description,
	COALESCE(s.created_by::text, ''), s.created_at, s.updated_at
`

const squadMemberColumns = `
	sm.id::text, sm.squad_id::text, sm.user_id::text, u.display_name,
	COALESCE(sm.agent_id::text, ''), COALESCE(a.name, ''), COALESCE(a.color, ''), sm.created_at
`

func scanSquad(row interface{ Scan(...any) error }) (domain.Squad, error) {
	var squad domain.Squad
	err := row.Scan(
		&squad.ID, &squad.WorkspaceID, &squad.Name, &squad.Description,
		&squad.CreatedBy, &squad.CreatedAt, &squad.UpdatedAt,
	)
	return squad, err
}

func (s *Store) CreateSquad(
	ctx context.Context, db DB,
	workspaceID, name, description, createdBy string,
) (domain.Squad, error) {
	var squadID string
	err := db.QueryRow(ctx, `
		INSERT INTO squads (workspace_id, name, description, created_by)
		VALUES ($1::uuid, $2, $3, $4::uuid)
		RETURNING id::text
	`, workspaceID, name, description, createdBy).Scan(&squadID)
	if err != nil {
		return domain.Squad{}, err
	}
	return s.SquadByID(ctx, db, workspaceID, squadID)
}

func (s *Store) ListSquads(ctx context.Context, db DB, workspaceID string) ([]domain.Squad, error) {
	rows, err := db.Query(ctx, `
		SELECT `+squadColumns+`
		FROM squads s
		WHERE s.workspace_id = $1::uuid AND s.deleted_at IS NULL
		ORDER BY s.created_at ASC, s.id ASC
	`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	squads := []domain.Squad{}
	for rows.Next() {
		squad, err := scanSquad(rows)
		if err != nil {
			return nil, err
		}
		squads = append(squads, squad)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for index := range squads {
		members, err := s.SquadMembers(ctx, db, squads[index].ID)
		if err != nil {
			return nil, err
		}
		squads[index].Members = members
	}
	return squads, nil
}

func (s *Store) SquadByID(ctx context.Context, db DB, workspaceID, squadID string) (domain.Squad, error) {
	squad, err := scanSquad(db.QueryRow(ctx, `
		SELECT `+squadColumns+`
		FROM squads s
		WHERE s.id = $1::uuid AND s.workspace_id = $2::uuid AND s.deleted_at IS NULL
	`, squadID, workspaceID))
	if err != nil {
		return domain.Squad{}, err
	}
	members, err := s.SquadMembers(ctx, db, squad.ID)
	if err != nil {
		return domain.Squad{}, err
	}
	squad.Members = members
	return squad, nil
}

func (s *Store) UpdateSquad(
	ctx context.Context, db DB,
	squadID, name, description string,
) (domain.Squad, error) {
	var workspaceID string
	err := db.QueryRow(ctx, `
		UPDATE squads
		SET name = $2, description = $3, updated_at = now()
		WHERE id = $1::uuid AND deleted_at IS NULL
		RETURNING workspace_id::text
	`, squadID, name, description).Scan(&workspaceID)
	if err != nil {
		return domain.Squad{}, err
	}
	return s.SquadByID(ctx, db, workspaceID, squadID)
}

func (s *Store) SoftDeleteSquad(ctx context.Context, db DB, workspaceID, squadID string) (bool, error) {
	tag, err := db.Exec(ctx, `
		UPDATE squads
		SET deleted_at = now(), updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND deleted_at IS NULL
	`, squadID, workspaceID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) SquadMembers(ctx context.Context, db DB, squadID string) ([]domain.SquadMember, error) {
	rows, err := db.Query(ctx, `
		SELECT `+squadMemberColumns+`
		FROM squad_members sm
		JOIN users u ON u.id = sm.user_id
		LEFT JOIN agents a ON a.id = sm.agent_id
		WHERE sm.squad_id = $1::uuid
		ORDER BY sm.created_at ASC, sm.id ASC
	`, squadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	members := []domain.SquadMember{}
	for rows.Next() {
		member, err := scanSquadMember(rows)
		if err != nil {
			return nil, err
		}
		members = append(members, member)
	}
	return members, rows.Err()
}

func scanSquadMember(row interface{ Scan(...any) error }) (domain.SquadMember, error) {
	var member domain.SquadMember
	var agentID string
	err := row.Scan(
		&member.ID, &member.SquadID, &member.UserID, &member.DisplayName,
		&agentID, &member.AgentName, &member.AgentColor, &member.CreatedAt,
	)
	if err != nil {
		return domain.SquadMember{}, err
	}
	if agentID != "" {
		member.AgentID = &agentID
	}
	return member, nil
}

func (s *Store) ReplaceSquadMembers(
	ctx context.Context, db DB, squadID string, members []domain.SquadMember,
) error {
	if _, err := db.Exec(ctx, `DELETE FROM squad_members WHERE squad_id = $1::uuid`, squadID); err != nil {
		return err
	}
	for _, member := range members {
		if _, err := db.Exec(ctx, `
			INSERT INTO squad_members (squad_id, user_id, agent_id)
			VALUES ($1::uuid, $2::uuid, $3::uuid)
		`, squadID, member.UserID, member.AgentID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) SquadExists(ctx context.Context, db DB, workspaceID, squadID string) (bool, error) {
	var exists bool
	err := db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM squads
			WHERE id = $1::uuid AND workspace_id = $2::uuid AND deleted_at IS NULL
		)
	`, squadID, workspaceID).Scan(&exists)
	return exists, err
}

func (s *Store) SquadMemberForUser(
	ctx context.Context, db DB, squadID, userID string,
) (domain.SquadMember, error) {
	return scanSquadMember(db.QueryRow(ctx, `
		SELECT `+squadMemberColumns+`
		FROM squad_members sm
		JOIN users u ON u.id = sm.user_id
		LEFT JOIN agents a ON a.id = sm.agent_id
		WHERE sm.squad_id = $1::uuid AND sm.user_id = $2::uuid
	`, squadID, userID))
}
