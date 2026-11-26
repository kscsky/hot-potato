package store

import (
	"context"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"hotpotato/api/internal/domain"
)

const invocationColumns = `
	inv.id::text, inv.workspace_id::text, inv.issue_id::text, inv.agent_id::text,
	COALESCE(a.name, ''), inv.source, inv.source_ref,
	COALESCE(inv.trigger_endpoint_id::text, ''), COALESCE(inv.channel_connection_id::text, ''),
	inv.reply_ref, inv.prompt, inv.status, COALESCE(inv.runtime_id::text, ''),
	COALESCE(inv.lease_id::text, ''), inv.lease_expires_at, inv.cancel_requested_at,
	COALESCE(inv.result_comment_id::text, ''), COALESCE(inv.error_code, ''),
	COALESCE(inv.error_message, ''), COALESCE(inv.created_by::text, ''),
	inv.created_at, inv.finished_at,
	inv.intent, inv.promotion_status, COALESCE(inv.promotion_error, ''),
	COALESCE(inv.promoted_by::text, ''),
	COALESCE(inv.promoted_turn_id::text, ''), COALESCE(inv.promoted_issue_id::text, ''),
	COALESCE(inv.promotion_playbook_id::text, ''),
	COALESCE(inv.promotion_project_id::text, ''),
	COALESCE(inv.result, 'null'::jsonb),
	inv.input_tokens, inv.output_tokens, inv.cache_read_tokens,
	inv.cost_usd::double precision, inv.tool_calls, inv.usage_reported
`

const invocationJoins = `
	FROM agent_invocations inv
	LEFT JOIN agents a ON a.id = inv.agent_id
`

func scanInvocation(row interface {
	Scan(dest ...any) error
}, invocation *domain.Invocation) error {
	var triggerID, channelID, runtimeID, leaseID, resultCommentID, createdBy string
	var promotedBy, promotedTurnID, promotedIssueID string
	var promotionPlaybookID, promotionProjectID string
	if err := row.Scan(
		&invocation.ID, &invocation.WorkspaceID, &invocation.IssueID, &invocation.AgentID,
		&invocation.AgentName, &invocation.Source, &invocation.SourceRef,
		&triggerID, &channelID, &invocation.ReplyRef, &invocation.Prompt,
		&invocation.Status, &runtimeID, &leaseID, &invocation.LeaseExpiresAt,
		&invocation.CancelRequestedAt, &resultCommentID, &invocation.ErrorCode,
		&invocation.ErrorMessage, &createdBy, &invocation.CreatedAt, &invocation.FinishedAt,
		&invocation.Intent, &invocation.PromotionStatus, &invocation.PromotionError,
		&promotedBy, &promotedTurnID, &promotedIssueID,
		&promotionPlaybookID, &promotionProjectID, &invocation.Result,
		&invocation.InputTokens, &invocation.OutputTokens, &invocation.CacheReadTokens,
		&invocation.CostUSD, &invocation.ToolCalls, &invocation.UsageReported,
	); err != nil {
		return err
	}
	if promotionPlaybookID != "" {
		invocation.PromotionPlaybookID = &promotionPlaybookID
	}
	if promotionProjectID != "" {
		invocation.PromotionProjectID = &promotionProjectID
	}
	if promotedBy != "" {
		invocation.PromotedBy = &promotedBy
	}
	if promotedTurnID != "" {
		invocation.PromotedTurnID = &promotedTurnID
	}
	if promotedIssueID != "" {
		invocation.PromotedIssueID = &promotedIssueID
	}
	if triggerID != "" {
		invocation.TriggerEndpointID = &triggerID
	}
	if channelID != "" {
		invocation.ChannelConnectionID = &channelID
	}
	if runtimeID != "" {
		invocation.RuntimeID = &runtimeID
	}
	if leaseID != "" {
		invocation.LeaseID = &leaseID
	}
	if resultCommentID != "" {
		invocation.ResultCommentID = &resultCommentID
	}
	if createdBy != "" {
		invocation.CreatedBy = &createdBy
	}
	return nil
}

type InvocationInput struct {
	WorkspaceID         string
	IssueID             string
	AgentID             string
	Source              string
	SourceRef           string
	TriggerEndpointID   *string
	ChannelConnectionID *string
	ReplyRef            string
	Prompt              string
	KnowledgeNote       string
	Intent              string
	PromotedTurnID      *string
	PromotionStatus     string
	RuntimeID           *string
	CreatedBy           *string
}

