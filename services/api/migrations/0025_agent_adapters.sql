ALTER TABLE agents ADD COLUMN IF NOT EXISTS adapter_id text NOT NULL DEFAULT 'claude';
ALTER TABLE runtimes ADD COLUMN IF NOT EXISTS adapters text[] NOT NULL DEFAULT '{}';

ALTER TABLE turns DROP CONSTRAINT IF EXISTS turns_waiting_reason_check;
ALTER TABLE turns ADD CONSTRAINT turns_waiting_reason_check
    CHECK (waiting_reason IS NULL OR waiting_reason IN (
        'no_agent', 'agent_disabled', 'agent_deleted', 'agent_failed', 'no_holder',
        'runtime_offline', 'no_runtime', 'repository_missing', 'repository_busy',
        'repository_unsupported', 'adapter_unavailable'
    ));
