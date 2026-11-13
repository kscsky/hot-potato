-- Agent run parameters, mention toggle, and workspace default agent.

ALTER TABLE agents
    ADD COLUMN IF NOT EXISTS model text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS turn_timeout_minutes integer NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS mention_enabled boolean NOT NULL DEFAULT true;

ALTER TABLE workspaces
    ADD COLUMN IF NOT EXISTS default_agent_id uuid REFERENCES agents(id) ON DELETE SET NULL;
