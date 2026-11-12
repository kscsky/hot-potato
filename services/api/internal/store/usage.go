package store

import (
	"context"
	"time"
)

// UsageEvent is one metered execution: either a turn run or an agent
// invocation, flattened so the service layer can aggregate without SQL unions.
type UsageEvent struct {
	AgentID         string
	AgentName       string
	AdapterID       string
	Purpose         string // task_execution | clarification | invocation
	Status          string // succeeded | failed | cancelled | running | queued
	InputTokens     int64
	OutputTokens    int64
	CacheReadTokens int64
	CostUSD         float64
	ToolCalls       int
	Reported        bool
	DurationMS      *float64
	ActivityAt      time.Time
}

func (s *Store) ListUsageEvents(ctx context.Context, db DB, workspaceID string, since time.Time) ([]UsageEvent, error) {
	rows, err := db.Query(ctx, `
		SELECT agent_id, agent_name, adapter_id, purpose, status,
		       input_tokens, output_tokens, cache_read_tokens, cost_usd, tool_calls,
		       reported, duration_ms, activity_at
		FROM (
			SELECT r.agent_id::text,
			       COALESCE(a.name, '') AS agent_name,
			       COALESCE(a.adapter_id, '') AS adapter_id,
			       'task_execution'::text AS purpose,
			       r.status,
			       r.input_tokens, r.output_tokens, r.cache_read_tokens,
			       r.cost_usd::double precision, r.tool_calls,
			       (r.input_tokens > 0 OR r.output_tokens > 0
			           OR r.cache_read_tokens > 0 OR r.cost_usd > 0 OR r.tool_calls > 0) AS reported,
			       CASE WHEN r.finished_at IS NOT NULL AND r.started_at IS NOT NULL
			            THEN EXTRACT(EPOCH FROM (r.finished_at - r.started_at)) * 1000
			       END AS duration_ms,
			       COALESCE(r.finished_at, r.created_at) AS activity_at
			FROM runs r
			LEFT JOIN agents a ON a.id = r.agent_id
			WHERE r.workspace_id = $1::uuid AND r.created_at >= $2
			UNION ALL
			SELECT inv.agent_id::text,
			       COALESCE(a.name, ''),
			       COALESCE(a.adapter_id, ''),
			       CASE WHEN inv.source = 'clarify' THEN 'clarification' ELSE 'invocation' END,
			       CASE inv.status WHEN 'done' THEN 'succeeded' ELSE inv.status END,
			       inv.input_tokens, inv.output_tokens, inv.cache_read_tokens,
			       inv.cost_usd::double precision, inv.tool_calls,
			       inv.usage_reported,
			       CASE WHEN inv.finished_at IS NOT NULL AND inv.started_at IS NOT NULL
			            THEN EXTRACT(EPOCH FROM (inv.finished_at - inv.started_at)) * 1000
			       END,
			       COALESCE(inv.finished_at, inv.created_at)
			FROM agent_invocations inv
			LEFT JOIN agents a ON a.id = inv.agent_id
			WHERE inv.workspace_id = $1::uuid AND inv.created_at >= $2
		) events
		ORDER BY activity_at DESC
	`, workspaceID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := []UsageEvent{}
	for rows.Next() {
		var event UsageEvent
		if err := rows.Scan(
			&event.AgentID, &event.AgentName, &event.AdapterID,
			&event.Purpose, &event.Status,
			&event.InputTokens, &event.OutputTokens, &event.CacheReadTokens,
			&event.CostUSD, &event.ToolCalls,
			&event.Reported, &event.DurationMS, &event.ActivityAt,
		); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}
