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
	Resolver EmbedderResolver
}

func NewMemoryIndex(st *store.Store) *MemoryIndex {
	return &MemoryIndex{Store: st}
}

func (m *MemoryIndex) Enabled() bool {
	return m != nil && (m.Embedder != nil || m.Resolver != nil)
}

func (m *MemoryIndex) embedderForWorkspace(
	ctx context.Context, workspaceID string,
) (Embedder, error) {
	if m.Resolver != nil {
		embedder, err := m.Resolver.EmbedderForWorkspace(ctx, workspaceID)
		if err != nil {
			return nil, err
		}
		if embedder != nil {
			return embedder, nil
		}
	}
	return m.Embedder, nil
}

func (m *MemoryIndex) IndexEntry(
	ctx context.Context, workspaceID, entryID string,
) error {
	embedder, err := m.embedderForWorkspace(ctx, workspaceID)
	if err != nil {
		_ = m.Store.FailKnowledgeIndex(ctx, workspaceID, entryID, err)
		return err
	}
	if embedder == nil {
		return m.Store.DisableKnowledgeIndex(ctx, workspaceID, entryID)
	}
	chunks, err := m.Store.KnowledgeChunksForIndex(
		ctx, m.Store.Pool, workspaceID, []string{entryID},
	)
	if err != nil {
		_ = m.Store.FailKnowledgeIndex(ctx, workspaceID, entryID, err)
		return err
	}
	if len(chunks) == 0 {
		return m.Store.DisableKnowledgeIndex(ctx, workspaceID, entryID)
	}
	if err := m.Store.BeginKnowledgeIndex(
		ctx, workspaceID, entryID, embedder.Model(), embedder.Dimensions(), len(chunks),
	); err != nil {
		return err
	}
	texts := make([]string, 0, len(chunks))
	for _, chunk := range chunks {
		texts = append(texts, chunk.Title+"\n"+chunk.Content)
	}
	vectors, embedErr := embedder.Embed(ctx, texts)
	if embedErr == nil && len(vectors) != len(chunks) {
		embedErr = fmt.Errorf("embedding provider returned %d vectors for %d chunks", len(vectors), len(chunks))
	}
	for index, chunk := range chunks {
		if embedErr != nil {
			_ = m.Store.UpsertKnowledgeEmbedding(
				ctx, m.Store.Pool, chunk, embedder.Model(),
				make([]float32, embedder.Dimensions()), embedErr.Error(),
			)
			continue
		}
		if err := m.Store.UpsertKnowledgeEmbedding(
			ctx, m.Store.Pool, chunk, embedder.Model(), vectors[index], "",
		); err != nil {
			_ = m.Store.FailKnowledgeIndex(ctx, workspaceID, entryID, err)
			return err
		}
	}
	if err := m.Store.FinishKnowledgeIndex(
		ctx, workspaceID, entryID, embedder.Model(), embedder.Dimensions(), embedErr,
	); err != nil {
		return err
	}
	return embedErr
}

func (m *MemoryIndex) Status(
	ctx context.Context, workspaceID string,
) (domain.EmbeddingStatus, error) {
	embedder, err := m.embedderForWorkspace(ctx, workspaceID)
	if err != nil {
		return domain.EmbeddingStatus{}, apperr.Cause(err)
	}
	if embedder == nil {
		return domain.EmbeddingStatus{Model: "disabled"}, nil
	}
	status, err := m.Store.KnowledgeEmbeddingStatus(
		ctx, m.Store.Pool, workspaceID, embedder.Model(), embedder.Dimensions(),
	)
	if err != nil {
		return domain.EmbeddingStatus{}, apperr.Cause(err)
	}
	status.Source = "environment"
	if profile, profileErr := m.Store.ActiveKnowledgeModelProfile(
		ctx, m.Store.Pool, workspaceID,
	); profileErr == nil && profile.Model == embedder.Model() && profile.Dims == embedder.Dimensions() {
		status.Source = "workspace"
	}
	return status, nil
}

