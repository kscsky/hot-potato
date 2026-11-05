package store

import (
	"context"
	"time"

	"hotpotato/api/internal/domain"
)

const autopilotColumns = `
	a.id::text, a.workspace_id::text, a.playbook_id::text, COALESCE(p.name, ''),
	a.name, a.cron, a.timezone, a.enabled, a.next_run_at, a.last_run_at,
	a.last_result, COALESCE(a.created_by::text, ''), a.created_at, a.updated_at
`

func scanAutopilot(row interface{ Scan(...any) error }) (domain.Autopilot, error) {
	var autopilot domain.Autopilot
	var createdBy string
	err := row.Scan(
		&autopilot.ID, &autopilot.WorkspaceID, &autopilot.PlaybookID, &autopilot.PlaybookName,
		&autopilot.Name, &autopilot.Cron, &autopilot.Timezone, &autopilot.Enabled,
		&autopilot.NextRunAt, &autopilot.LastRunAt, &autopilot.LastResult,
		&createdBy, &autopilot.CreatedAt, &autopilot.UpdatedAt,
	)
	if err != nil {
		return domain.Autopilot{}, err
	}
	if createdBy != "" {
		autopilot.CreatedBy = &createdBy
	}
	return autopilot, nil
}

func (s *Store) CreateAutopilot(
	ctx context.Context, db DB,
	workspaceID, playbookID, name, cron, timezone string,
	enabled bool, nextRunAt *time.Time, createdBy string,
) (domain.Autopilot, error) {
	var id string
	err := db.QueryRow(ctx, `
		INSERT INTO autopilots (
			workspace_id, playbook_id, name, cron, timezone, enabled, next_run_at, created_by
		)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8::uuid)
		RETURNING id::text
	`, workspaceID, playbookID, name, cron, timezone, enabled, nextRunAt, createdBy).Scan(&id)
	if err != nil {
		return domain.Autopilot{}, err
	}
	return s.AutopilotByID(ctx, db, workspaceID, id)
}

func (s *Store) ListAutopilots(ctx context.Context, db DB, workspaceID string) ([]domain.Autopilot, error) {
	rows, err := db.Query(ctx, `
		SELECT `+autopilotColumns+`
		FROM autopilots a
		LEFT JOIN playbooks p ON p.id = a.playbook_id
		WHERE a.workspace_id = $1::uuid
		ORDER BY a.created_at ASC
	`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	autopilots := []domain.Autopilot{}
	for rows.Next() {
		autopilot, err := scanAutopilot(rows)
		if err != nil {
			return nil, err
		}
		autopilots = append(autopilots, autopilot)
	}
	return autopilots, rows.Err()
}

func (s *Store) AutopilotByID(
	ctx context.Context, db DB, workspaceID, autopilotID string,
) (domain.Autopilot, error) {
	return scanAutopilot(db.QueryRow(ctx, `
		SELECT `+autopilotColumns+`
		FROM autopilots a
		LEFT JOIN playbooks p ON p.id = a.playbook_id
		WHERE a.id = $1::uuid AND a.workspace_id = $2::uuid
	`, autopilotID, workspaceID))
}

func (s *Store) UpdateAutopilot(
	ctx context.Context, db DB,
	workspaceID, autopilotID, playbookID, name, cron, timezone string,
	enabled bool, nextRunAt *time.Time,
) (domain.Autopilot, error) {
	var id string
	err := db.QueryRow(ctx, `
		UPDATE autopilots
		SET playbook_id = $3::uuid, name = $4, cron = $5, timezone = $6,
		    enabled = $7, next_run_at = $8, updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid
		RETURNING id::text
	`, autopilotID, workspaceID, playbookID, name, cron, timezone, enabled, nextRunAt).Scan(&id)
	if err != nil {
		return domain.Autopilot{}, err
	}
	return s.AutopilotByID(ctx, db, workspaceID, id)
}

func (s *Store) DeleteAutopilot(ctx context.Context, db DB, workspaceID, autopilotID string) (bool, error) {
	tag, err := db.Exec(ctx, `
		DELETE FROM autopilots WHERE id = $1::uuid AND workspace_id = $2::uuid
	`, autopilotID, workspaceID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) DueAutopilotsForUpdate(
	ctx context.Context, db DB, now time.Time, limit int,
) ([]domain.Autopilot, error) {
	rows, err := db.Query(ctx, `
		SELECT `+autopilotColumns+`
		FROM autopilots a
		LEFT JOIN playbooks p ON p.id = a.playbook_id
		WHERE a.enabled AND a.next_run_at IS NOT NULL AND a.next_run_at <= $1
		ORDER BY a.next_run_at ASC
		FOR UPDATE OF a SKIP LOCKED
		LIMIT $2
	`, now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	autopilots := []domain.Autopilot{}
	for rows.Next() {
		autopilot, err := scanAutopilot(rows)
		if err != nil {
			return nil, err
		}
		autopilots = append(autopilots, autopilot)
	}
	return autopilots, rows.Err()
}

func (s *Store) MarkAutopilotRan(
	ctx context.Context, db DB, autopilotID string, lastRunAt time.Time, nextRunAt *time.Time,
) error {
	_, err := db.Exec(ctx, `
		UPDATE autopilots
		SET last_run_at = $2, next_run_at = $3, updated_at = now()
		WHERE id = $1::uuid
	`, autopilotID, lastRunAt, nextRunAt)
	return err
}

func (s *Store) SetAutopilotResult(ctx context.Context, db DB, autopilotID, result string) error {
	_, err := db.Exec(ctx, `
		UPDATE autopilots SET last_result = $2, updated_at = now()
		WHERE id = $1::uuid
	`, autopilotID, result)
	return err
}
