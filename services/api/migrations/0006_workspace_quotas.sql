CREATE TABLE workspace_quotas (
    workspace_id           uuid PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
    max_active_runs        integer NOT NULL DEFAULT 3 CHECK (max_active_runs > 0),
    max_agent_concurrency  integer NOT NULL DEFAULT 1 CHECK (max_agent_concurrency > 0),
    daily_run_limit        integer NOT NULL DEFAULT 50 CHECK (daily_run_limit > 0),
    daily_cost_limit_cents integer,
    updated_by             uuid REFERENCES users(id) ON DELETE SET NULL,
    updated_at             timestamptz NOT NULL DEFAULT now()
);

INSERT INTO workspace_quotas (workspace_id)
SELECT id FROM workspaces
ON CONFLICT DO NOTHING;
