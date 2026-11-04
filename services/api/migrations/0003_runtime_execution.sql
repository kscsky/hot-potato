CREATE TABLE runtimes (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name         text NOT NULL,
    token_hash   text NOT NULL UNIQUE,
    status       text NOT NULL DEFAULT 'offline' CHECK (status IN ('online', 'offline')),
    version      text NOT NULL DEFAULT '',
    last_seen_at timestamptz,
    created_by   uuid NOT NULL REFERENCES users(id),
    revoked_at   timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX runtimes_workspace_idx ON runtimes (workspace_id);

ALTER TABLE agents ADD COLUMN runtime_id uuid REFERENCES runtimes(id) ON DELETE SET NULL;
CREATE INDEX agents_runtime_idx ON agents (runtime_id);

ALTER TABLE runs ADD COLUMN runtime_id uuid REFERENCES runtimes(id) ON DELETE SET NULL;
ALTER TABLE runs ADD COLUMN lease_id uuid;
ALTER TABLE runs ADD COLUMN lease_expires_at timestamptz;
ALTER TABLE runs ADD COLUMN cancel_requested_at timestamptz;
ALTER TABLE runs ADD COLUMN started_at timestamptz;
CREATE INDEX runs_runtime_queue_idx ON runs (runtime_id, available_at) WHERE status = 'queued';

-- Establish the new invariant without failing on any pre-existing duplicates.
UPDATE runs
SET status = 'cancelled', finished_at = now()
WHERE status IN ('queued', 'running')
  AND id NOT IN (
      SELECT DISTINCT ON (turn_id) id
      FROM runs
      WHERE status IN ('queued', 'running')
      ORDER BY turn_id, created_at DESC
  );

CREATE UNIQUE INDEX runs_one_active_per_turn
    ON runs (turn_id)
    WHERE status IN ('queued', 'running');

CREATE TABLE run_events (
    id         bigserial PRIMARY KEY,
    run_id     uuid NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    seq        integer NOT NULL CHECK (seq > 0),
    kind       text NOT NULL CHECK (kind IN ('status', 'stdout', 'stderr', 'heartbeat')),
    content    text NOT NULL DEFAULT '',
    payload    jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (run_id, seq)
);
CREATE INDEX run_events_run_seq_idx ON run_events (run_id, seq);

ALTER TABLE turns DROP CONSTRAINT IF EXISTS turns_waiting_reason_check;
ALTER TABLE turns
    ADD CONSTRAINT turns_waiting_reason_check
    CHECK (waiting_reason IS NULL OR waiting_reason IN
        ('no_agent', 'agent_disabled', 'agent_deleted', 'agent_failed', 'no_holder',
         'runtime_offline', 'no_runtime'));