func (s *Store) CreateInvocation(
	ctx context.Context, db DB, input InvocationInput,
) (domain.Invocation, error) {
	if err := s.CheckRunQuota(ctx, db, input.WorkspaceID, input.AgentID); err != nil {
		return domain.Invocation{}, err
	}
	var invocationID string
	err := db.QueryRow(ctx, `
		INSERT INTO agent_invocations (
			workspace_id, issue_id, agent_id, source, source_ref,
			trigger_endpoint_id, channel_connection_id, reply_ref, prompt, knowledge_note, created_by,
			intent, promoted_turn_id, promotion_status, runtime_id
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6::uuid, $7::uuid, $8, $9, $10, $11::uuid,
		        $12, $13::uuid, $14, $15::uuid)
		RETURNING id::text
	`, input.WorkspaceID, input.IssueID, input.AgentID, input.Source, input.SourceRef,
		input.TriggerEndpointID, input.ChannelConnectionID, input.ReplyRef,
		input.Prompt, input.KnowledgeNote, input.CreatedBy, input.Intent, input.PromotedTurnID,
		input.PromotionStatus, input.RuntimeID,
	).Scan(&invocationID)
	if err != nil {
		return domain.Invocation{}, err
	}
	return s.InvocationByID(ctx, db, input.WorkspaceID, invocationID)
}

func (s *Store) InvocationByID(
	ctx context.Context, db DB, workspaceID, invocationID string,
) (domain.Invocation, error) {
	var invocation domain.Invocation
	err := scanInvocation(db.QueryRow(ctx, `
		SELECT `+invocationColumns+invocationJoins+`
		WHERE inv.id = $1::uuid AND inv.workspace_id = $2::uuid
	`, invocationID, workspaceID), &invocation)
	return invocation, err
}

func (s *Store) InvocationByIDForUpdate(
	ctx context.Context, db DB, workspaceID, invocationID string,
) (domain.Invocation, error) {
	var invocation domain.Invocation
	err := scanInvocation(db.QueryRow(ctx, `
		SELECT `+invocationColumns+invocationJoins+`
		WHERE inv.id = $1::uuid AND inv.workspace_id = $2::uuid
		FOR UPDATE OF inv
	`, invocationID, workspaceID), &invocation)
	return invocation, err
}

func (s *Store) InvocationBySource(
	ctx context.Context, db DB,
	agentID, issueID, source, sourceRef string,
) (domain.Invocation, error) {
	var invocation domain.Invocation
	err := scanInvocation(db.QueryRow(ctx, `
		SELECT `+invocationColumns+invocationJoins+`
		WHERE inv.agent_id = $1::uuid AND inv.issue_id = $2::uuid
		  AND inv.source = $3 AND inv.source_ref = $4
	`, agentID, issueID, source, sourceRef), &invocation)
	return invocation, err
}

type InvocationFilter struct {
	IssueID string
	AgentID string
	Status  string
	Limit   int
	Before  *IssueCursor
}

func (s *Store) ListInvocations(
	ctx context.Context, db DB, workspaceID string, filter InvocationFilter,
) ([]domain.Invocation, error) {
	query := `SELECT ` + invocationColumns + invocationJoins + `
		WHERE inv.workspace_id = $1::uuid`
	args := []any{workspaceID}
	next := 2
	if filter.IssueID != "" {
		query += ` AND inv.issue_id = $` + strconv.Itoa(next) + `::uuid`
		args = append(args, filter.IssueID)
		next++
	}
	if filter.AgentID != "" {
		query += ` AND inv.agent_id = $` + strconv.Itoa(next) + `::uuid`
		args = append(args, filter.AgentID)
		next++
	}
	if filter.Status != "" {
		query += ` AND inv.status = $` + strconv.Itoa(next)
		args = append(args, filter.Status)
		next++
	}
	if filter.Before != nil {
		query += ` AND (inv.created_at, inv.id) < ($` + strconv.Itoa(next) + `::timestamptz, $` + strconv.Itoa(next+1) + `::uuid)`
		args = append(args, filter.Before.CreatedAt, filter.Before.ID)
		next += 2
	}
	query += ` ORDER BY inv.created_at DESC, inv.id DESC LIMIT $` + strconv.Itoa(next)
	args = append(args, filter.Limit)

	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	invocations := []domain.Invocation{}
	for rows.Next() {
		var invocation domain.Invocation
		if err := scanInvocation(rows, &invocation); err != nil {
			return nil, err
		}
		invocations = append(invocations, invocation)
	}
	return invocations, rows.Err()
}

