package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"hotpotato/api/internal/domain"
)

type RunContext struct {
	RunID         string
	WorkspaceID   string
	IssueID       string
	TurnID        string
	AgentID       string
	RuntimeID     *string
	RuntimeName   string
	AgentName     string
	TurnTitle     string
	TurnBrief     string
	Attempt       int
	MaxAttempts   int
	HasNext       bool
	KnowledgeNote string
	SkillsNote    string
}

func (s *Store) ClaimRun(ctx context.Context) (*RunContext, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var rc RunContext
	err = tx.QueryRow(ctx, `
		SELECT r.id::text, r.workspace_id::text, r.issue_id::text, r.turn_id::text,
		       r.agent_id::text, a.name, t.title, t.brief, r.attempt, r.max_attempts,
		       r.knowledge_note, r.skills_note,
		       EXISTS (
		           SELECT 1 FROM turns later
		           WHERE later.issue_id = t.issue_id AND later.position > t.position
		       )
		FROM runs r
		JOIN agents a ON a.id = r.agent_id
		JOIN turns t ON t.id = r.turn_id
		WHERE r.status = 'queued'
		  AND r.available_at <= now()
		  AND r.runtime_id IS NULL
		  AND t.state IN ('ready', 'running', 'waiting')
		  AND t.holder_kind = 'agent'
		  AND t.holder_id = r.agent_id
		  AND a.enabled
		  AND a.deleted_at IS NULL
		  AND r.runtime_id IS NULL
		ORDER BY r.created_at ASC, r.id ASC
		FOR UPDATE OF r SKIP LOCKED
		LIMIT 1
	`).Scan(
		&rc.RunID, &rc.WorkspaceID, &rc.IssueID, &rc.TurnID,
		&rc.AgentID, &rc.AgentName, &rc.TurnTitle, &rc.TurnBrief,
		&rc.Attempt, &rc.MaxAttempts, &rc.KnowledgeNote, &rc.SkillsNote, &rc.HasNext,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE runs SET status = 'running', claimed_at = now(), heartbeat_at = now()
		WHERE id = $1::uuid
	`, rc.RunID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE turns
		SET state = 'running', waiting_reason = NULL, updated_at = now()
		WHERE id = $1::uuid AND state IN ('ready', 'waiting', 'running')
	`, rc.TurnID); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &rc, nil
}

func (s *Store) HeartbeatRun(ctx context.Context, runID string) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE runs SET heartbeat_at = now()
		WHERE id = $1::uuid AND status = 'running'
	`, runID)
	return err
}

func (s *Store) SucceedRun(ctx context.Context, db DB, runID string, output map[string]any) (bool, error) {
	body, err := json.Marshal(output)
	if err != nil {
		return false, err
	}
	tag, err := db.Exec(ctx, `
		UPDATE runs
		SET status = 'succeeded', output = $2::jsonb, finished_at = now(), heartbeat_at = now()
		WHERE id = $1::uuid AND status = 'running'
	`, runID, string(body))
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

type RunUsage struct {
	InputTokens     int64
	OutputTokens    int64
	CacheReadTokens int64
	CostUSD         float64
	ToolCalls       int
}

func (s *Store) SetRunUsage(ctx context.Context, db DB, runID string, usage RunUsage) error {
	_, err := db.Exec(ctx, `
		UPDATE runs
		SET input_tokens = $2, output_tokens = $3, cache_read_tokens = $4,
		    cost_usd = $5, tool_calls = $6
		WHERE id = $1::uuid
	`, runID, usage.InputTokens, usage.OutputTokens, usage.CacheReadTokens,
		usage.CostUSD, usage.ToolCalls)
	return err
}

func (s *Store) FailRun(
	ctx context.Context, db DB, runID, code, message string,
	failureClass, failureSubtype, failureExcerpt string,
) (bool, error) {
	tag, err := db.Exec(ctx, `
		UPDATE runs
		SET status = 'failed', error_code = $2, error_message = $3,
		    failure_class = $4, failure_subtype = $5, failure_excerpt = $6,
		    finished_at = now(), heartbeat_at = now()
		WHERE id = $1::uuid AND status = 'running'
	`, runID, code, message, failureClass, failureSubtype, failureExcerpt)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (s *Store) ReserveRunLogBytes(ctx context.Context, db DB, runID string, delta int, maxBytes int64) (bool, error) {
	var total int64
	err := db.QueryRow(ctx, `
		UPDATE runs
		SET log_bytes = log_bytes + $2
		WHERE id = $1::uuid AND log_bytes + $2 <= $3
		RETURNING log_bytes
	`, runID, delta, maxBytes).Scan(&total)
	if err != nil {
		if IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (s *Store) MarkRunLogTruncated(ctx context.Context, db DB, runID string) (bool, error) {
	tag, err := db.Exec(ctx, `
		UPDATE runs SET log_truncated = true
		WHERE id = $1::uuid AND log_truncated = false
	`, runID)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (s *Store) NextRunEventSeq(ctx context.Context, db DB, runID string) (int, error) {
	var seq int
	err := db.QueryRow(ctx, `
		SELECT COALESCE(MAX(seq), 0) + 1 FROM run_events WHERE run_id = $1::uuid
	`, runID).Scan(&seq)
	return seq, err
}

func (s *Store) DeleteOldRunEvents(ctx context.Context, cutoff time.Time, limit int) (int, error) {
	if limit <= 0 {
		limit = 5000
	}
	tag, err := s.Pool.Exec(ctx, `
		DELETE FROM run_events
		WHERE id IN (
			SELECT id FROM run_events WHERE created_at < $1 ORDER BY id LIMIT $2
		)
	`, cutoff, limit)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

func (s *Store) MarkRunCancelled(ctx context.Context, db DB, runID, code, message string) (bool, error) {
	tag, err := db.Exec(ctx, `
		UPDATE runs
		SET status = 'cancelled', error_code = $2, error_message = $3,
		    finished_at = now(), heartbeat_at = now()
		WHERE id = $1::uuid AND status = 'running'
	`, runID, code, message)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (s *Store) RequeueRun(ctx context.Context, runID string) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE runs
		SET status = 'queued', claimed_at = NULL, heartbeat_at = NULL
		WHERE id = $1::uuid AND status = 'running'
	`, runID)
	return err
}

