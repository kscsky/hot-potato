package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"hotpotato/api/internal/domain"
)

const agentSelectColumns = `
	a.id::text, a.workspace_id::text, a.name, a.color, a.initials, a.instructions,
	a.enabled, a.runtime_id::text, COALESCE(a.created_by::text, ''),
	COALESCE(a.owner_user_id::text, ''), a.adapter_id,
	a.model, a.turn_timeout_minutes, a.mention_enabled, a.max_concurrency,
	a.created_at, a.updated_at, a.deleted_at
`

const agentReturningColumns = `
	id::text, workspace_id::text, name, color, initials, instructions,
	enabled, runtime_id::text, COALESCE(created_by::text, ''),
	COALESCE(owner_user_id::text, ''), adapter_id,
	model, turn_timeout_minutes, mention_enabled, max_concurrency,
	created_at, updated_at, deleted_at
`

func scanAgent(row interface {
	Scan(dest ...any) error
}, agent *domain.Agent) error {
	return row.Scan(
		&agent.ID, &agent.WorkspaceID, &agent.Name, &agent.Color, &agent.Initials,
		&agent.Instructions, &agent.Enabled, &agent.RuntimeID, &agent.CreatedBy,
		&agent.OwnerUserID, &agent.AdapterID,
		&agent.Model, &agent.TurnTimeoutMinutes, &agent.MentionEnabled, &agent.MaxConcurrency,
		&agent.CreatedAt, &agent.UpdatedAt, &agent.DeletedAt,
	)
}

func (s *Store) CreateAgent(
	ctx context.Context,
	db DB,
	workspaceID, name, color, initials, instructions string,
	runtimeID *string,
	createdBy, ownerUserID, adapterID string,
) (domain.Agent, error) {
	var agent domain.Agent
	err := scanAgent(db.QueryRow(ctx, `
		INSERT INTO agents (workspace_id, name, color, initials, instructions, runtime_id, created_by, owner_user_id, adapter_id)
		VALUES ($1::uuid, $2, $3, $4, $5, $6::uuid, $7::uuid, $8::uuid, $9)
		RETURNING `+agentReturningColumns,
		workspaceID, name, color, initials, instructions, runtimeID, createdBy, ownerUserID, adapterID,
	), &agent)
	return agent, err
}

func (s *Store) ListAgents(ctx context.Context, db DB, workspaceID string) ([]domain.Agent, error) {
	rows, err := db.Query(ctx, `
		SELECT `+agentSelectColumns+`,
		       COALESCE(COUNT(DISTINCT t.issue_id), 0)::int AS usage_count
		FROM agents a
		LEFT JOIN turns t ON t.holder_kind = 'agent' AND t.holder_id = a.id
		WHERE a.workspace_id = $1::uuid AND a.deleted_at IS NULL
		GROUP BY a.id
		ORDER BY a.created_at ASC, a.id ASC
	`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	agents := []domain.Agent{}
	for rows.Next() {
		var agent domain.Agent
		if err := rows.Scan(
			&agent.ID, &agent.WorkspaceID, &agent.Name, &agent.Color, &agent.Initials,
			&agent.Instructions, &agent.Enabled, &agent.RuntimeID, &agent.CreatedBy,
			&agent.OwnerUserID, &agent.AdapterID,
			&agent.Model, &agent.TurnTimeoutMinutes, &agent.MentionEnabled, &agent.MaxConcurrency,
			&agent.CreatedAt, &agent.UpdatedAt, &agent.DeletedAt, &agent.UsageCount,
		); err != nil {
			return nil, err
		}
		agents = append(agents, agent)
	}
	return agents, rows.Err()
}

func (s *Store) AgentByID(ctx context.Context, db DB, workspaceID, agentID string) (domain.Agent, error) {
	var agent domain.Agent
	err := scanAgent(db.QueryRow(ctx, `
		SELECT `+agentSelectColumns+`
		FROM agents a
		WHERE a.id = $1::uuid AND a.workspace_id = $2::uuid AND a.deleted_at IS NULL
	`, agentID, workspaceID), &agent)
	return agent, err
}

// AgentAvailability reports whether an agent can hold a turn right now.
// It includes soft-deleted rows so the UI can explain why a turn stopped.
func (s *Store) AgentAvailability(ctx context.Context, db DB, workspaceID, agentID string) (exists, deleted, enabled bool, err error) {
	var deletedAt *time.Time
	err = db.QueryRow(ctx, `
		SELECT enabled, deleted_at
		FROM agents
		WHERE id = $1::uuid AND workspace_id = $2::uuid
	`, agentID, workspaceID).Scan(&enabled, &deletedAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			return false, false, false, nil
		}
		return false, false, false, err
	}
	return true, deletedAt != nil, enabled, nil
}