func (m *MemoryIndex) Search(
	ctx context.Context, workspaceID, query string, limit int,
) ([]domain.KnowledgeEntry, error) {
	hits, err := m.SearchHits(ctx, workspaceID, query, limit)
	if err != nil {
		return nil, err
	}
	entries := make([]domain.KnowledgeEntry, 0, len(hits))
	for _, hit := range hits {
		entry, err := m.Store.KnowledgeEntryByID(
			ctx, m.Store.Pool, workspaceID, hit.EntryID,
		)
		if err != nil {
			if store.IsNotFound(err) {
				continue
			}
			return nil, apperr.Cause(err)
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func (m *MemoryIndex) SearchHits(
	ctx context.Context, workspaceID, query string, limit int,
) ([]domain.KnowledgeHit, error) {
	embedder, err := m.embedderForWorkspace(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	if embedder == nil {
		return nil, fmt.Errorf("semantic memory is disabled")
	}
	vectors, err := embedder.Embed(ctx, []string{query})
	if err != nil || len(vectors) != 1 {
		if err == nil {
			err = fmt.Errorf("embedding provider returned no query vector")
		}
		return nil, err
	}
	queryVector := vectors[0]
	rows, err := m.Store.ListWorkspaceEmbeddings(
		ctx, m.Store.Pool, workspaceID,
		embedder.Model(), embedder.Dimensions(),
	)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	if len(rows) == 0 {
		return []domain.KnowledgeHit{}, nil
	}
	type scored struct {
		row   store.EmbeddingRow
		score float64
	}
	scores := make([]scored, 0, len(rows))
	seenChunk := map[string]bool{}
	for _, row := range rows {
		if len(row.Vector) != embedder.Dimensions() || seenChunk[row.ChunkID] {
			continue
		}
		seenChunk[row.ChunkID] = true
		scores = append(scores, scored{row: row, score: cosine(queryVector, row.Vector)})
	}
	sort.Slice(scores, func(i, j int) bool {
		if scores[i].score == scores[j].score {
			return scores[i].row.CreatedAt.After(scores[j].row.CreatedAt)
		}
		return scores[i].score > scores[j].score
	})
	seenEntry := map[string]bool{}
	hits := []domain.KnowledgeHit{}
	for _, item := range scores {
		if item.score <= 0 || seenEntry[item.row.EntryID] {
			continue
		}
		seenEntry[item.row.EntryID] = true
		hits = append(hits, domain.KnowledgeHit{
			EntryID: item.row.EntryID, ChunkID: item.row.ChunkID,
			Title: item.row.Title, Content: item.row.Content,
			Score: item.score, CreatedAt: item.row.CreatedAt,
		})
		if len(hits) >= limit {
			break
		}
	}
	return hits, nil
}

func (m *MemoryIndex) StartReindex(
	ctx context.Context, workspaceID, actorID string, entryIDs []string,
) (domain.ReindexJob, error) {
	embedder, err := m.embedderForWorkspace(ctx, workspaceID)
	if err != nil {
		return domain.ReindexJob{}, apperr.Cause(err)
	}
	return m.startReindex(ctx, workspaceID, actorID, entryIDs, embedder, nil, false)
}

func (m *MemoryIndex) StartReindexProfile(
	ctx context.Context, workspaceID, actorID, profileID string,
) (domain.ReindexJob, error) {
	resolver, ok := m.Resolver.(interface {
		EmbedderForProfile(context.Context, string, string) (Embedder, error)
	})
	if !ok {
		return domain.ReindexJob{}, apperr.New(503, "semantic_memory_disabled", "工作区模型配置未启用。")
	}
	embedder, err := resolver.EmbedderForProfile(ctx, workspaceID, profileID)
	if err != nil {
		return domain.ReindexJob{}, err
	}
	return m.startReindex(ctx, workspaceID, actorID, nil, embedder, &profileID, true)
}

func (m *MemoryIndex) startReindex(
	ctx context.Context, workspaceID, actorID string, entryIDs []string,
	embedder Embedder, profileID *string, activate bool,
) (domain.ReindexJob, error) {
	if embedder == nil {
		return domain.ReindexJob{}, apperr.New(503, "semantic_memory_disabled", "语义索引未启用。")
	}
	job, err := m.Store.CreateReindexJob(
		ctx, m.Store.Pool, workspaceID, embedder.Model(), actorID, profileID, activate,
	)
	if err != nil {
		return domain.ReindexJob{}, apperr.Cause(err)
	}
	go m.runReindexJob(job, embedder, entryIDs)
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

func (m *MemoryIndex) LatestJob(
	ctx context.Context, workspaceID string,
) (*domain.ReindexJob, error) {
	job, err := m.Store.LatestReindexJob(ctx, m.Store.Pool, workspaceID)
	if err != nil {
		if store.IsNotFound(err) {
			return nil, nil
		}
		return nil, apperr.Cause(err)
	}
	return &job, nil
}

func (m *MemoryIndex) runReindexJob(
	job domain.ReindexJob, embedder Embedder, entryIDs []string,
) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	chunks, err := m.Store.KnowledgeChunksForIndex(ctx, m.Store.Pool, job.WorkspaceID, entryIDs)
	if err != nil {
		_ = m.Store.UpdateReindexJob(ctx, m.Store.Pool, job.ID, "failed", 0, 0, 0, err.Error())
		return
	}
	total := len(chunks)
	_ = m.Store.UpdateReindexJob(ctx, m.Store.Pool, job.ID, "running", total, 0, 0, "")
	processed, failed := 0, 0
	status := "done"
	jobErr := ""
	entryErrors := map[string]error{}
	for _, chunk := range chunks {
		if _, ok := entryErrors[chunk.EntryID]; !ok {
			entryErrors[chunk.EntryID] = nil
		}
	}
	for start := 0; start < len(chunks); start += reindexBatchSize {
		end := start + reindexBatchSize
		if end > len(chunks) {
			end = len(chunks)
		}
		batch := chunks[start:end]
		texts := make([]string, 0, len(batch))
		for _, chunk := range batch {
			texts = append(texts, chunk.Title+"\n"+chunk.Content)
		}
		vectors, embedErr := embedder.Embed(ctx, texts)
		if embedErr == nil && len(vectors) != len(batch) {
			embedErr = fmt.Errorf("embedding provider returned %d vectors for %d chunks", len(vectors), len(batch))
		}
		for index, chunk := range batch {
			if embedErr != nil {
				entryErrors[chunk.EntryID] = embedErr
				_ = m.Store.UpsertKnowledgeEmbedding(
					ctx, m.Store.Pool, chunk, embedder.Model(),
					make([]float32, embedder.Dimensions()), embedErr.Error(),
				)
				failed++
			} else if err := m.Store.UpsertKnowledgeEmbedding(
				ctx, m.Store.Pool, chunk, embedder.Model(), vectors[index], "",
			); err != nil {
				entryErrors[chunk.EntryID] = err
				failed++
			}
			processed++
		}
		_ = m.Store.UpdateReindexJob(
			ctx, m.Store.Pool, job.ID, "running", total, processed, failed, "",
		)
	}
	for entryID, indexErr := range entryErrors {
		_ = m.Store.FinishKnowledgeIndex(
			ctx, job.WorkspaceID, entryID, embedder.Model(), embedder.Dimensions(), indexErr,
		)
	}
	if failed > 0 {
		status = "failed"
		jobErr = fmt.Sprintf("%d chunks failed", failed)
	}
	if status == "done" && job.ActivateOnComplete && job.ProfileID != nil {
		if err := m.Store.ActivateKnowledgeModelProfile(ctx, job.WorkspaceID, *job.ProfileID); err != nil {
			status = "failed"
			jobErr = err.Error()
		}
	}
	_ = m.Store.UpdateReindexJob(ctx, m.Store.Pool, job.ID, status, total, processed, failed, jobErr)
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
