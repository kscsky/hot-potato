package store

import (
	"context"
	"encoding/json"
	"time"

	"hotpotato/api/internal/domain"
)

type KnowledgeChunk struct {
	ID          string
	EntryID     string
	WorkspaceID string
	Title       string
	Content     string
}

type EmbeddingRow struct {
	ChunkID   string
	EntryID   string
	Title     string
	Content   string
	Vector    []float32
	Status    string
	CreatedAt time.Time
}

func (s *Store) KnowledgeChunksForIndex(
	ctx context.Context, db DB, workspaceID string, entryIDs []string,
) ([]KnowledgeChunk, error) {
	query := `
		SELECT c.id::text, c.entry_id::text, c.workspace_id::text, e.title, c.content
		FROM knowledge_chunks c
		JOIN knowledge_entries e ON e.id = c.entry_id
		WHERE c.workspace_id = $1::uuid AND e.published_at IS NOT NULL AND e.archived_at IS NULL`
	args := []any{workspaceID}
	if len(entryIDs) > 0 {
		query += ` AND c.entry_id = ANY($2::uuid[])`
		args = append(args, entryIDs)
	}
	query += ` ORDER BY c.entry_id, c.position`
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []KnowledgeChunk{}
	for rows.Next() {
		var chunk KnowledgeChunk
		if err := rows.Scan(&chunk.ID, &chunk.EntryID, &chunk.WorkspaceID, &chunk.Title, &chunk.Content); err != nil {
			return nil, err
		}
		items = append(items, chunk)
	}
	return items, rows.Err()
}

