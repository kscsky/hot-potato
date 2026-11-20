package store

import (
	"context"
	"fmt"
)

const (
	DefaultMaxActiveRuns       = 3
	DefaultMaxAgentConcurrency = 1
	DefaultDailyRunLimit       = 50
)

type QuotaError struct {
	Kind    string
	Limit   int
	Current int
	Window  string
}

func (e *QuotaError) Error() string {
	return fmt.Sprintf("quota exceeded: %s limit=%d current=%d window=%s",
		e.Kind, e.Limit, e.Current, e.Window)
}

func (s *Store) EnsureWorkspaceQuota(ctx context.Context, db DB, workspaceID string) error {
	_, err := db.Exec(ctx, `
		INSERT INTO workspace_quotas (workspace_id)
		VALUES ($1::uuid)
		ON CONFLICT (workspace_id) DO NOTHING
	`, workspaceID)
	return err
}

func (s *Store) CheckRunQuota(ctx context.Context, db DB, workspaceID, agentID string) error {
	if err := s.EnsureWorkspaceQuota(ctx, db, workspaceID); err != nil {
		return err
	}
	var maxActive, maxAgent, dailyLimit int
	if err := db.QueryRow(ctx, `
		SELECT max_active_runs, max_agent_concurrency, daily_run_limit
		FROM workspace_quotas
		WHERE workspace_id = $1::uuid
		FOR UPDATE
	`, workspaceID).Scan(&maxActive, &maxAgent, &dailyLimit); err != nil {
		return err
	}

	var active int
	if err := db.QueryRow(ctx, `
		SELECT (
		    (SELECT count(*) FROM runs
		     WHERE workspace_id = $1::uuid AND status IN ('queued', 'running'))
		    + (SELECT count(*) FROM agent_invocations
		       WHERE workspace_id = $1::uuid AND status IN ('queued', 'running'))
		)::int
	`, workspaceID).Scan(&active); err != nil {
		return err
	}
	if active >= maxActive {
		return &QuotaError{Kind: "active_runs", Limit: maxActive, Current: active, Window: "workspace"}
	}

	var agentRunning int
	if err := db.QueryRow(ctx, `
		SELECT (
		    (SELECT count(*) FROM runs WHERE agent_id = $1::uuid AND status = 'running')
		    + (SELECT count(*) FROM agent_invocations
		       WHERE agent_id = $1::uuid AND status = 'running')
		)::int
	`, agentID).Scan(&agentRunning); err != nil {
		return err
	}
	agentLimit := maxAgent
	if agentID != "" {
		var agentOverride int
		if err := db.QueryRow(ctx, `
			SELECT max_concurrency FROM agents WHERE id = $1::uuid
		`, agentID).Scan(&agentOverride); err != nil {
			return err
		}
		if agentOverride > 0 {
			agentLimit = agentOverride
		}
	}
	if agentRunning >= agentLimit {
		return &QuotaError{Kind: "agent_concurrency", Limit: agentLimit, Current: agentRunning, Window: "agent"}
	}

	var daily int
	if err := db.QueryRow(ctx, `
		SELECT (
		    (SELECT count(*) FROM runs
		     WHERE workspace_id = $1::uuid
		       AND created_at >= date_trunc('day', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC')
		    + (SELECT count(*) FROM agent_invocations
		       WHERE workspace_id = $1::uuid
		         AND created_at >= date_trunc('day', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC')
		)::int
	`, workspaceID).Scan(&daily); err != nil {
		return err
	}
	if daily >= dailyLimit {
		return &QuotaError{Kind: "daily_runs", Limit: dailyLimit, Current: daily, Window: "utc_day"}
	}
	return nil
}