func (s *Store) CountRecentInvocations(
	ctx context.Context, db DB, agentID, issueID string, since time.Time,
) (int, error) {
	var count int
	err := db.QueryRow(ctx, `
		SELECT count(*)::int FROM agent_invocations
		WHERE agent_id = $1::uuid AND issue_id = $2::uuid
		  AND source = 'comment' AND created_at >= $3
	`, agentID, issueID, since).Scan(&count)
	return count, err
}

func (s *Store) RequestInvocationCancel(
	ctx context.Context, db DB, workspaceID, invocationID string,
) (domain.Invocation, error) {
	var id string
	err := db.QueryRow(ctx, `
		UPDATE agent_invocations
		SET status = CASE WHEN status = 'queued' THEN 'cancelled' ELSE status END,
		    finished_at = CASE WHEN status = 'queued' THEN now() ELSE finished_at END,
		    cancel_requested_at = CASE
		        WHEN status = 'running' THEN COALESCE(cancel_requested_at, now())
		        ELSE cancel_requested_at
		    END
		WHERE id = $1::uuid AND workspace_id = $2::uuid
		  AND status IN ('queued', 'running')
		RETURNING id::text
	`, invocationID, workspaceID).Scan(&id)
	if err != nil {
		return domain.Invocation{}, err
	}
	return s.InvocationByID(ctx, db, workspaceID, id)
}

func (s *Store) FinishInvocation(
	ctx context.Context, db DB,
	invocationID, status, errorCode, errorMessage string,
	resultCommentID *string,
) error {
	_, err := db.Exec(ctx, `
		UPDATE agent_invocations
		SET status = $2, error_code = NULLIF($3, ''), error_message = NULLIF($4, ''),
		    result_comment_id = $5::uuid, finished_at = now()
		WHERE id = $1::uuid AND status = 'running'
	`, invocationID, status, errorCode, errorMessage, resultCommentID)
	return err
}

func (s *Store) SaveInvocationResult(
	ctx context.Context, db DB, invocationID string, payload []byte,
) error {
	_, err := db.Exec(ctx, `
		UPDATE agent_invocations SET result = $2::jsonb WHERE id = $1::uuid
	`, invocationID, payload)
	return err
}

type InvocationUsage struct {
	InputTokens     int64
	OutputTokens    int64
	CacheReadTokens int64
	CostUSD         float64
	ToolCalls       int
}

func (u InvocationUsage) Reported() bool {
	return u.InputTokens != 0 || u.OutputTokens != 0 ||
		u.CacheReadTokens != 0 || u.CostUSD != 0 || u.ToolCalls != 0
}

func (s *Store) SetInvocationUsage(
	ctx context.Context, db DB, invocationID string, usage InvocationUsage,
) error {
	_, err := db.Exec(ctx, `
		UPDATE agent_invocations
		SET input_tokens = $2, output_tokens = $3, cache_read_tokens = $4,
		    cost_usd = $5, tool_calls = $6, usage_reported = $7
		WHERE id = $1::uuid
	`, invocationID, usage.InputTokens, usage.OutputTokens, usage.CacheReadTokens,
		usage.CostUSD, usage.ToolCalls, usage.Reported())
	return err
}

func (s *Store) SetInvocationIntent(
	ctx context.Context, db DB, workspaceID, invocationID, intent string,
	promotedTurnID, promotedBy, playbookID, projectID *string,
) error {
	_, err := db.Exec(ctx, `
		UPDATE agent_invocations
		SET intent = $3, promoted_turn_id = $4::uuid, promoted_by = $5::uuid,
		    promotion_playbook_id = $6::uuid, promotion_project_id = $7::uuid,
		    promotion_status = CASE WHEN $3 = 'answer' THEN 'none' ELSE 'pending' END,
		    promotion_error = NULL
		WHERE id = $1::uuid AND workspace_id = $2::uuid
	`, invocationID, workspaceID, intent, promotedTurnID, promotedBy, playbookID, projectID)
	return err
}

func (s *Store) SetInvocationPromotion(
	ctx context.Context, db DB, invocationID, status, promotionError string,
	promotedTurnID, promotedIssueID, promotedBy *string,
) error {
	_, err := db.Exec(ctx, `
		UPDATE agent_invocations
		SET promotion_status = $2, promotion_error = NULLIF($3, ''),
		    promoted_turn_id = COALESCE($4::uuid, promoted_turn_id),
		    promoted_issue_id = COALESCE($5::uuid, promoted_issue_id),
		    promoted_by = COALESCE($6::uuid, promoted_by)
		WHERE id = $1::uuid
	`, invocationID, status, promotionError, promotedTurnID, promotedIssueID, promotedBy)
	return err
}

