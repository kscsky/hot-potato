CREATE TABLE repositories (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id   uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name           text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    provider       text NOT NULL CHECK (provider IN ('local', 'git')),
    remote_url     text NOT NULL DEFAULT '',
    default_branch text NOT NULL DEFAULT 'main',
    execution_mode text NOT NULL DEFAULT 'worktree'
                   CHECK (execution_mode IN ('direct', 'worktree')),
    created_by     uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    archived_at    timestamptz,
    UNIQUE (workspace_id, name)
);

ALTER TABLE issues ADD COLUMN repository_id uuid REFERENCES repositories(id) ON DELETE SET NULL;
ALTER TABLE issues ADD COLUMN repository_branch text;
ALTER TABLE issues ADD COLUMN repository_baseline text;

ALTER TABLE playbooks ADD COLUMN repository_id uuid REFERENCES repositories(id) ON DELETE SET NULL;

ALTER TABLE runs ADD COLUMN repository_id uuid REFERENCES repositories(id) ON DELETE SET NULL;
ALTER TABLE runs ADD COLUMN repository_branch text NOT NULL DEFAULT '';
ALTER TABLE runs ADD COLUMN repository_baseline text NOT NULL DEFAULT '';
ALTER TABLE runs ADD COLUMN repository_head text NOT NULL DEFAULT '';

ALTER TABLE runtimes ADD COLUMN capabilities jsonb NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE turns DROP CONSTRAINT IF EXISTS turns_waiting_reason_check;
ALTER TABLE turns
    ADD CONSTRAINT turns_waiting_reason_check
    CHECK (waiting_reason IS NULL OR waiting_reason IN
        ('no_agent', 'agent_disabled', 'agent_deleted', 'agent_failed', 'no_holder',
         'runtime_offline', 'no_runtime', 'repository_missing', 'repository_busy',
         'repository_unsupported'));

CREATE TABLE run_artifacts (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id       uuid NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    issue_id     uuid NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    kind         text NOT NULL CHECK (kind IN ('diff', 'file', 'link')),
    name         text NOT NULL,
    mime_type    text NOT NULL DEFAULT 'application/octet-stream',
    size_bytes   bigint NOT NULL DEFAULT 0 CHECK (size_bytes >= 0),
    sha256       text NOT NULL DEFAULT '',
    storage_key  text NOT NULL DEFAULT '',
    external_url text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX run_artifacts_issue_idx ON run_artifacts (issue_id, created_at);
CREATE INDEX run_artifacts_run_idx ON run_artifacts (run_id);

CREATE TABLE issue_attachments (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    issue_id     uuid NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    comment_id   uuid REFERENCES issue_comments(id) ON DELETE SET NULL,
    uploaded_by  uuid NOT NULL REFERENCES users(id),
    name         text NOT NULL,
    mime_type    text NOT NULL,
    size_bytes   bigint NOT NULL CHECK (size_bytes > 0),
    sha256       text NOT NULL,
    storage_key  text NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX issue_attachments_issue_idx ON issue_attachments (issue_id, created_at);