func (s *Store) UpsertKnowledgeEmbedding(
	ctx context.Context, db DB,
	chunk KnowledgeChunk, model string, vector []float32, indexErr string,
) error {
	status := "indexed"
	if indexErr != "" {
		status = "failed"
	}
	payload, err := json.Marshal(vector)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		INSERT INTO knowledge_embeddings (
			chunk_id, entry_id, workspace_id, model, dims, embedding, status, error
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6::jsonb, $7, NULLIF($8, ''))
		ON CONFLICT (chunk_id, model, dims) DO UPDATE
		SET entry_id = EXCLUDED.entry_id, workspace_id = EXCLUDED.workspace_id,
		    embedding = CASE WHEN EXCLUDED.status = 'failed' AND knowledge_embeddings.status = 'indexed'
		                     THEN knowledge_embeddings.embedding ELSE EXCLUDED.embedding END,
		    status = CASE WHEN EXCLUDED.status = 'failed' AND knowledge_embeddings.status = 'indexed'
		                  THEN 'indexed' ELSE EXCLUDED.status END,
		    error = EXCLUDED.error, updated_at = now()
	`, chunk.ID, chunk.EntryID, chunk.WorkspaceID, model, len(vector),
		string(payload), status, indexErr)
	return err
}

func (s *Store) ListWorkspaceEmbeddings(
	ctx context.Context, db DB, workspaceID, model string, dims int,
) ([]EmbeddingRow, error) {
	rows, err := db.Query(ctx, `
		SELECT em.chunk_id::text, em.entry_id::text, e.title, c.content,
		       em.embedding, em.status, e.created_at
		FROM knowledge_embeddings em
		JOIN knowledge_chunks c ON c.id = em.chunk_id
		JOIN knowledge_entries e ON e.id = em.entry_id
		WHERE em.workspace_id = $1::uuid AND em.status = 'indexed'
		  AND em.model = $2 AND em.dims = $3
		  AND e.published_at IS NOT NULL AND e.archived_at IS NULL
	`, workspaceID, model, dims)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []EmbeddingRow{}
	for rows.Next() {
		var item EmbeddingRow
		var raw []byte
		if err := rows.Scan(
			&item.ChunkID, &item.EntryID, &item.Title, &item.Content,
			&raw, &item.Status, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(raw, &item.Vector)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) KnowledgeEmbeddingStatus(
	ctx context.Context, db DB, workspaceID, model string, dims int,
) (domain.EmbeddingStatus, error) {
	status := domain.EmbeddingStatus{Model: model, Dims: dims}
	var total int
	if err := db.QueryRow(ctx, `
		SELECT
		    (SELECT count(*) FROM knowledge_chunks c
		     JOIN knowledge_entries e ON e.id = c.entry_id
		     WHERE c.workspace_id = $1::uuid
		       AND e.published_at IS NOT NULL AND e.archived_at IS NULL)::int,
		    (SELECT count(*) FROM knowledge_embeddings em
		     JOIN knowledge_entries e ON e.id = em.entry_id
		     WHERE em.workspace_id = $1::uuid AND em.status = 'indexed'
		       AND em.model = $2 AND em.dims = $3
		       AND e.published_at IS NOT NULL AND e.archived_at IS NULL)::int,
		    (SELECT count(*) FROM knowledge_embeddings em
		     JOIN knowledge_entries e ON e.id = em.entry_id
		     WHERE em.workspace_id = $1::uuid AND em.status = 'failed'
		       AND em.model = $2 AND em.dims = $3
		       AND e.published_at IS NOT NULL AND e.archived_at IS NULL)::int
	`, workspaceID, model, dims).Scan(
		&total, &status.Indexed, &status.Failed,
	); err != nil {
		return domain.EmbeddingStatus{}, err
	}
	pending := total - status.Indexed - status.Failed
	if pending < 0 {
		pending = 0
	}
	status.Pending = pending
	return status, nil
}

func (s *Store) CreateReindexJob(
	ctx context.Context, db DB, workspaceID, model, createdBy string,
	profileID *string, activate bool,
) (domain.ReindexJob, error) {
	var id string
	err := db.QueryRow(ctx, `
		INSERT INTO knowledge_reindex_jobs (
			workspace_id, model, created_by, profile_id, activate_on_complete
		)
		VALUES ($1::uuid, $2, NULLIF($3, '')::uuid, $4::uuid, $5)
		RETURNING id::text
	`, workspaceID, model, createdBy, profileID, activate).Scan(&id)
	if err != nil {
		return domain.ReindexJob{}, err
	}
	return s.ReindexJobByID(ctx, db, workspaceID, id)
}

func (s *Store) ReindexJobByID(
	ctx context.Context, db DB, workspaceID, jobID string,
) (domain.ReindexJob, error) {
	var job domain.ReindexJob
	var errText, profileID string
	err := db.QueryRow(ctx, `
		SELECT id::text, workspace_id::text, COALESCE(profile_id::text, ''),
		       status, total, processed, failed, model, activate_on_complete,
		       COALESCE(error, ''), created_at, finished_at
		FROM knowledge_reindex_jobs
		WHERE id = $1::uuid AND workspace_id = $2::uuid
	`, jobID, workspaceID).Scan(
		&job.ID, &job.WorkspaceID, &profileID, &job.Status, &job.Total, &job.Processed,
		&job.Failed, &job.Model, &job.ActivateOnComplete, &errText, &job.CreatedAt, &job.FinishedAt,
	)
	if profileID != "" {
		job.ProfileID = &profileID
	}
	job.Error = errText
	return job, err
}

func (s *Store) LatestReindexJob(
	ctx context.Context, db DB, workspaceID string,
) (domain.ReindexJob, error) {
	var job domain.ReindexJob
	var errText, profileID string
	err := db.QueryRow(ctx, `
		SELECT id::text, workspace_id::text, COALESCE(profile_id::text, ''),
		       status, total, processed, failed, model, activate_on_complete,
		       COALESCE(error, ''), created_at, finished_at
		FROM knowledge_reindex_jobs
		WHERE workspace_id = $1::uuid
		ORDER BY created_at DESC, id DESC LIMIT 1
	`, workspaceID).Scan(
		&job.ID, &job.WorkspaceID, &profileID, &job.Status, &job.Total, &job.Processed,
		&job.Failed, &job.Model, &job.ActivateOnComplete, &errText, &job.CreatedAt, &job.FinishedAt,
	)
	if profileID != "" {
		job.ProfileID = &profileID
	}
	job.Error = errText
	return job, err
}

func (s *Store) UpdateReindexJob(
	ctx context.Context, db DB, jobID, status string, total, processed, failed int, jobErr string,
) error {
	_, err := db.Exec(ctx, `
		UPDATE knowledge_reindex_jobs
		SET status = $2, total = $3, processed = $4, failed = $5,
		    error = NULLIF($6, ''),
		    finished_at = CASE WHEN $2 IN ('done', 'failed') THEN now() ELSE finished_at END
		WHERE id = $1::uuid
	`, jobID, status, total, processed, failed, jobErr)
	return err
}
