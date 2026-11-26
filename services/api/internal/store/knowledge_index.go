package store

import (
	"context"
)

func (s *Store) BeginKnowledgeIndex(
	ctx context.Context, workspaceID, entryID, model string, dims, chunks int,
) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE knowledge_entries
		SET index_status = 'indexing', index_error = NULL,
		    index_model = $3, index_dims = $4, index_chunks = $5
		WHERE workspace_id = $1::uuid AND id = $2::uuid
	`, workspaceID, entryID, model, dims, chunks)
	return err
}

func (s *Store) DisableKnowledgeIndex(ctx context.Context, workspaceID, entryID string) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE knowledge_entries
		SET index_status = 'disabled', index_error = NULL
		WHERE workspace_id = $1::uuid AND id = $2::uuid
	`, workspaceID, entryID)
	return err
}

func (s *Store) FinishKnowledgeIndex(
	ctx context.Context, workspaceID, entryID, model string, dims int, indexErr error,
) error {
	var chunks, embedded int
	if err := s.Pool.QueryRow(ctx, `
		SELECT
			(SELECT count(*)::int FROM knowledge_chunks c
			 WHERE c.entry_id = $2::uuid AND c.workspace_id = $1::uuid),
			(SELECT count(DISTINCT em.chunk_id)::int
			 FROM knowledge_embeddings em
			 JOIN knowledge_chunks c ON c.id = em.chunk_id
			 WHERE em.entry_id = $2::uuid AND em.workspace_id = $1::uuid
			   AND em.model = $3 AND em.dims = $4 AND em.status = 'indexed')
	`, workspaceID, entryID, model, dims).Scan(&chunks, &embedded); err != nil {
		return err
	}
	status := "failed"
	if embedded > 0 {
		status = "indexed"
	}
	errorText := ""
	if indexErr != nil {
		errorText = indexErr.Error()
	}
	_, err := s.Pool.Exec(ctx, `
		UPDATE knowledge_entries
		SET index_status = $5, index_error = NULLIF($6, ''),
		    index_model = $3, index_dims = $4, index_chunks = $7, embedded_chunks = $8,
		    indexed_at = CASE WHEN $5 = 'indexed' AND $6 = '' THEN now() ELSE indexed_at END
		WHERE workspace_id = $1::uuid AND id = $2::uuid
	`, workspaceID, entryID, model, dims, status, errorText, chunks, embedded)
	return err
}

func (s *Store) FailKnowledgeIndex(
	ctx context.Context, workspaceID, entryID string, indexErr error,
) error {
	errorText := ""
	if indexErr != nil {
		errorText = indexErr.Error()
	}
	_, err := s.Pool.Exec(ctx, `
		UPDATE knowledge_entries
		SET index_status = CASE WHEN embedded_chunks > 0 THEN 'indexed' ELSE 'failed' END,
		    index_error = NULLIF($3, '')
		WHERE workspace_id = $1::uuid AND id = $2::uuid
	`, workspaceID, entryID, errorText)
	return err
}