type DaemonInvocationContext struct {
	InvocationID      string
	WorkspaceID       string
	IssueID           string
	IssueTitle        string
	IssueDescription  string
	AgentID           string
	AgentName         string
	AgentInstructions string
	AdapterID         string
	AgentModel        string
	AgentTimeout      int
	Prompt            string
	KnowledgeNote     string
	Source            string
	SourceRef         string
	Intent            string
	ReplyRef          string
	LeaseID           string
	LeaseExpiresAt    time.Time
}

func (s *Store) ClaimDaemonInvocation(
	ctx context.Context, db DB, runtimeID string, lease time.Duration,
) (*DaemonInvocationContext, error) {
	var rc DaemonInvocationContext
	err := db.QueryRow(ctx, `
		WITH candidate AS (
			SELECT inv.id
			FROM agent_invocations inv
			JOIN agents a ON a.id = inv.agent_id
			JOIN runtimes rt ON rt.id = COALESCE(inv.runtime_id, a.runtime_id)
			WHERE inv.status = 'queued'
			  AND inv.cancel_requested_at IS NULL
			  AND a.enabled AND a.deleted_at IS NULL
			  AND rt.id = $1::uuid AND rt.revoked_at IS NULL
			  AND rt.status = 'online'
			  AND rt.last_seen_at > now() - interval '30 seconds'
			  AND (
			      a.adapter_id = ANY(rt.adapters)
			      OR (cardinality(rt.adapters) = 0 AND a.adapter_id = 'claude')
			  )
			ORDER BY inv.created_at ASC, inv.id ASC
			FOR UPDATE OF inv SKIP LOCKED
			LIMIT 1
		)
		UPDATE agent_invocations inv
		SET status = 'running', runtime_id = $1::uuid,
		    lease_id = gen_random_uuid(),
		    lease_expires_at = now() + $2::interval,
		    started_at = COALESCE(inv.started_at, now())
		FROM candidate c, agents a, issues i
		WHERE inv.id = c.id AND a.id = inv.agent_id AND i.id = inv.issue_id
		RETURNING inv.id::text, inv.workspace_id::text, inv.issue_id::text,
		          i.title, i.description, inv.agent_id::text, a.name,
		          a.instructions, a.adapter_id, a.model, a.turn_timeout_minutes,
		          inv.prompt, inv.knowledge_note, inv.source,
		          inv.source_ref, inv.intent, inv.reply_ref, inv.lease_id::text,
		          inv.lease_expires_at
	`, runtimeID, lease.String()).Scan(
		&rc.InvocationID, &rc.WorkspaceID, &rc.IssueID,
		&rc.IssueTitle, &rc.IssueDescription, &rc.AgentID, &rc.AgentName,
		&rc.AgentInstructions, &rc.AdapterID, &rc.AgentModel, &rc.AgentTimeout,
		&rc.Prompt, &rc.KnowledgeNote, &rc.Source,
		&rc.SourceRef, &rc.Intent, &rc.ReplyRef, &rc.LeaseID, &rc.LeaseExpiresAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &rc, nil
}

func (s *Store) ExtendInvocationLease(
	ctx context.Context, db DB,
	runtimeID, invocationID, leaseID string, lease time.Duration,
) (cancelRequested bool, expiresAt time.Time, err error) {
	err = db.QueryRow(ctx, `
		UPDATE agent_invocations
		SET lease_expires_at = now() + $4::interval
		WHERE id = $1::uuid AND runtime_id = $2::uuid
		  AND status = 'running' AND lease_id = $3::uuid
		RETURNING cancel_requested_at IS NOT NULL, lease_expires_at
	`, invocationID, runtimeID, leaseID, lease.String()).Scan(&cancelRequested, &expiresAt)
	if err == pgx.ErrNoRows {
		return false, time.Time{}, ErrStaleLease
	}
	return cancelRequested, expiresAt, err
}

func (s *Store) ExpiredInvocationLeases(ctx context.Context) ([]domain.Invocation, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT `+invocationColumns+invocationJoins+`
		WHERE inv.status = 'running' AND inv.lease_expires_at < now()
		ORDER BY inv.lease_expires_at ASC
		LIMIT 50
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.Invocation{}
	for rows.Next() {
		var invocation domain.Invocation
		if err := scanInvocation(rows, &invocation); err != nil {
			return nil, err
		}
		items = append(items, invocation)
	}
	return items, rows.Err()
}