func (s *Store) AgentByIDForUpdate(ctx context.Context, db DB, workspaceID, agentID string) (domain.Agent, error) {
	var agent domain.Agent
	err := scanAgent(db.QueryRow(ctx, `
		SELECT `+agentSelectColumns+`
		FROM agents a
		WHERE a.id = $1::uuid AND a.workspace_id = $2::uuid AND a.deleted_at IS NULL
		FOR UPDATE
	`, agentID, workspaceID), &agent)
	return agent, err
}

func (s *Store) UpdateAgent(
	ctx context.Context,
	db DB,
	agentID, name, color, initials, instructions string,
	enabled bool,
	runtimeID *string,
	ownerUserID, adapterID, model string,
	turnTimeoutMinutes int,
	mentionEnabled bool,
	maxConcurrency int,
) (domain.Agent, error) {
	var agent domain.Agent
	err := scanAgent(db.QueryRow(ctx, `
		UPDATE agents
		SET name = $2, color = $3, initials = $4, instructions = $5,
		    enabled = $6, runtime_id = $7::uuid, owner_user_id = $8::uuid,
		    adapter_id = $9, model = $10, turn_timeout_minutes = $11,
		    mention_enabled = $12, max_concurrency = $13, updated_at = now()
		WHERE id = $1::uuid AND deleted_at IS NULL
		RETURNING `+agentReturningColumns,
		agentID, name, color, initials, instructions, enabled, runtimeID, ownerUserID, adapterID,
		model, turnTimeoutMinutes, mentionEnabled, maxConcurrency,
	), &agent)
	return agent, err
}

func (s *Store) SoftDeleteAgent(ctx context.Context, db DB, workspaceID, agentID string) (time.Time, error) {
	var deletedAt time.Time
	err := db.QueryRow(ctx, `
		UPDATE agents
		SET deleted_at = now(), enabled = false, updated_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND deleted_at IS NULL
		RETURNING deleted_at
	`, agentID, workspaceID).Scan(&deletedAt)
	return deletedAt, err
}

type HeldTurn struct {
	ID      string
	IssueID string
}

func (s *Store) StopTurnsForAgent(ctx context.Context, db DB, agentID, reason string) ([]HeldTurn, error) {
	rows, err := db.Query(ctx, `
		UPDATE turns
		SET state = 'waiting', waiting_reason = $2, updated_at = now()
		WHERE holder_kind = 'agent' AND holder_id = $1::uuid
		  AND state IN ('ready', 'running')
		RETURNING id::text, issue_id::text
	`, agentID, reason)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	turns := []HeldTurn{}
	for rows.Next() {
		var turn HeldTurn
		if err := rows.Scan(&turn.ID, &turn.IssueID); err != nil {
			return nil, err
		}
		turns = append(turns, turn)
	}
	return turns, rows.Err()
}

func (s *Store) CancelRunsForTurn(ctx context.Context, db DB, turnID string) error {
	_, err := db.Exec(ctx, `
		UPDATE runs
		SET status = 'cancelled', finished_at = now()
		WHERE turn_id = $1::uuid AND status IN ('queued', 'running')
	`, turnID)
	return err
}

func (s *Store) CreateQueuedRun(
	ctx context.Context,
	db DB,
	workspaceID, issueID, turnID, agentID string,
	runtimeID *string,
	attempt, maxAttempts int,
) error {
	if err := s.CheckRunQuota(ctx, db, workspaceID, agentID); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `
		INSERT INTO runs (workspace_id, issue_id, turn_id, agent_id, runtime_id, status, attempt, max_attempts)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::uuid, 'queued', $6, $7)
	`, workspaceID, issueID, turnID, agentID, runtimeID, attempt, maxAttempts)
	return err
}

type RunRetry struct {
	FromRunID *string        `json:"from_run_id,omitempty"`
	Mode      string         `json:"mode,omitempty"`
	Context   map[string]any `json:"context,omitempty"`
}

// SetTurnPendingRetry stores the retry context for a turn that is parked at a
// manual gate (needs_start / no_runtime) so a later start can still see why it
// is running again. A nil retry clears the pending state.
func (s *Store) SetTurnPendingRetry(ctx context.Context, db DB, turnID string, retry *RunRetry) error {
	if retry == nil {
		_, err := db.Exec(ctx, `UPDATE turns SET pending_retry = NULL WHERE id = $1::uuid`, turnID)
		return err
	}
	payload, err := json.Marshal(retry)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `UPDATE turns SET pending_retry = $2::jsonb WHERE id = $1::uuid`, turnID, string(payload))
	return err
}

// TurnPendingRetry returns the retry context parked on the turn, if any.
func (s *Store) TurnPendingRetry(ctx context.Context, db DB, turnID string) (RunRetry, bool, error) {
	var raw []byte
	err := db.QueryRow(ctx, `SELECT pending_retry FROM turns WHERE id = $1::uuid`, turnID).Scan(&raw)
	if err != nil {
		return RunRetry{}, false, err
	}
	if len(raw) == 0 {
		return RunRetry{}, false, nil
	}
	var retry RunRetry
	if err := json.Unmarshal(raw, &retry); err != nil {
		return RunRetry{}, false, nil
	}
	return retry, true, nil
}

