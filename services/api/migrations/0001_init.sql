-- Hot Potato initial schema.
-- All identifiers and constraints are defined by this project, not inherited.

CREATE TABLE users (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email         text NOT NULL UNIQUE,
    password_hash text NOT NULL,
    display_name  text NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash   text NOT NULL UNIQUE,
    expires_at   timestamptz NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sessions_user_id_idx ON sessions (user_id);
CREATE INDEX sessions_expires_at_idx ON sessions (expires_at);

CREATE TABLE workspaces (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text NOT NULL,
    slug       text NOT NULL UNIQUE,
    created_by uuid NOT NULL REFERENCES users(id),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE memberships (
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role         text NOT NULL CHECK (role IN ('owner', 'admin', 'member')),
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, user_id)
);
CREATE INDEX memberships_user_id_idx ON memberships (user_id);

CREATE TABLE agents (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name         text NOT NULL,
    color        text NOT NULL DEFAULT 'potato',
    initials     text NOT NULL DEFAULT '',
    instructions text NOT NULL DEFAULT '',
    enabled      boolean NOT NULL DEFAULT true,
    created_by   uuid NOT NULL REFERENCES users(id),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    deleted_at   timestamptz
);
CREATE UNIQUE INDEX agents_workspace_name_active_key
    ON agents (workspace_id, lower(name))
    WHERE deleted_at IS NULL;

CREATE TABLE issues (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    title        text NOT NULL,
    description  text NOT NULL DEFAULT '',
    status       text NOT NULL DEFAULT 'draft'
                 CHECK (status IN ('draft', 'active', 'done', 'cancelled')),
    created_by   uuid NOT NULL REFERENCES users(id),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX issues_workspace_created_idx ON issues (workspace_id, created_at DESC, id DESC);
CREATE INDEX issues_workspace_status_idx ON issues (workspace_id, status);

CREATE TABLE turns (
    id                    uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    issue_id              uuid NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    position              integer NOT NULL CHECK (position > 0),
    title                 text NOT NULL DEFAULT '',
    brief                 text NOT NULL DEFAULT '',
    holder_kind           text NOT NULL CHECK (holder_kind IN ('member', 'agent')),
    holder_id             uuid NOT NULL,
    holder_label_snapshot text NOT NULL,
    holder_color_snapshot text NOT NULL DEFAULT '',
    state                 text NOT NULL DEFAULT 'pending'
                          CHECK (state IN ('pending', 'ready', 'running', 'review', 'waiting', 'done', 'skipped')),
    waiting_reason        text CHECK (waiting_reason IS NULL OR waiting_reason IN
                          ('no_agent', 'agent_disabled', 'agent_deleted', 'agent_failed', 'no_holder')),
    started_at            timestamptz,
    completed_at          timestamptz,
    created_at            timestamptz NOT NULL DEFAULT now(),
    updated_at            timestamptz NOT NULL DEFAULT now(),
    UNIQUE (issue_id, position)
);
-- At most one active turn per issue, enforced independently of application code.
CREATE UNIQUE INDEX turns_one_active_per_issue
    ON turns (issue_id)
    WHERE state IN ('ready', 'running', 'review', 'waiting');

CREATE TABLE handoffs (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    turn_id        uuid NOT NULL REFERENCES turns(id) ON DELETE CASCADE,
    author_kind    text NOT NULL CHECK (author_kind IN ('member', 'agent')),
    author_id      uuid NOT NULL,
    summary        text NOT NULL CHECK (char_length(summary) BETWEEN 1 AND 4000),
    next_brief     text NOT NULL DEFAULT '' CHECK (char_length(next_brief) <= 2000),
    open_questions jsonb NOT NULL DEFAULT '[]'::jsonb,
    accepted_at    timestamptz,
    accepted_by    uuid REFERENCES users(id),
    created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX handoffs_turn_created_idx ON handoffs (turn_id, created_at DESC);

CREATE TABLE activities (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    issue_id     uuid NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    actor_kind   text NOT NULL CHECK (actor_kind IN ('member', 'agent', 'system')),
    actor_id     uuid,
    verb         text NOT NULL,
    payload      jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX activities_issue_created_idx ON activities (issue_id, created_at DESC, id DESC);

CREATE TABLE outbox_events (
    id            bigserial PRIMARY KEY,
    workspace_id  uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    issue_id      uuid NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    type          text NOT NULL,
    payload       jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at    timestamptz NOT NULL DEFAULT now(),
    dispatched_at timestamptz
);
CREATE INDEX outbox_pending_idx ON outbox_events (created_at) WHERE dispatched_at IS NULL;
CREATE INDEX outbox_issue_id_idx ON outbox_events (issue_id, id);

CREATE TABLE runs (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id    uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    issue_id        uuid NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    turn_id         uuid NOT NULL REFERENCES turns(id) ON DELETE CASCADE,
    agent_id        uuid NOT NULL REFERENCES agents(id),
    status          text NOT NULL DEFAULT 'queued'
                    CHECK (status IN ('queued', 'running', 'succeeded', 'failed', 'cancelled')),
    attempt         integer NOT NULL DEFAULT 1 CHECK (attempt > 0),
    max_attempts    integer NOT NULL DEFAULT 2,
    output          jsonb,
    error_code      text,
    error_message   text,
    available_at    timestamptz NOT NULL DEFAULT now(),
    claimed_at      timestamptz,
    heartbeat_at    timestamptz,
    finished_at     timestamptz,
    idempotency_key text,
    created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX runs_queued_idx ON runs (available_at, created_at) WHERE status = 'queued';
CREATE INDEX runs_turn_idx ON runs (turn_id, created_at DESC);

CREATE TABLE idempotency_keys (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    key             text NOT NULL,
    method          text NOT NULL,
    path            text NOT NULL,
    request_hash    text NOT NULL,
    response_status integer NOT NULL,
    response_body   jsonb NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    expires_at      timestamptz NOT NULL,
    UNIQUE (user_id, key)
);
CREATE INDEX idempotency_expires_idx ON idempotency_keys (expires_at);
