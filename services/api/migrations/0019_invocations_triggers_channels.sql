CREATE TABLE IF NOT EXISTS trigger_endpoints (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id    uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    issue_id        uuid NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    agent_id        uuid NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    name            text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    secret          text NOT NULL,
    token_prefix    text NOT NULL,
    prompt_template text NOT NULL DEFAULT '' CHECK (char_length(prompt_template) <= 4000),
    enabled         boolean NOT NULL DEFAULT true,
    created_by      uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    revoked_at      timestamptz
);
CREATE INDEX IF NOT EXISTS trigger_endpoints_workspace_idx ON trigger_endpoints (workspace_id, created_at DESC);

CREATE TABLE IF NOT EXISTS agent_invocations (
    id                    uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id          uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    issue_id              uuid NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    agent_id              uuid NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    source                text NOT NULL
                          CHECK (source IN ('comment', 'webhook', 'slack', 'telegram', 'lark', 'chat')),
    source_ref            text NOT NULL DEFAULT '',
    trigger_endpoint_id   uuid REFERENCES trigger_endpoints(id) ON DELETE SET NULL,
    channel_connection_id uuid,
    reply_ref             text NOT NULL DEFAULT '',
    prompt                text NOT NULL CHECK (char_length(prompt) BETWEEN 1 AND 20000),
    status                text NOT NULL DEFAULT 'queued'
                          CHECK (status IN ('queued', 'running', 'done', 'failed', 'cancelled')),
    runtime_id            uuid REFERENCES runtimes(id) ON DELETE SET NULL,
    lease_id              uuid,
    lease_expires_at      timestamptz,
    cancel_requested_at   timestamptz,
    result_comment_id     uuid REFERENCES issue_comments(id) ON DELETE SET NULL,
    error_code            text,
    error_message         text,
    created_by            uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at            timestamptz NOT NULL DEFAULT now(),
    started_at            timestamptz,
    finished_at           timestamptz
);
CREATE UNIQUE INDEX IF NOT EXISTS agent_invocations_source_idx
    ON agent_invocations (agent_id, issue_id, source, source_ref)
    WHERE source_ref <> '';
CREATE INDEX IF NOT EXISTS agent_invocations_queue_idx
    ON agent_invocations (created_at) WHERE status = 'queued';
CREATE INDEX IF NOT EXISTS agent_invocations_workspace_idx
    ON agent_invocations (workspace_id, created_at DESC);

CREATE TABLE IF NOT EXISTS channel_connections (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id      uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    provider          text NOT NULL CHECK (provider IN ('slack', 'telegram', 'lark')),
    external_team_id  text NOT NULL DEFAULT '',
    external_channel_id text NOT NULL DEFAULT '',
    default_issue_id  uuid REFERENCES issues(id) ON DELETE SET NULL,
    default_agent_id  uuid REFERENCES agents(id) ON DELETE SET NULL,
    credentials       text NOT NULL DEFAULT '',
    enabled           boolean NOT NULL DEFAULT true,
    status            text NOT NULL DEFAULT 'connected'
                      CHECK (status IN ('connected', 'invalid', 'disabled')),
    last_error        text,
    created_by        uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, provider, external_team_id, external_channel_id)
);
CREATE INDEX IF NOT EXISTS channel_connections_workspace_idx ON channel_connections (workspace_id);

ALTER TABLE agent_invocations
    DROP CONSTRAINT IF EXISTS agent_invocations_channel_connection_fk;
ALTER TABLE agent_invocations
    ADD CONSTRAINT agent_invocations_channel_connection_fk
    FOREIGN KEY (channel_connection_id) REFERENCES channel_connections(id) ON DELETE SET NULL;
