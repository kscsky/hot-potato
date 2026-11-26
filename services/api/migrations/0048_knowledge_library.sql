ALTER TABLE knowledge_entries
    ADD COLUMN published_at timestamptz,
    ADD COLUMN kind text NOT NULL DEFAULT 'lesson'
        CHECK (kind IN ('convention', 'domain', 'release', 'lesson', 'incident'));

UPDATE knowledge_entries SET published_at = created_at WHERE published_at IS NULL;
CREATE INDEX knowledge_entries_workspace_status_idx
    ON knowledge_entries (workspace_id, published_at, archived_at, updated_at DESC);

ALTER TABLE knowledge_embeddings DROP CONSTRAINT knowledge_embeddings_pkey;
ALTER TABLE knowledge_embeddings
    ADD PRIMARY KEY (chunk_id, model, dims);

CREATE TABLE knowledge_model_profiles (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id       uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    provider           text NOT NULL CHECK (provider IN ('aliyun', 'openai', 'custom')),
    base_url           text NOT NULL,
    model              text NOT NULL,
    dims               integer NOT NULL CHECK (dims BETWEEN 1 AND 32768),
    api_key_ciphertext text NOT NULL,
    api_key_hint       text NOT NULL DEFAULT '',
    active             boolean NOT NULL DEFAULT false,
    last_tested_at     timestamptz,
    last_test_error    text,
    created_by         uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, base_url, model, dims)
);
CREATE UNIQUE INDEX knowledge_model_one_active_idx
    ON knowledge_model_profiles (workspace_id) WHERE active;

ALTER TABLE knowledge_reindex_jobs
    ADD COLUMN profile_id uuid REFERENCES knowledge_model_profiles(id) ON DELETE SET NULL,
    ADD COLUMN activate_on_complete boolean NOT NULL DEFAULT false;

ALTER TABLE agent_invocations
    ADD COLUMN knowledge_note text NOT NULL DEFAULT '';
