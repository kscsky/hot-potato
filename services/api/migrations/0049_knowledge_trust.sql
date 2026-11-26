ALTER TABLE knowledge_entries
    ADD COLUMN index_status text NOT NULL DEFAULT 'pending'
        CHECK (index_status IN ('disabled', 'pending', 'indexing', 'indexed', 'failed')),
    ADD COLUMN index_error text,
    ADD COLUMN index_model text NOT NULL DEFAULT '',
    ADD COLUMN index_dims integer NOT NULL DEFAULT 0,
    ADD COLUMN index_chunks integer NOT NULL DEFAULT 0,
    ADD COLUMN embedded_chunks integer NOT NULL DEFAULT 0,
    ADD COLUMN indexed_at timestamptz;

ALTER TABLE runs ADD COLUMN knowledge_retrieval jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE agent_invocations ADD COLUMN knowledge_retrieval jsonb NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE run_citations
    ADD COLUMN semantic_score double precision,
    ADD COLUMN keyword_score double precision,
    ADD COLUMN rrf_score double precision NOT NULL DEFAULT 0,
    ADD COLUMN review_state text NOT NULL DEFAULT 'unreviewed'
        CHECK (review_state IN ('unreviewed', 'aligned', 'context_only')),
    ADD COLUMN reviewed_by uuid REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN reviewed_at timestamptz;

WITH chunk_counts AS (
    SELECT entry_id, count(*)::int AS total FROM knowledge_chunks GROUP BY entry_id
), embedding_counts AS (
    SELECT em.entry_id, em.model, em.dims, count(DISTINCT em.chunk_id)::int AS embedded,
           max(em.updated_at) AS latest_at,
           (array_agg(em.error ORDER BY em.updated_at DESC))[1] AS latest_error
    FROM knowledge_embeddings em
    WHERE em.status = 'indexed'
    GROUP BY em.entry_id, em.model, em.dims
), latest_embeddings AS (
    SELECT DISTINCT ON (entry_id) * FROM embedding_counts ORDER BY entry_id, latest_at DESC
)
UPDATE knowledge_entries e
SET index_chunks = COALESCE(cc.total, 0),
    embedded_chunks = COALESCE(le.embedded, 0),
    index_model = COALESCE(le.model, ''),
    index_dims = COALESCE(le.dims, 0),
    indexed_at = le.latest_at,
    index_status = CASE
        WHEN le.embedded > 0 THEN 'indexed'
        WHEN e.published_at IS NOT NULL THEN 'pending'
        ELSE 'disabled'
    END
FROM chunk_counts cc
LEFT JOIN latest_embeddings le ON le.entry_id = cc.entry_id
WHERE cc.entry_id = e.id;

CREATE INDEX knowledge_entries_index_status_idx
    ON knowledge_entries (workspace_id, index_status, updated_at DESC);
