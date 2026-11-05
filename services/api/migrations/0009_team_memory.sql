CREATE TABLE knowledge_entries (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    title        text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 160),
    body         text NOT NULL CHECK (char_length(body) BETWEEN 1 AND 20000),
    source_kind  text NOT NULL CHECK (source_kind IN ('manual', 'issue', 'run')),
    source_issue_id uuid REFERENCES issues(id) ON DELETE SET NULL,
    source_run_id   uuid REFERENCES runs(id) ON DELETE SET NULL,
    created_by   uuid REFERENCES users(id) ON DELETE SET NULL,
    archived_at  timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX knowledge_entries_workspace_idx ON knowledge_entries (workspace_id, created_at DESC);

CREATE TABLE knowledge_chunks (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    entry_id     uuid NOT NULL REFERENCES knowledge_entries(id) ON DELETE CASCADE,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    position     integer NOT NULL,
    content      text NOT NULL,
    search       tsvector NOT NULL,
    UNIQUE (entry_id, position)
);
CREATE INDEX knowledge_chunks_search_idx ON knowledge_chunks USING GIN (search);
CREATE INDEX knowledge_chunks_workspace_idx ON knowledge_chunks (workspace_id);

CREATE TABLE run_citations (
    run_id     uuid NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    entry_id   uuid NOT NULL REFERENCES knowledge_entries(id) ON DELETE CASCADE,
    chunk_id   uuid REFERENCES knowledge_chunks(id) ON DELETE SET NULL,
    label      text NOT NULL DEFAULT '',
    score      real NOT NULL DEFAULT 0,
    cited      boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (run_id, entry_id)
);

ALTER TABLE issues ADD COLUMN knowledge_disabled boolean NOT NULL DEFAULT false;
ALTER TABLE issues ADD COLUMN knowledge_injected_at timestamptz;
ALTER TABLE runs ADD COLUMN knowledge_note text NOT NULL DEFAULT '';
