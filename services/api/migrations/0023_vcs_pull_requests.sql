CREATE TABLE IF NOT EXISTS vcs_connections (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id  uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    provider      text NOT NULL DEFAULT 'github' CHECK (provider IN ('github')),
    account_login text NOT NULL DEFAULT '',
    access_token  text NOT NULL DEFAULT '',
    scopes        text[] NOT NULL DEFAULT '{}',
    status        text NOT NULL DEFAULT 'connected'
                  CHECK (status IN ('connected', 'invalid', 'disconnected')),
    created_by    uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, provider)
);

CREATE TABLE IF NOT EXISTS vcs_oauth_states (
    state        text PRIMARY KEY,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at   timestamptz NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS repository_vcs (
    repository_id uuid PRIMARY KEY REFERENCES repositories(id) ON DELETE CASCADE,
    connection_id uuid NOT NULL REFERENCES vcs_connections(id) ON DELETE CASCADE,
    external_id   text NOT NULL,
    owner         text NOT NULL,
    name          text NOT NULL,
    clone_url     text NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (connection_id, external_id)
);

CREATE TABLE IF NOT EXISTS pull_requests (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id  uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    issue_id      uuid NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    repository_id uuid NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
    external_id   text NOT NULL DEFAULT '',
    number        integer NOT NULL,
    url           text NOT NULL DEFAULT '',
    title         text NOT NULL DEFAULT '',
    state         text NOT NULL DEFAULT 'open'
                  CHECK (state IN ('open', 'closed', 'merged')),
    head_branch   text NOT NULL DEFAULT '',
    base_branch   text NOT NULL DEFAULT '',
    checks_state  text NOT NULL DEFAULT 'unknown'
                  CHECK (checks_state IN ('unknown', 'pending', 'success', 'failure')),
    merged_at     timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (repository_id, number)
);
CREATE INDEX IF NOT EXISTS pull_requests_issue_idx ON pull_requests (issue_id, created_at DESC);
