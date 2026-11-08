package service

import (
	"context"
	"fmt"
	"sort"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

const reindexBatchSize = 32

type MemoryIndex struct {
	Store    *store.Store
	Embedder Embedder
}

func NewMemoryIndex(st *store.Store) *MemoryIndex {
	return &MemoryIndex{Store: st}
}

func (m *MemoryIndex) Enabled() bool {
	return m != nil && m.Embedder != nil
}

func (m *MemoryIndex) IndexEntry(
	ctx context.Context, workspaceID, entryID string,
) error {
	if !m.Enabled() {
		return nil
	}
	chunks, err := m.Store.KnowledgeChunksForIndex(
		ctx, m.Store.Pool, workspaceID, []string{entryID},
	)
	if err != nil {
		return err
	}
	if len(chunks) == 0 {
		return nil
	}
	texts := make([]string, 0, len(chunks))
	for _, chunk := range chunks {
		texts = append(texts, chunk.Content)
	}
	vectors, embedErr := m.Embedder.Embed(ctx, texts)
	for index, chunk := range chunks {
		if embedErr != nil || index >= len(vectors) {
			_ = m.Store.UpsertKnowledgeEmbedding(
				ctx, m.Store.Pool, chunk, m.Embedder.Model(),
				make([]float32, m.Embedder.Dimensions()), embedErr.Error(),
			)
			continue
		}
		if err := m.Store.UpsertKnowledgeEmbedding(
			ctx, m.Store.Pool, chunk, m.Embedder.Model(), vectors[index], "",
		); err != nil {
			return err
		}
	}
	return embedErr
}

func (m *MemoryIndex) Status(
	ctx context.Context, workspaceID string,
) (domain.EmbeddingStatus, error) {
	if !m.Enabled() {
		return domain.EmbeddingStatus{Model: "disabled"}, nil
	}
	status, err := m.Store.KnowledgeEmbeddingStatus(
		ctx, m.Store.Pool, workspaceID, m.Embedder.Model(), m.Embedder.Dimensions(),
	)
	if err != nil {
		return domain.EmbeddingStatus{}, apperr.Cause(err)
	}
	return status, nil
}

func (m *MemoryIndex) Search(
	ctx context.Context, workspaceID, query string, limit int,
) ([]domain.KnowledgeEntry, error) {
	if !m.Enabled() {
		return nil, fmt.Errorf("semantic memory is disabled")
	}
	vectors, err := m.Embedder.Embed(ctx, []string{query})
	if err != nil || len(vectors) != 1 {
		if err == nil {
			err = fmt.Errorf("embedding provider returned no query vector")
		}
		return nil, err
	}
	queryVector := vectors[0]
	rows, err := m.Store.ListWorkspaceEmbeddings(
		ctx, m.Store.Pool, workspaceID,
		m.Embedder.Model(), m.Embedder.Dimensions(),
	)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	if len(rows) == 0 {
		return []domain.KnowledgeEntry{}, nil
	}
	type scored struct {
		entryID string
		score   float64
	}
	scores := make([]scored, 0, len(rows))
	seenChunk := map[string]bool{}
	for _, row := range rows {
		if len(row.Vector) != m.Embedder.Dimensions() || seenChunk[row.ChunkID] {
			continue
		}
		seenChunk[row.ChunkID] = true
		scores = append(scores, scored{
			entryID: row.EntryID, score: cosine(queryVector, row.Vector),
		})
	}
	sort.Slice(scores, func(i, j int) bool { return scores[i].score > scores[j].score })
	seenEntry := map[string]bool{}
	entries := []domain.KnowledgeEntry{}
	for _, item := range scores {
		if item.score <= 0 || seenEntry[item.entryID] {
			continue
		}
		seenEntry[item.entryID] = true
		entry, err := m.Store.KnowledgeEntryByID(
			ctx, m.Store.Pool, workspaceID, item.entryID,
		)
		if err != nil {
			if store.IsNotFound(err) {
				continue
			}
			return nil, apperr.Cause(err)
		}
		entries = append(entries, entry)
		if len(entries) >= limit {
			break
		}
	}
	return entries, nil
}

func (m *MemoryIndex) StartReindex(
	ctx context.Context, workspaceID, actorID string, entryIDs []string,
) (domain.ReindexJob, error) {
	if !m.Enabled() {
		return domain.ReindexJob{}, apperr.New(503, "semantic_memory_disabled", "语义索引未启用。")
	}
	job, err := m.Store.CreateReindexJob(
		ctx, m.Store.Pool, workspaceID, m.Embedder.Model(), actorID,
	)
	if err != nil {
		return domain.ReindexJob{}, apperr.Cause(err)
	}
	go m.runReindexJob(job.ID, workspaceID, entryIDs)
	return job, nil
}

func (m *MemoryIndex) GetJob(
	ctx context.Context, workspaceID, jobID string,
) (domain.ReindexJob, error) {
	job, err := m.Store.ReindexJobByID(ctx, m.Store.Pool, workspaceID, jobID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.ReindexJob{}, apperr.NotFound("reindex_not_found", "找不到重建任务")
		}
		return domain.ReindexJob{}, apperr.Cause(err)
	}
	return job, nil
}

func (m *MemoryIndex) runReindexJob(jobID, workspaceID string, entryIDs []string) {
	if !m.Enabled() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	chunks, err := m.Store.KnowledgeChunksForIndex(ctx, m.Store.Pool, workspaceID, entryIDs)
	if err != nil {
		_ = m.Store.UpdateReindexJob(ctx, m.Store.Pool, jobID, "failed", 0, 0, 0, err.Error())
		return
	}
	total := len(chunks)
	_ = m.Store.UpdateReindexJob(ctx, m.Store.Pool, jobID, "running", total, 0, 0, "")
	processed, failed := 0, 0
	for start := 0; start < len(chunks); start += reindexBatchSize {
		end := start + reindexBatchSize
		if end > len(chunks) {
			end = len(chunks)
		}
		batch := chunks[start:end]
		texts := make([]string, 0, len(batch))
		for _, chunk := range batch {
			texts = append(texts, chunk.Content)
		}
		vectors, embedErr := m.Embedder.Embed(ctx, texts)
		for index, chunk := range batch {
			if embedErr != nil || index >= len(vectors) {
				_ = m.Store.UpsertKnowledgeEmbedding(
					ctx, m.Store.Pool, chunk, m.Embedder.Model(),
					make([]float32, m.Embedder.Dimensions()), embedErr.Error(),
				)
				failed++
			} else if err := m.Store.UpsertKnowledgeEmbedding(
				ctx, m.Store.Pool, chunk, m.Embedder.Model(), vectors[index], "",
			); err != nil {
				failed++
			}
			processed++
		}
		_ = m.Store.UpdateReindexJob(
			ctx, m.Store.Pool, jobID, "running", total, processed, failed, "",
		)
	}
	status := "done"
	jobErr := ""
	if failed > 0 && processed == failed {
		status = "failed"
		jobErr = fmt.Sprintf("%d chunks failed", failed)
	}
	_ = m.Store.UpdateReindexJob(ctx, m.Store.Pool, jobID, status, total, processed, failed, jobErr)
}

func cosine(left, right []float32) float64 {
	if len(left) != len(right) || len(left) == 0 {
		return 0
	}
	var score float64
	for index := range left {
		score += float64(left[index] * right[index])
	}
	return score
}
