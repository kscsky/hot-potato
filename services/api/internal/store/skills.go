package store

import (
	"context"

	"hotpotato/api/internal/domain"
)

const skillColumns = `
	s.id::text, s.workspace_id::text, s.name, s.description, s.content,
	COALESCE(s.created_by::text, ''), s.archived_at, s.created_at, s.updated_at,
	COALESCE((
		SELECT array_agg(a.name ORDER BY a.name)
		FROM agent_skills ak
		JOIN agents a ON a.id = ak.agent_id AND a.deleted_at IS NULL
		WHERE ak.skill_id = s.id
	), '{}'::text[])
`

func scanSkill(row interface{ Scan(...any) error }) (domain.Skill, error) {
	var skill domain.Skill
	var createdBy string
	err := row.Scan(
		&skill.ID, &skill.WorkspaceID, &skill.Name, &skill.Description, &skill.Content,
		&createdBy, &skill.ArchivedAt, &skill.CreatedAt, &skill.UpdatedAt, &skill.AgentNames,
	)
	if err != nil {
		return domain.Skill{}, err
	}
	if createdBy != "" {
		skill.CreatedBy = &createdBy
	}
	return skill, nil
}

func (s *Store) CreateSkill(
	ctx context.Context, db DB,
	workspaceID, name, description, content string, createdBy string,
) (domain.Skill, error) {
	var id string
	err := db.QueryRow(ctx, `
		INSERT INTO skills (workspace_id, name, description, content, created_by)
		VALUES ($1::uuid, $2, $3, $4, $5::uuid)
		RETURNING id::text
	`, workspaceID, name, description, content, createdBy).Scan(&id)
	if err != nil {
		return domain.Skill{}, err
	}
	return s.SkillByID(ctx, db, workspaceID, id)
}

func (s *Store) ListSkills(ctx context.Context, db DB, workspaceID string) ([]domain.Skill, error) {
	rows, err := db.Query(ctx, `
		SELECT `+skillColumns+`
		FROM skills s
		WHERE s.workspace_id = $1::uuid
		ORDER BY s.archived_at IS NOT NULL, s.name ASC
	`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	skills := []domain.Skill{}
	for rows.Next() {
		skill, err := scanSkill(rows)
		if err != nil {
			return nil, err
		}
		skills = append(skills, skill)
	}
	return skills, rows.Err()
}

func (s *Store) SkillByID(ctx context.Context, db DB, workspaceID, skillID string) (domain.Skill, error) {
	return scanSkill(db.QueryRow(ctx, `
		SELECT `+skillColumns+`
		FROM skills s
		WHERE s.id = $1::uuid AND s.workspace_id = $2::uuid
	`, skillID, workspaceID))
}

func (s *Store) UpdateSkill(
	ctx context.Context, db DB,
	workspaceID, skillID, name, description, content string,
) (domain.Skill, error) {
	var id string
	err := db.QueryRow(ctx, `
		UPDATE skills
		SET name = $3, description = $4, content = $5, updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND archived_at IS NULL
		RETURNING id::text
	`, skillID, workspaceID, name, description, content).Scan(&id)
	if err != nil {
		return domain.Skill{}, err
	}
	return s.SkillByID(ctx, db, workspaceID, id)
}

func (s *Store) ArchiveSkill(ctx context.Context, db DB, workspaceID, skillID string) (bool, error) {
	tag, err := db.Exec(ctx, `
		UPDATE skills
		SET archived_at = now(), updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND archived_at IS NULL
	`, skillID, workspaceID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) ReplaceAgentSkills(ctx context.Context, db DB, agentID string, skillIDs []string) error {
	if _, err := db.Exec(ctx, `DELETE FROM agent_skills WHERE agent_id = $1::uuid`, agentID); err != nil {
		return err
	}
	for _, skillID := range skillIDs {
		if _, err := db.Exec(ctx, `
			INSERT INTO agent_skills (agent_id, skill_id) VALUES ($1::uuid, $2::uuid)
			ON CONFLICT DO NOTHING
		`, agentID, skillID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) AgentSkills(
	ctx context.Context, db DB, workspaceID, agentID string,
) ([]domain.Skill, error) {
	rows, err := db.Query(ctx, `
		SELECT `+skillColumns+`
		FROM agent_skills ak
		JOIN skills s ON s.id = ak.skill_id
		WHERE ak.agent_id = $1::uuid AND s.workspace_id = $2::uuid
		  AND s.archived_at IS NULL
		ORDER BY s.name ASC
	`, agentID, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	skills := []domain.Skill{}
	for rows.Next() {
		skill, err := scanSkill(rows)
		if err != nil {
			return nil, err
		}
		skills = append(skills, skill)
	}
	return skills, rows.Err()
}