func (s *Store) CreateRetryRun(ctx context.Context, db DB, rc *RunContext, availableAt time.Time) error {
	var knowledgeNote, skillsNote string
	var knowledgeRetrieval []byte
	if err := db.QueryRow(ctx, `
		SELECT knowledge_note, skills_note, knowledge_retrieval FROM runs WHERE id = $1::uuid
	`, rc.RunID).Scan(&knowledgeNote, &skillsNote, &knowledgeRetrieval); err != nil {
		return err
	}
	var runID string
	err := db.QueryRow(ctx, `
		INSERT INTO runs (
			workspace_id, issue_id, turn_id, agent_id, runtime_id,
			status, attempt, max_attempts, available_at, knowledge_note, skills_note, knowledge_retrieval
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5::uuid, 'queued', $6, $7, $8, $9, $10, $11::jsonb)
		RETURNING id::text
	`, rc.WorkspaceID, rc.IssueID, rc.TurnID, rc.AgentID, rc.RuntimeID,
		rc.Attempt+1, rc.MaxAttempts, availableAt, knowledgeNote, skillsNote, knowledgeRetrieval,
	).Scan(&runID)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		INSERT INTO run_citations (
			run_id, entry_id, chunk_id, label, score, semantic_score, keyword_score, rrf_score, cited
		)
		SELECT $1::uuid, entry_id, chunk_id, label, score, semantic_score, keyword_score, rrf_score, false
		FROM run_citations
		WHERE run_id = $2::uuid
		ON CONFLICT DO NOTHING
	`, runID, rc.RunID)
	return err
}

func (s *Store) TurnByIDForUpdateLoose(ctx context.Context, db DB, turnID string) (domain.Turn, error) {
	var turn domain.Turn
	err := db.QueryRow(ctx, `
		SELECT `+turnColumns+`
		FROM turns t
		WHERE t.id = $1::uuid
		FOR UPDATE
	`, turnID).Scan(
		&turn.ID, &turn.IssueID, &turn.Position, &turn.Title, &turn.Brief,
		&turn.HolderKind, &turn.HolderID, &turn.HolderLabelSnapshot, &turn.HolderColorSnapshot,
		&turn.State, &turn.WaitingReason, &turn.StartedAt, &turn.CompletedAt,
		&turn.CreatedAt, &turn.UpdatedAt,
	)
	return turn, err
}

func (s *Store) SetTurnReview(ctx context.Context, db DB, turnID string) error {
	_, err := db.Exec(ctx, `
		UPDATE turns
		SET state = 'review', waiting_reason = NULL, updated_at = now()
		WHERE id = $1::uuid AND state = 'running'
	`, turnID)
	return err
}

func (s *Store) SetTurnWaiting(ctx context.Context, db DB, turnID, reason string) error {
	_, err := db.Exec(ctx, `
		UPDATE turns
		SET state = 'waiting', waiting_reason = $2, updated_at = now()
		WHERE id = $1::uuid AND state = 'running'
	`, turnID, reason)
	return err
}

type StaleRun struct {
	RunContext
}

func (s *Store) StaleRuns(ctx context.Context, lease time.Duration) ([]StaleRun, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT r.id::text, r.workspace_id::text, r.issue_id::text, r.turn_id::text,
		       r.agent_id::text, COALESCE(a.name, ''), COALESCE(t.title, ''), COALESCE(t.brief, ''),
		       r.attempt, r.max_attempts
		FROM runs r
		LEFT JOIN agents a ON a.id = r.agent_id
		LEFT JOIN turns t ON t.id = r.turn_id
		WHERE r.status = 'running'
		  AND r.runtime_id IS NULL
		  AND COALESCE(r.heartbeat_at, r.claimed_at, r.created_at) < now() - $1::interval
		ORDER BY r.created_at ASC
		LIMIT 50
	`, lease.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	stale := []StaleRun{}
	for rows.Next() {
		var run StaleRun
		if err := rows.Scan(
			&run.RunID, &run.WorkspaceID, &run.IssueID, &run.TurnID,
			&run.AgentID, &run.AgentName, &run.TurnTitle, &run.TurnBrief,
			&run.Attempt, &run.MaxAttempts,
		); err != nil {
			return nil, err
		}
		stale = append(stale, run)
	}
	return stale, rows.Err()
}

func (s *Store) RunCancelRequested(ctx context.Context, runID string) bool {
	var requested bool
	err := s.Pool.QueryRow(ctx, `
		SELECT cancel_requested_at IS NOT NULL FROM runs WHERE id = $1::uuid
	`, runID).Scan(&requested)
	return err == nil && requested
}
