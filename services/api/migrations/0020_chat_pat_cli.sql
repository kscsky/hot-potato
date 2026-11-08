CREATE TABLE IF NOT EXISTS personal_access_tokens (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name         text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    token_hash   text NOT NULL UNIQUE,
    token_prefix text NOT NULL,
    scopes       text[] NOT NULL DEFAULT '{}',
    expires_at   timestamptz,
    last_used_at timestamptz,
    revoked_at   timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS pat_user_idx ON personal_access_tokens (user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS cli_device_codes (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    device_hash   text NOT NULL UNIQUE,
    user_code     text NOT NULL UNIQUE,
    client_name   text NOT NULL,
    status        text NOT NULL DEFAULT 'pending'
                  CHECK (status IN ('pending', 'approved', 'denied', 'consumed', 'expired')),
    user_id       uuid REFERENCES users(id) ON DELETE CASCADE,
    workspace_id  uuid REFERENCES workspaces(id) ON DELETE CASCADE,
    token_id      uuid REFERENCES personal_access_tokens(id) ON DELETE SET NULL,
    interval_seconds integer NOT NULL DEFAULT 5,
    expires_at    timestamptz NOT NULL,
    approved_at   timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS cli_device_expiry_idx ON cli_device_codes (expires_at);

CREATE TABLE IF NOT EXISTS chat_sessions (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    title        text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 200),
    issue_id     uuid REFERENCES issues(id) ON DELETE SET NULL,
    created_by   uuid REFERENCES users(id) ON DELETE SET NULL,
    archived_at  timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS chat_sessions_workspace_idx
    ON chat_sessions (workspace_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS chat_messages (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id    uuid NOT NULL REFERENCES chat_sessions(id) ON DELETE CASCADE,
    author_kind   text NOT NULL CHECK (author_kind IN ('user', 'agent', 'system')),
    author_id     uuid,
    body          text NOT NULL CHECK (char_length(body) BETWEEN 1 AND 8000),
    invocation_id uuid REFERENCES agent_invocations(id) ON DELETE SET NULL,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS chat_messages_session_idx
    ON chat_messages (session_id, created_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS chat_reads (
    session_id   uuid NOT NULL REFERENCES chat_sessions(id) ON DELETE CASCADE,
    user_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    last_read_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (session_id, user_id)
);
