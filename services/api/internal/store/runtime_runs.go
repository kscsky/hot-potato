package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"hotpotato/api/internal/domain"
)

var (
	ErrStaleLease   = errors.New("stale lease")
	ErrLeaseExpired = errors.New("lease expired")
)

type DaemonRunContext struct {
	RunContext
	IssueTitle           string
	IssueDescription     string
	TurnPosition         int
	AgentInstructions    string
	AgentAdapterID       string
	AgentModel           string
	AgentTimeoutMinutes  int
	RuntimeName          string
	LeaseID              string
	LeaseExpiresAt       time.Time
	RepositoryID         *string
	RepositoryName       string
	RepositoryKind       string
	RepositoryMode       string
	RepositoryBaseBranch string
	RepositoryBranch     string
	RepositoryBaseline   string
	ResumeFromRunID      *string
	ResumeMode           string
	RetryContext         map[string]any
}

func (s *Store) ClaimDaemonRun(
	ctx context.Context,
	db DB,
	runtimeID string,
	lease time.Duration,
) (*DaemonRunContext, error) {
	var rc DaemonRunContext
	var resumeFromRunID string
	var retryContext []byte
	err := db.QueryRow(ctx, `
		SELECT r.id::text, r.workspace_id::text, r.issue_id::text, r.turn_id::text,
		       r.agent_id::text, r.runtime_id::text, rt.name, a.name, t.title, t.brief,
		       r.attempt, r.max_attempts, r.knowledge_note, r.skills_note,
		       EXISTS (
		           SELECT 1 FROM turns later
		           WHERE later.issue_id = t.issue_id AND later.position > t.position
		       ),
		       i.title, i.description, t.position, a.instructions, a.adapter_id,
		       a.model, a.turn_timeout_minutes,
		       repo.id::text, COALESCE(repo.name, ''), COALESCE(repo.kind, 'git'), COALESCE(repo.execution_mode, ''),
		       COALESCE(repo.default_branch, ''), COALESCE(i.repository_branch, ''),
		       COALESCE(i.repository_baseline, ''),
		       COALESCE(r.resume_from_run_id::text, ''), r.resume_mode, r.retry_context
		FROM runs r
		JOIN agents a ON a.id = r.agent_id
		JOIN turns t ON t.id = r.turn_id
		JOIN issues i ON i.id = r.issue_id
		JOIN runtimes rt ON rt.id = r.runtime_id
		LEFT JOIN repositories repo ON repo.id = i.repository_id
		WHERE r.status = 'queued'
		  AND r.runtime_id = $1::uuid
		  AND r.available_at <= now()
		  AND a.enabled
		  AND a.deleted_at IS NULL
		  AND t.state IN ('ready', 'running')
		  AND t.holder_kind = 'agent'
		  AND t.holder_id = a.id
		  AND rt.revoked_at IS NULL
		  AND rt.status = 'online'
		  AND rt.last_seen_at > now() - interval '30 seconds'
		ORDER BY r.created_at ASC, r.id ASC
		FOR UPDATE OF r SKIP LOCKED
		LIMIT 1
	`, runtimeID).Scan(
		&rc.RunID, &rc.WorkspaceID, &rc.IssueID, &rc.TurnID,
		&rc.AgentID, &rc.RuntimeID, &rc.RuntimeName, &rc.AgentName,
		&rc.TurnTitle, &rc.TurnBrief, &rc.Attempt, &rc.MaxAttempts, &rc.KnowledgeNote,
		&rc.SkillsNote, &rc.HasNext, &rc.IssueTitle, &rc.IssueDescription, &rc.TurnPosition,
		&rc.AgentInstructions, &rc.AgentAdapterID,
		&rc.AgentModel, &rc.AgentTimeoutMinutes,
		&rc.RepositoryID, &rc.RepositoryName, &rc.RepositoryKind, &rc.RepositoryMode,
		&rc.RepositoryBaseBranch, &rc.RepositoryBranch, &rc.RepositoryBaseline,
		&resumeFromRunID, &rc.ResumeMode, &retryContext,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	if resumeFromRunID != "" {
		rc.ResumeFromRunID = &resumeFromRunID
	}
	rc.RetryContext = map[string]any{}
	if len(retryContext) > 0 {
		_ = json.Unmarshal(retryContext, &rc.RetryContext)
	}

	if err := db.QueryRow(ctx, `
		UPDATE runs
		SET status = 'running', lease_id = gen_random_uuid(),
		    lease_expires_at = now() + $2::interval,
		    claimed_at = now(), heartbeat_at = now(),
		    started_at = COALESCE(started_at, now())
		WHERE id = $1::uuid
		RETURNING lease_id::text, lease_expires_at
	`, rc.RunID, lease.String()).Scan(&rc.LeaseID, &rc.LeaseExpiresAt); err != nil {
		return nil, err
	}
	if _, err := db.Exec(ctx, `
		UPDATE turns
		SET state = 'running', waiting_reason = NULL, updated_at = now()
		WHERE id = $1::uuid AND state IN ('ready', 'waiting', 'running')
	`, rc.TurnID); err != nil {
		return nil, err
	}
	return &rc, nil
}

const runColumns = `
	r.id::text, r.workspace_id::text, r.issue_id::text, r.turn_id::text, r.agent_id::text,
	r.runtime_id::text, COALESCE(rt.name, ''), r.status, r.attempt, r.max_attempts,
	r.output, r.error_code, r.error_message, r.available_at, r.claimed_at, r.heartbeat_at,
	r.started_at, r.finished_at, r.cancel_requested_at, r.lease_id::text, r.lease_expires_at,
	r.sandbox_kind, r.sandbox_ref,
	r.failure_class, r.failure_subtype, r.failure_excerpt,
	r.input_tokens, r.output_tokens, r.cache_read_tokens,
	r.cost_usd::double precision, r.tool_calls,
	COALESCE(r.repository_id::text, ''), r.repository_branch,
	r.repository_baseline, r.repository_head,
	COALESCE(r.resume_from_run_id::text, ''), r.resume_mode, r.retry_context,
	r.created_at
`

func scanRun(row interface{ Scan(dest ...any) error }, run *domain.Run) error {
	var repositoryID, resumeFromRunID string
	var retryContext []byte
	err := row.Scan(
		&run.ID, &run.WorkspaceID, &run.IssueID, &run.TurnID, &run.AgentID,
		&run.RuntimeID, &run.RuntimeName, &run.Status, &run.Attempt, &run.MaxAttempts,
		&run.Output, &run.ErrorCode, &run.ErrorMessage, &run.AvailableAt, &run.ClaimedAt,
		&run.HeartbeatAt, &run.StartedAt, &run.FinishedAt, &run.CancelRequestedAt,
		&run.LeaseID, &run.LeaseExpiresAt, &run.SandboxKind, &run.SandboxRef,
		&run.FailureClass, &run.FailureSubtype, &run.FailureExcerpt,
		&run.InputTokens, &run.OutputTokens, &run.CacheReadTokens,
		&run.CostUSD, &run.ToolCalls,
		&repositoryID, &run.RepositoryBranch, &run.RepositoryBaseline,
		&run.RepositoryHead, &resumeFromRunID, &run.ResumeMode, &retryContext,
		&run.CreatedAt,
	)
	if err != nil {
		return err
	}
	if repositoryID != "" {
		run.RepositoryID = &repositoryID
	}
	if resumeFromRunID != "" {
		run.ResumeFromRunID = &resumeFromRunID
	}
	run.RetryContext = map[string]any{}
	if len(retryContext) > 0 {
		_ = json.Unmarshal(retryContext, &run.RetryContext)
	}
	return nil
}

func (s *Store) RunByID(ctx context.Context, db DB, workspaceID, runID string) (domain.Run, error) {
	var run domain.Run
	err := scanRun(db.QueryRow(ctx, `
		SELECT `+runColumns+`
		FROM runs r
		LEFT JOIN runtimes rt ON rt.id = r.runtime_id
		WHERE r.id = $1::uuid AND r.workspace_id = $2::uuid
	`, runID, workspaceID), &run)
	return run, err
}

func (s *Store) RunByIDForUpdate(ctx context.Context, db DB, workspaceID, runID string) (domain.Run, error) {
	var run domain.Run
	err := scanRun(db.QueryRow(ctx, `
		SELECT `+runColumns+`
		FROM runs r
		LEFT JOIN runtimes rt ON rt.id = r.runtime_id
		WHERE r.id = $1::uuid AND r.workspace_id = $2::uuid
		FOR UPDATE OF r
	`, runID, workspaceID), &run)
	return run, err
}

func (s *Store) LatestRunForIssue(ctx context.Context, db DB, issueID string) (domain.Run, error) {
	var run domain.Run
	err := scanRun(db.QueryRow(ctx, `
		SELECT `+runColumns+`
		FROM runs r
		LEFT JOIN runtimes rt ON rt.id = r.runtime_id
		WHERE r.issue_id = $1::uuid
		ORDER BY r.created_at DESC, r.id DESC
		LIMIT 1
	`, issueID), &run)
	return run, err
}

func (s *Store) RunsForIssue(ctx context.Context, db DB, issueID string, limit int) ([]domain.Run, error) {
	rows, err := db.Query(ctx, `
		SELECT `+runColumns+`
		FROM runs r
		LEFT JOIN runtimes rt ON rt.id = r.runtime_id
		WHERE r.issue_id = $1::uuid
		ORDER BY r.created_at DESC, r.id DESC
		LIMIT $2
	`, issueID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	runs := []domain.Run{}
	for rows.Next() {
		var run domain.Run
		if err := scanRun(rows, &run); err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
}

func (s *Store) ExtendRunLease(
	ctx context.Context,
	db DB,
	runtimeID, runID, leaseID string,
	lease time.Duration,
) (cancelRequested bool, expiresAt time.Time, err error) {
	err = db.QueryRow(ctx, `
		UPDATE runs
		SET lease_expires_at = now() + $4::interval, heartbeat_at = now()
		WHERE id = $1::uuid AND runtime_id = $2::uuid
		  AND status = 'running' AND lease_id = $3::uuid
		RETURNING cancel_requested_at IS NOT NULL, lease_expires_at
	`, runID, runtimeID, leaseID, lease.String()).Scan(&cancelRequested, &expiresAt)
	if err == pgx.ErrNoRows {
		return false, time.Time{}, ErrStaleLease
	}
	return cancelRequested, expiresAt, err
}

func (s *Store) InsertRunEvents(ctx context.Context, db DB, runID string, events []domain.RunEvent) (int, error) {
	accepted := 0
	for _, event := range events {
		payload := event.Payload
		if payload == nil {
			payload = map[string]any{}
		}
		body, err := json.Marshal(payload)
		if err != nil {
			return accepted, err
		}
		tag, err := db.Exec(ctx, `
			INSERT INTO run_events (run_id, seq, kind, content, payload)
			VALUES ($1::uuid, $2, $3, $4, $5::jsonb)
			ON CONFLICT (run_id, seq) DO NOTHING
		`, runID, event.Seq, event.Kind, event.Content, string(body))
		if err != nil {
			return accepted, err
		}
		accepted += int(tag.RowsAffected())
	}
	return accepted, nil
}

func (s *Store) RunEventsAfter(ctx context.Context, db DB, runID string, after int64, limit int) ([]domain.RunEvent, error) {
	rows, err := db.Query(ctx, `
		SELECT id, run_id::text, seq, kind, content, payload, created_at
		FROM run_events
		WHERE run_id = $1::uuid AND seq > $2
		ORDER BY seq ASC
		LIMIT $3
	`, runID, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := []domain.RunEvent{}
	for rows.Next() {
		var event domain.RunEvent
		if err := rows.Scan(
			&event.ID, &event.RunID, &event.Seq, &event.Kind,
			&event.Content, &event.Payload, &event.CreatedAt,
		); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func (s *Store) RequestRunCancel(ctx context.Context, db DB, runID, workspaceID string) (bool, error) {
	tag, err := db.Exec(ctx, `
		UPDATE runs
		SET cancel_requested_at = now()
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND status IN ('queued', 'running')
	`, runID, workspaceID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (s *Store) SetWaitingTurnReason(ctx context.Context, db DB, turnID, reason string) error {
	_, err := db.Exec(ctx, `
		UPDATE turns
		SET waiting_reason = $2, updated_at = now()
		WHERE id = $1::uuid AND state = 'waiting'
	`, turnID, reason)
	return err
}

func (s *Store) MaxAttemptForTurn(ctx context.Context, db DB, turnID string) (int, error) {
	var attempt int
	err := db.QueryRow(ctx, `
		SELECT COALESCE(MAX(attempt), 0) FROM runs WHERE turn_id = $1::uuid
	`, turnID).Scan(&attempt)
	return attempt, err
}

func (s *Store) CancelQueuedRun(ctx context.Context, db DB, runID string) error {
	_, err := db.Exec(ctx, `
		UPDATE runs
		SET status = 'cancelled', finished_at = now()
		WHERE id = $1::uuid AND status = 'queued'
	`, runID)
	return err
}

func (s *Store) StopTurnsForRuntime(ctx context.Context, db DB, runtimeID, reason string) ([]HeldTurn, error) {
	rows, err := db.Query(ctx, `
		UPDATE turns
		SET state = 'waiting', waiting_reason = $2, updated_at = now()
		WHERE holder_kind = 'agent'
		  AND holder_id IN (SELECT id FROM agents WHERE runtime_id = $1::uuid)
		  AND state IN ('ready', 'running')
		RETURNING id::text, issue_id::text
	`, runtimeID, reason)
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

func (s *Store) CancelActiveRunsForRuntime(ctx context.Context, db DB, runtimeID string) error {
	_, err := db.Exec(ctx, `
		UPDATE runs
		SET status = 'cancelled', finished_at = now()
		WHERE runtime_id = $1::uuid AND status IN ('queued', 'running')
	`, runtimeID)
	return err
}

type RuntimeTurn struct {
	TurnID      string
	IssueID     string
	WorkspaceID string
	Position    int
	Title       string
	AgentID     string
	AdapterID   string
	AutoStart   bool
}

func (s *Store) WaitingTurnsForRuntime(ctx context.Context, db DB, runtimeID string) ([]RuntimeTurn, error) {
	rows, err := db.Query(ctx, `
		SELECT t.id::text, t.issue_id::text, i.workspace_id::text, t.position, t.title,
		       t.holder_id::text, a.adapter_id, i.auto_start
		FROM turns t
		JOIN agents a ON a.id = t.holder_id
		JOIN issues i ON i.id = t.issue_id
		WHERE t.state = 'waiting'
		  AND (
		      t.waiting_reason = 'runtime_offline'
		      OR (
		          t.waiting_reason = 'adapter_unavailable'
		          AND (
		              a.adapter_id = ANY(COALESCE(
		                  (SELECT r.adapters FROM runtimes r WHERE r.id = $1::uuid), '{}'
		              ))
		              OR (
		                  a.adapter_id = 'claude'
		                  AND COALESCE((
		                      SELECT cardinality(r.adapters) FROM runtimes r WHERE r.id = $1::uuid
		                  ), 0) = 0
		              )
		          )
		      )
		  )
		  AND a.runtime_id = $1::uuid
		  AND a.enabled
		  AND a.deleted_at IS NULL
		FOR UPDATE OF t SKIP LOCKED
	`, runtimeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	turns := []RuntimeTurn{}
	for rows.Next() {
		var turn RuntimeTurn
		if err := rows.Scan(
			&turn.TurnID, &turn.IssueID, &turn.WorkspaceID,
			&turn.Position, &turn.Title, &turn.AgentID, &turn.AdapterID,
			&turn.AutoStart,
		); err != nil {
			return nil, err
		}
		turns = append(turns, turn)
	}
	return turns, rows.Err()
}

func (s *Store) LatestAcceptedHandoffBeforePosition(
	ctx context.Context,
	db DB,
	issueID string,
	position int,
) (*domain.Handoff, error) {
	var handoff domain.Handoff
	err := scanHandoff(db.QueryRow(ctx, `
		SELECT h.id::text, h.turn_id::text, h.author_kind, h.author_id::text, h.summary,
		       h.next_brief, h.open_questions, h.contract, h.accepted_at, h.accepted_by::text,
		       h.code_accepted_at, h.code_accepted_by::text,
		       COALESCE(h.returned_reason, ''), h.returned_at, h.returned_by::text, h.created_at
		FROM handoffs h
		JOIN turns t ON t.id = h.turn_id
		WHERE t.issue_id = $1::uuid AND t.position < $2 AND h.accepted_at IS NOT NULL
		ORDER BY t.position DESC, h.created_at DESC
		LIMIT 1
	`, issueID, position), &handoff)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &handoff, nil
}

// LatestFinishedRunForTurn returns the most recent finished run of a turn so
// return/retry can reuse its workspace and surface what happened.
func (s *Store) LatestFinishedRunForTurn(
	ctx context.Context, db DB, turnID string,
) (domain.Run, error) {
	var run domain.Run
	err := scanRun(db.QueryRow(ctx, `
		SELECT `+runColumns+`
		FROM runs r
		LEFT JOIN runtimes rt ON rt.id = r.runtime_id
		WHERE r.turn_id = $1::uuid AND r.status IN ('succeeded', 'failed', 'cancelled')
		ORDER BY r.created_at DESC, r.id DESC
		LIMIT 1
	`, turnID), &run)
	return run, err
}

// LatestSucceededRunIDForTurn 返回这一棒最近一次成功运行的 id，供接力时定位
// 上一棒的运行目录（交付物全文注入用）。没有成功运行时返回空串。
func (s *Store) LatestSucceededRunIDForTurn(
	ctx context.Context, db DB, turnID string,
) (string, error) {
	var runID string
	err := db.QueryRow(ctx, `
		SELECT id::text FROM runs
		WHERE turn_id = $1::uuid AND status = 'succeeded'
		ORDER BY created_at DESC, id DESC
		LIMIT 1
	`, turnID).Scan(&runID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return "", nil
		}
		return "", err
	}
	return runID, nil
}

func (s *Store) SetRunRepositoryMetadata(
	ctx context.Context, db DB, runID, branch, baseline, head string,
) error {
	_, err := db.Exec(ctx, `
		UPDATE runs
		SET repository_branch = $2, repository_baseline = $3, repository_head = $4
		WHERE id = $1::uuid
	`, runID, branch, baseline, head)
	return err
}

func (s *Store) SetIssueRepositoryBaselineIfEmpty(
	ctx context.Context, db DB, issueID, baseline string,
) error {
	_, err := db.Exec(ctx, `
		UPDATE issues SET repository_baseline = $2
		WHERE id = $1::uuid AND repository_id IS NOT NULL
		  AND (repository_baseline IS NULL OR repository_baseline = '')
	`, issueID, baseline)
	return err
}

func (s *Store) SetRunSandbox(ctx context.Context, db DB, runID, kind, ref string) error {
	_, err := db.Exec(ctx, `
		UPDATE runs SET sandbox_kind = $2, sandbox_ref = $3 WHERE id = $1::uuid
	`, runID, kind, ref)
	return err
}

func (s *Store) ExpiredLeaseRuns(ctx context.Context) ([]domain.Run, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT `+runColumns+`
		FROM runs r
		LEFT JOIN runtimes rt ON rt.id = r.runtime_id
		WHERE r.status = 'running'
		  AND r.runtime_id IS NOT NULL
		  AND r.lease_expires_at IS NOT NULL
		  AND r.lease_expires_at < now()
		ORDER BY r.lease_expires_at ASC
		LIMIT 50
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	runs := []domain.Run{}
	for rows.Next() {
		var run domain.Run
		if err := scanRun(rows, &run); err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
}
