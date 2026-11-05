ALTER TABLE runtimes ADD COLUMN token_prefix text NOT NULL DEFAULT '';
ALTER TABLE runtimes ADD COLUMN last_rotated_at timestamptz;
CREATE INDEX IF NOT EXISTS runtimes_revoked_idx ON runtimes (revoked_at);

ALTER TABLE runs ADD COLUMN log_bytes bigint NOT NULL DEFAULT 0;
ALTER TABLE runs ADD COLUMN log_truncated boolean NOT NULL DEFAULT false;
