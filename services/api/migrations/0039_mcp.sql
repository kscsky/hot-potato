-- MCP servers: workspace-managed tool servers, per-agent bindings, and
-- daemon-executed probe jobs.

CREATE TABLE IF NOT EXISTS mcp_servers (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id      uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name              text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    transport         text NOT NULL CHECK (transport IN ('stdio', 'sse')),
    command           text NOT NULL DEFAULT '' CHECK (char_length(command) <= 2000),
    url               text NOT NULL DEFAULT '' CHECK (char_length(url) <= 2000),
    env_ciphertext    text NOT NULL DEFAULT '',
    headers_ciphertext text NOT NULL DEFAULT '',
    env_keys          text[] NOT NULL DEFAULT '{}',
    headers_keys      text[] NOT NULL DEFAULT '{}',
    enabled           boolean NOT NULL DEFAULT true,
    status            text NOT NULL DEFAULT 'unverified'
                      CHECK (status IN ('unverified', 'ok', 'error')),
    status_detail     text NOT NULL DEFAULT '' CHECK (char_length(status_detail) <= 2000),
    tools             jsonb NOT NULL DEFAULT '[]'::jsonb,
    last_probe_at     timestamptz,
    last_ok_at        timestamptz,
    created_by        uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    archived_at       timestamptz
);
CREATE UNIQUE INDEX IF NOT EXISTS mcp_servers_workspace_name_idx
    ON mcp_servers (workspace_id, name) WHERE archived_at IS NULL;
CREATE INDEX IF NOT EXISTS mcp_servers_workspace_idx
    ON mcp_servers (workspace_id, created_at DESC);

CREATE TABLE IF NOT EXISTS agent_mcp_servers (
    agent_id      uuid NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    mcp_server_id uuid NOT NULL REFERENCES mcp_servers(id) ON DELETE CASCADE,
    PRIMARY KEY (agent_id, mcp_server_id)
);

CREATE TABLE IF NOT EXISTS mcp_probe_jobs (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id     uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    mcp_server_id    uuid NOT NULL REFERENCES mcp_servers(id) ON DELETE CASCADE,
    status           text NOT NULL DEFAULT 'pending'
                     CHECK (status IN ('pending', 'running', 'done', 'failed')),
    runtime_id       uuid REFERENCES runtimes(id) ON DELETE SET NULL,
    lease_id         uuid,
    lease_expires_at timestamptz,
    tools            jsonb NOT NULL DEFAULT '[]'::jsonb,
    error            text,
    created_at       timestamptz NOT NULL DEFAULT now(),
    started_at       timestamptz,
    finished_at      timestamptz
);
CREATE INDEX IF NOT EXISTS mcp_probe_jobs_queue_idx
    ON mcp_probe_jobs (created_at) WHERE status = 'pending';
CREATE INDEX IF NOT EXISTS mcp_probe_jobs_server_idx
    ON mcp_probe_jobs (mcp_server_id, created_at DESC);
