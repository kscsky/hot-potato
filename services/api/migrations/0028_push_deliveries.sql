CREATE TABLE IF NOT EXISTS push_deliveries (
    id             bigserial PRIMARY KEY,
    token_id       uuid NOT NULL REFERENCES push_tokens(id) ON DELETE CASCADE,
    outbox_event_id bigint NOT NULL,
    status         text NOT NULL DEFAULT 'claimed'
                   CHECK (status IN ('claimed', 'sent', 'failed')),
    error          text,
    created_at     timestamptz NOT NULL DEFAULT now(),
    finished_at    timestamptz,
    UNIQUE (token_id, outbox_event_id)
);
CREATE INDEX IF NOT EXISTS push_deliveries_event_idx
    ON push_deliveries (outbox_event_id);
