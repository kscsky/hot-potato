-- Review return reasons, failure retry with resume context, and invocation
-- usage/event streams.

ALTER TABLE handoffs
    ADD COLUMN IF NOT EXISTS returned_reason text,
    ADD COLUMN IF NOT EXISTS returned_at timestamptz,
    ADD COLUMN IF NOT EXISTS returned_by uuid REFERENCES users(id);

ALTER TABLE runs
    ADD COLUMN IF NOT EXISTS resume_from_run_id uuid REFERENCES runs(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS resume_mode text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS retry_context jsonb NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE agent_invocations
    ADD COLUMN IF NOT EXISTS input_tokens bigint NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS output_tokens bigint NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS cache_read_tokens bigint NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS cost_usd numeric(12, 6) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS tool_calls integer NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS usage_reported boolean NOT NULL DEFAULT false;

CREATE TABLE IF NOT EXISTS invocation_events (
    id            bigserial PRIMARY KEY,
    invocation_id uuid NOT NULL REFERENCES agent_invocations(id) ON DELETE CASCADE,
    seq           integer NOT NULL CHECK (seq > 0),
    kind          text NOT NULL,
    content       text NOT NULL DEFAULT '',
    payload       jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (invocation_id, seq)
);
CREATE INDEX IF NOT EXISTS invocation_events_seq_idx
    ON invocation_events (invocation_id, seq);
