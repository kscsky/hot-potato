CREATE TABLE integration_endpoints (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    kind         text NOT NULL CHECK (kind IN ('slack', 'webhook')),
    url          text NOT NULL,
    secret       text NOT NULL DEFAULT '',
    events       text[] NOT NULL DEFAULT '{}',
    enabled      boolean NOT NULL DEFAULT true,
    created_by   uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX integration_endpoints_workspace_idx ON integration_endpoints (workspace_id);

CREATE TABLE integration_deliveries (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    endpoint_id     uuid NOT NULL REFERENCES integration_endpoints(id) ON DELETE CASCADE,
    workspace_id    uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    outbox_event_id bigint NOT NULL,
    event_kind      text NOT NULL,
    payload         jsonb NOT NULL DEFAULT '{}'::jsonb,
    status          text NOT NULL DEFAULT 'pending'
                    CHECK (status IN ('pending', 'sent', 'failed')),
    attempts        integer NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    last_error      text NOT NULL DEFAULT '',
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (endpoint_id, outbox_event_id)
);
CREATE INDEX integration_deliveries_due_idx
    ON integration_deliveries (next_attempt_at) WHERE status = 'pending';

CREATE TABLE integration_cursor (
    id              integer PRIMARY KEY CHECK (id = 1),
    last_outbox_id  bigint NOT NULL DEFAULT 0
);
INSERT INTO integration_cursor (id, last_outbox_id)
SELECT 1, COALESCE(MAX(id), 0) FROM outbox_events;

CREATE TABLE issue_links (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    issue_id   uuid NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    provider   text NOT NULL CHECK (provider IN ('github')),
    label      text NOT NULL DEFAULT '',
    url        text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX issue_links_issue_idx ON issue_links (issue_id, created_at ASC);
