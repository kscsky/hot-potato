CREATE TABLE IF NOT EXISTS knowledge_embeddings (
    chunk_id     uuid PRIMARY KEY REFERENCES knowledge_chunks(id) ON DELETE CASCADE,
    entry_id     uuid NOT NULL REFERENCES knowledge_entries(id) ON DELETE CASCADE,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    model        text NOT NULL,
    dims         integer NOT NULL,
    embedding    jsonb NOT NULL,
    status       text NOT NULL DEFAULT 'indexed'
                 CHECK (status IN ('indexed', 'failed')),
    error        text,
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS knowledge_embeddings_workspace_idx
    ON knowledge_embeddings (workspace_id, status);

CREATE TABLE IF NOT EXISTS knowledge_reindex_jobs (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    status       text NOT NULL DEFAULT 'queued'
                 CHECK (status IN ('queued', 'running', 'done', 'failed')),
    total        integer NOT NULL DEFAULT 0,
    processed    integer NOT NULL DEFAULT 0,
    failed       integer NOT NULL DEFAULT 0,
    model        text NOT NULL,
    error        text,
    created_by   uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    finished_at  timestamptz
);
CREATE INDEX IF NOT EXISTS knowledge_reindex_workspace_idx
    ON knowledge_reindex_jobs (workspace_id, created_at DESC);
