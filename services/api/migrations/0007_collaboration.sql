CREATE TABLE issue_comments (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    issue_id     uuid NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
    author_kind  text NOT NULL CHECK (author_kind IN ('user', 'agent', 'system')),
    author_id    uuid,
    body         text NOT NULL CHECK (char_length(body) BETWEEN 1 AND 8000),
    created_at   timestamptz NOT NULL DEFAULT now(),
    edited_at    timestamptz,
    deleted_at   timestamptz
);
CREATE INDEX issue_comments_issue_idx ON issue_comments (issue_id, created_at DESC, id DESC);
CREATE INDEX issue_comments_workspace_idx ON issue_comments (workspace_id, created_at DESC);

CREATE TABLE notifications (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind         text NOT NULL CHECK (kind IN
        ('turn_assigned', 'review_ready', 'run_failed', 'comment_created')),
    issue_id     uuid REFERENCES issues(id) ON DELETE CASCADE,
    comment_id   uuid REFERENCES issue_comments(id) ON DELETE CASCADE,
    actor_kind   text NOT NULL CHECK (actor_kind IN ('user', 'agent', 'system')),
    actor_id     uuid,
    read_at      timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX notifications_user_idx ON notifications (user_id, read_at, created_at DESC, id DESC);
CREATE INDEX notifications_dedupe_idx
    ON notifications (user_id, kind, issue_id, created_at DESC)
    WHERE read_at IS NULL;

-- User-level SSE reuses the outbox sequence for Last-Event-ID replay.
ALTER TABLE outbox_events ADD COLUMN user_id uuid REFERENCES users(id) ON DELETE CASCADE;
CREATE INDEX outbox_user_id_idx ON outbox_events (user_id, id) WHERE user_id IS NOT NULL;
