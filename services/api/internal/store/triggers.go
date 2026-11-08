package store

import (
	"context"

	"hotpotato/api/internal/domain"
)

const triggerColumns = `
	t.id::text, t.workspace_id::text, t.issue_id::text, t.agent_id::text,
	COALESCE(a.name, ''), t.name, t.secret, t.token_prefix,
	t.prompt_template, t.enabled, t.created_by::text, t.created_at, t.revoked_at
`

const triggerJoins = `
	FROM trigger_endpoints t
	LEFT JOIN agents a ON a.id = t.agent_id
`

func scanTrigger(row interface {
	Scan(dest ...any) error
}, endpoint *domain.TriggerEndpoint) error {
	var createdBy string
	if err := row.Scan(
		&endpoint.ID, &endpoint.WorkspaceID, &endpoint.IssueID, &endpoint.AgentID,
		&endpoint.AgentName, &endpoint.Name, &endpoint.Secret, &endpoint.TokenPrefix,
		&endpoint.PromptTemplate, &endpoint.Enabled, &createdBy,
		&endpoint.CreatedAt, &endpoint.RevokedAt,
	); err != nil {
		return err
	}
	if createdBy != "" {
		endpoint.CreatedBy = &createdBy
	}
	return nil
}

func (s *Store) CreateTriggerEndpoint(
	ctx context.Context, db DB,
	workspaceID, issueID, agentID, name, secret, tokenPrefix, promptTemplate string,
	createdBy string,
) (domain.TriggerEndpoint, error) {
	var id string
	err := db.QueryRow(ctx, `
		INSERT INTO trigger_endpoints (
			workspace_id, issue_id, agent_id, name, secret, token_prefix, prompt_template, created_by
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8::uuid)
		RETURNING id::text
	`, workspaceID, issueID, agentID, name, secret, tokenPrefix, promptTemplate, createdBy).Scan(&id)
	if err != nil {
		return domain.TriggerEndpoint{}, err
	}
	return s.TriggerEndpointByID(ctx, db, workspaceID, id)
}

func (s *Store) TriggerEndpointByID(
	ctx context.Context, db DB, workspaceID, endpointID string,
) (domain.TriggerEndpoint, error) {
	var endpoint domain.TriggerEndpoint
	err := scanTrigger(db.QueryRow(ctx, `
		SELECT `+triggerColumns+triggerJoins+`
		WHERE t.id = $1::uuid AND t.workspace_id = $2::uuid
	`, endpointID, workspaceID), &endpoint)
	return endpoint, err
}

func (s *Store) TriggerEndpointForDelivery(
	ctx context.Context, db DB, endpointID string,
) (domain.TriggerEndpoint, error) {
	var endpoint domain.TriggerEndpoint
	err := scanTrigger(db.QueryRow(ctx, `
		SELECT `+triggerColumns+triggerJoins+`
		WHERE t.id = $1::uuid
	`, endpointID), &endpoint)
	return endpoint, err
}

func (s *Store) ListTriggerEndpoints(
	ctx context.Context, db DB, workspaceID string,
) ([]domain.TriggerEndpoint, error) {
	rows, err := db.Query(ctx, `
		SELECT `+triggerColumns+triggerJoins+`
		WHERE t.workspace_id = $1::uuid
		ORDER BY t.created_at DESC, t.id DESC
	`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.TriggerEndpoint{}
	for rows.Next() {
		var endpoint domain.TriggerEndpoint
		if err := scanTrigger(rows, &endpoint); err != nil {
			return nil, err
		}
		items = append(items, endpoint)
	}
	return items, rows.Err()
}

func (s *Store) UpdateTriggerEndpoint(
	ctx context.Context, db DB, workspaceID, endpointID, name, promptTemplate string, enabled bool,
) (domain.TriggerEndpoint, error) {
	var id string
	err := db.QueryRow(ctx, `
		UPDATE trigger_endpoints
		SET name = $3, prompt_template = $4, enabled = $5, updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND revoked_at IS NULL
		RETURNING id::text
	`, endpointID, workspaceID, name, promptTemplate, enabled).Scan(&id)
	if err != nil {
		return domain.TriggerEndpoint{}, err
	}
	return s.TriggerEndpointByID(ctx, db, workspaceID, id)
}

func (s *Store) RevokeTriggerEndpoint(
	ctx context.Context, db DB, workspaceID, endpointID string,
) error {
	_, err := db.Exec(ctx, `
		UPDATE trigger_endpoints
		SET enabled = false, revoked_at = now(), updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND revoked_at IS NULL
	`, endpointID, workspaceID)
	return err
}
