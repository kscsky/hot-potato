package store

import (
	"context"

	"github.com/jackc/pgx/v5"

	"hotpotato/api/internal/domain"
)

const playbookColumns = `
	p.id::text, p.workspace_id::text, COALESCE(p.squad_id::text, ''),
	COALESCE((SELECT s.name FROM squads s WHERE s.id = p.squad_id), ''),
	COALESCE(p.repository_id::text, ''),
	COALESCE((SELECT r.name FROM repositories r WHERE r.id = p.repository_id), ''),
	p.name, p.description, p.knowledge_disabled, COALESCE(p.created_by::text, ''),
	p.version, p.created_at, p.updated_at
`

const playbookStepColumns = `
	ps.id::text, ps.playbook_id::text, ps.position, ps.title, ps.brief,
	ps.assignee_kind, ps.assignee_id::text,
	CASE ps.assignee_kind
		WHEN 'agent' THEN COALESCE(a.name, '')
		ELSE COALESCE(u.display_name, '')
	END AS assignee_name
`

func scanPlaybook(row interface{ Scan(...any) error }) (domain.Playbook, error) {
	var playbook domain.Playbook
	var squadID, repositoryID string
	err := row.Scan(
		&playbook.ID, &playbook.WorkspaceID, &squadID, &playbook.SquadName,
		&repositoryID, &playbook.RepositoryName,
		&playbook.Name, &playbook.Description, &playbook.KnowledgeDisabled,
		&playbook.CreatedBy, &playbook.Version, &playbook.CreatedAt, &playbook.UpdatedAt,
	)
	if err != nil {
		return domain.Playbook{}, err
	}
	if squadID != "" {
		playbook.SquadID = &squadID
	}
	if repositoryID != "" {
		playbook.RepositoryID = &repositoryID
	}
	return playbook, nil
}

func (s *Store) CreatePlaybook(
	ctx context.Context, db DB,
	workspaceID string, squadID, repositoryID *string, name, description string,
	knowledgeDisabled bool, createdBy string,
) (domain.Playbook, error) {
	var id string
	err := db.QueryRow(ctx, `
		INSERT INTO playbooks (
			workspace_id, squad_id, repository_id, name, description, knowledge_disabled, created_by
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7::uuid)
		RETURNING id::text
	`, workspaceID, squadID, repositoryID, name, description, knowledgeDisabled, createdBy).Scan(&id)
	if err != nil {
		return domain.Playbook{}, err
	}
	return s.PlaybookByID(ctx, db, workspaceID, id)
}

func (s *Store) ListPlaybooks(ctx context.Context, db DB, workspaceID string) ([]domain.Playbook, error) {
	rows, err := db.Query(ctx, `
		SELECT `+playbookColumns+`
		FROM playbooks p
		WHERE p.workspace_id = $1::uuid AND p.deleted_at IS NULL
		ORDER BY p.created_at ASC, p.id ASC
	`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	playbooks := []domain.Playbook{}
	for rows.Next() {
		playbook, err := scanPlaybook(rows)
		if err != nil {
			return nil, err
		}
		playbooks = append(playbooks, playbook)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for index := range playbooks {
		steps, err := s.PlaybookSteps(ctx, db, playbooks[index].ID)
		if err != nil {
			return nil, err
		}
		playbooks[index].Steps = steps
	}
	return playbooks, nil
}

func (s *Store) PlaybookByID(ctx context.Context, db DB, workspaceID, playbookID string) (domain.Playbook, error) {
	playbook, err := scanPlaybook(db.QueryRow(ctx, `
		SELECT `+playbookColumns+`
		FROM playbooks p
		WHERE p.id = $1::uuid AND p.workspace_id = $2::uuid AND p.deleted_at IS NULL
	`, playbookID, workspaceID))
	if err != nil {
		return domain.Playbook{}, err
	}
	steps, err := s.PlaybookSteps(ctx, db, playbook.ID)
	if err != nil {
		return domain.Playbook{}, err
	}
	playbook.Steps = steps
	return playbook, nil
}

func (s *Store) PlaybookSteps(ctx context.Context, db DB, playbookID string) ([]domain.PlaybookStep, error) {
	rows, err := db.Query(ctx, `
		SELECT `+playbookStepColumns+`
		FROM playbook_steps ps
		LEFT JOIN users u ON ps.assignee_kind IN ('user', 'squad_member') AND u.id = ps.assignee_id
		LEFT JOIN agents a ON ps.assignee_kind = 'agent' AND a.id = ps.assignee_id
		WHERE ps.playbook_id = $1::uuid
		ORDER BY ps.position ASC
	`, playbookID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	steps := []domain.PlaybookStep{}
	for rows.Next() {
		var step domain.PlaybookStep
		if err := rows.Scan(
			&step.ID, &step.PlaybookID, &step.Position, &step.Title, &step.Brief,
			&step.AssigneeKind, &step.AssigneeID, &step.AssigneeName,
		); err != nil {
			return nil, err
		}
		steps = append(steps, step)
	}
	return steps, rows.Err()
}

func (s *Store) UpdatePlaybook(
	ctx context.Context, db DB,
	workspaceID, playbookID string, squadID, repositoryID *string, name, description string,
	knowledgeDisabled bool,
) (domain.Playbook, error) {
	tag, err := db.Exec(ctx, `
		UPDATE playbooks
		SET squad_id = $3::uuid, repository_id = $4::uuid, name = $5, description = $6,
		    knowledge_disabled = $7, version = version + 1, updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND deleted_at IS NULL
	`, playbookID, workspaceID, squadID, repositoryID, name, description, knowledgeDisabled)
	if err != nil {
		return domain.Playbook{}, err
	}
	if tag.RowsAffected() == 0 {
		return domain.Playbook{}, pgx.ErrNoRows
	}
	return s.PlaybookByID(ctx, db, workspaceID, playbookID)
}

func (s *Store) ReplacePlaybookSteps(
	ctx context.Context, db DB, playbookID string, steps []domain.PlaybookStep,
) error {
	if _, err := db.Exec(ctx, `DELETE FROM playbook_steps WHERE playbook_id = $1::uuid`, playbookID); err != nil {
		return err
	}
	for _, step := range steps {
		if _, err := db.Exec(ctx, `
			INSERT INTO playbook_steps (playbook_id, position, title, brief, assignee_kind, assignee_id)
			VALUES ($1::uuid, $2, $3, $4, $5, $6::uuid)
		`, playbookID, step.Position, step.Title, step.Brief, step.AssigneeKind, step.AssigneeID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) SoftDeletePlaybook(ctx context.Context, db DB, workspaceID, playbookID string) (bool, error) {
	tag, err := db.Exec(ctx, `
		UPDATE playbooks
		SET deleted_at = now(), updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND deleted_at IS NULL
	`, playbookID, workspaceID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}
