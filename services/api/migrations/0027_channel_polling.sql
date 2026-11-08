ALTER TABLE channel_connections
    ADD COLUMN poll_lease_owner text NOT NULL DEFAULT '',
    ADD COLUMN poll_lease_until timestamptz,
    ADD COLUMN poll_offset bigint NOT NULL DEFAULT 0,
    ADD COLUMN last_success_at timestamptz;

CREATE INDEX IF NOT EXISTS channel_connections_poll_idx
    ON channel_connections (provider, poll_lease_until)
    WHERE enabled;