func (s *Store) CreateInjectedRun(
	ctx context.Context,
	db DB,
	workspaceID, issueID, turnID, agentID string,
	runtimeID *string,
	attempt, maxAttempts int,
	knowledgeNote, skillsNote string,
	retry RunRetry,
) (string, error) {
	if err := s.CheckRunQuota(ctx, db, workspaceID, agentID); err != nil {
		return "", err
	}
	contextJSON, err := json.Marshal(retry.Context)
	if err != nil {
		contextJSON = []byte("{}")
	}
	var runID string
	err = db.QueryRow(ctx, `
		INSERT INTO runs (
			workspace_id, issue_id, turn_id, agent_id, runtime_id,
			status, attempt, max_attempts, knowledge_note, skills_note,
			resume_from_run_id, resume_mode, retry_context
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::uuid, 'queued', $6, $7, $8, $9,
		        $10::uuid, $11, $12::jsonb)
		RETURNING id::text
	`, workspaceID, issueID, turnID, agentID, runtimeID,
		attempt, maxAttempts, knowledgeNote, skillsNote,
		retry.FromRunID, retry.Mode, string(contextJSON)).Scan(&runID)
	return runID, err
}

type AgentRunSummary struct {
	ID         string
	IssueID    string
	IssueTitle string
	Status     string
	StartedAt  *time.Time
	FinishedAt *time.Time
	CreatedAt  time.Time
}

// AgentRecentRuns lists the latest runs for the agent activity feed.
func (s *Store) AgentRecentRuns(ctx context.Context, db DB, workspaceID, agentID string, limit int) ([]AgentRunSummary, error) {
	rows, err := db.Query(ctx, `
		SELECT r.id::text, r.issue_id::text, i.title, r.status,
		       r.started_at, r.finished_at, r.created_at
		FROM runs r
		JOIN issues i ON i.id = r.issue_id
		WHERE r.agent_id = $1::uuid AND r.workspace_id = $2::uuid
		ORDER BY r.created_at DESC
		LIMIT $3
	`, agentID, workspaceID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	runs := []AgentRunSummary{}
	for rows.Next() {
		var run AgentRunSummary
		if err := rows.Scan(
			&run.ID, &run.IssueID, &run.IssueTitle, &run.Status,
			&run.StartedAt, &run.FinishedAt, &run.CreatedAt,
		); err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
}

// AgentRunStats counts finished runs by outcome for the success-rate display.
func (s *Store) AgentRunStats(ctx context.Context, db DB, workspaceID, agentID string) (succeeded, failed int, err error) {
	err = db.QueryRow(ctx, `
		SELECT COUNT(*) FILTER (WHERE status = 'succeeded')::int,
		       COUNT(*) FILTER (WHERE status = 'failed')::int
		FROM runs
		WHERE agent_id = $1::uuid AND workspace_id = $2::uuid
		  AND status IN ('succeeded', 'failed')
	`, agentID, workspaceID).Scan(&succeeded, &failed)
	return succeeded, failed, err
}

type AgentExecution struct {
	ID              string
	WorkspaceID     string
	RuntimeID       *string
	RuntimeName     string
	Enabled         bool
	Deleted         bool
	RuntimeExists   bool
	RuntimeRevoked  bool
	RuntimeOnline   bool
	AdapterID       string
	RuntimeAdapters []string
}

// AgentExecution resolves everything the state machine needs to decide whether
// an agent can start or must wait for a runtime.
func (s *Store) AgentExecution(ctx context.Context, db DB, workspaceID, agentID string) (AgentExecution, error) {
	var info AgentExecution
	err := db.QueryRow(ctx, `
		SELECT a.id::text, a.workspace_id::text, a.runtime_id::text,
		       COALESCE(r.name, ''), a.enabled, a.deleted_at IS NOT NULL,
		       (r.id IS NOT NULL),
		       COALESCE(r.revoked_at IS NOT NULL, false),
		       COALESCE(
		           r.status = 'online' AND r.revoked_at IS NULL AND r.last_seen_at > now() - interval '30 seconds',
		           false
		       ),
		       a.adapter_id, COALESCE(r.adapters, '{}')
		FROM agents a
		LEFT JOIN runtimes r ON r.id = a.runtime_id
		WHERE a.id = $1::uuid AND a.workspace_id = $2::uuid
	`, agentID, workspaceID).Scan(
		&info.ID, &info.WorkspaceID, &info.RuntimeID, &info.RuntimeName,
		&info.Enabled, &info.Deleted, &info.RuntimeExists,
		&info.RuntimeRevoked, &info.RuntimeOnline,
		&info.AdapterID, &info.RuntimeAdapters,
	)
	return info, err
}
