package service

import (
	"context"
	"fmt"
	"hash/fnv"
	"math"
	"sort"
	"strings"
	"time"
	"unicode"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

const (
	localEmbeddingModel = "local-lexical-v1"
	localEmbeddingDims  = 256
)

type MemoryIndex struct {
	Store *store.Store
}

func NewMemoryIndex(st *store.Store) *MemoryIndex {
	return &MemoryIndex{Store: st}
}

func (m *MemoryIndex) IndexEntry(
	ctx context.Context, workspaceID, entryID string,
) error {
	chunks, err := m.Store.KnowledgeChunksForIndex(
		ctx, m.Store.Pool, workspaceID, []string{entryID},
	)
	if err != nil {
		return err
	}
	for _, chunk := range chunks {
		vector := embedLocal(chunk.Content)
		if err := m.Store.UpsertKnowledgeEmbedding(
			ctx, m.Store.Pool, chunk, localEmbeddingModel, vector, "",
		); err != nil {
			return err
		}
	}
	return nil
}

func (m *MemoryIndex) Status(
	ctx context.Context, workspaceID string,
) (domain.EmbeddingStatus, error) {
	status, err := m.Store.KnowledgeEmbeddingStatus(ctx, m.Store.Pool, workspaceID)
	if err != nil {
		return domain.EmbeddingStatus{}, apperr.Cause(err)
	}
	if status.Model == "" {
		status.Model = localEmbeddingModel
	}
	if status.Dims == 0 {
		status.Dims = localEmbeddingDims
	}
	return status, nil
}

func (m *MemoryIndex) Search(
	ctx context.Context, workspaceID, query string, limit int,
) ([]domain.KnowledgeEntry, error) {
	rows, err := m.Store.ListWorkspaceEmbeddings(ctx, m.Store.Pool, workspaceID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	if len(rows) == 0 {
		return []domain.KnowledgeEntry{}, nil
	}
	queryVector := embedLocal(query)
	type scored struct {
		entryID string
		score   float64
	}
	scores := make([]scored, 0, len(rows))
	seenChunk := map[string]bool{}
	for _, row := range rows {
		if len(row.Vector) != localEmbeddingDims || seenChunk[row.ChunkID] {
			continue
		}
		seenChunk[row.ChunkID] = true
		scores = append(scores, scored{entryID: row.EntryID, score: cosine(queryVector, row.Vector)})
	}
	sort.Slice(scores, func(i, j int) bool { return scores[i].score > scores[j].score })
	seenEntry := map[string]bool{}
	entries := []domain.KnowledgeEntry{}
	for _, item := range scores {
		if item.score <= 0 || seenEntry[item.entryID] {
			continue
		}
		seenEntry[item.entryID] = true
		entry, err := m.Store.KnowledgeEntryByID(ctx, m.Store.Pool, workspaceID, item.entryID)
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
	job, err := m.Store.CreateReindexJob(
		ctx, m.Store.Pool, workspaceID, localEmbeddingModel, actorID,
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
	for _, chunk := range chunks {
		vector := embedLocal(chunk.Content)
		if err := m.Store.UpsertKnowledgeEmbedding(
			ctx, m.Store.Pool, chunk, localEmbeddingModel, vector, "",
		); err != nil {
			failed++
		}
		processed++
		if processed%25 == 0 {
			_ = m.Store.UpdateReindexJob(
				ctx, m.Store.Pool, jobID, "running", total, processed, failed, "",
			)
		}
	}
	status := "done"
	jobErr := ""
	if failed > 0 && processed == failed {
		status = "failed"
		jobErr = fmt.Sprintf("%d chunks failed", failed)
	}
	_ = m.Store.UpdateReindexJob(ctx, m.Store.Pool, jobID, status, total, processed, failed, jobErr)
}

func embedLocal(text string) []float32 {
	vector := make([]float32, localEmbeddingDims)
	tokens := tokenizeEmbedding(text)
	for _, token := range tokens {
		hasher := fnv.New32a()
		_, _ = hasher.Write([]byte(token))
		index := int(hasher.Sum32() % localEmbeddingDims)
		vector[index] += 1
	}
	var norm float64
	for _, value := range vector {
		norm += float64(value * value)
	}
	if norm == 0 {
		return vector
	}
	norm = math.Sqrt(norm)
	for index := range vector {
		vector[index] = float32(float64(vector[index]) / norm)
	}
	return vector
}

func tokenizeEmbedding(text string) []string {
	fields := strings.FieldsFunc(strings.ToLower(text), func(value rune) bool {
		return !unicode.IsLetter(value) && !unicode.IsDigit(value)
	})
	tokens := make([]string, 0, len(fields)*3)
	for _, field := range fields {
		runes := []rune(field)
		cjk := false
		for _, value := range runes {
			if unicode.Is(unicode.Han, value) {
				cjk = true
				break
			}
		}
		if !cjk && len(runes) <= 8 {
			tokens = append(tokens, field)
			continue
		}
		if len(runes) == 1 {
			tokens = append(tokens, field)
			continue
		}
		step := 1
		if !cjk && len(runes) > 8 {
			step = 2
		}
		for index := 0; index+2 <= len(runes); index += step {
			tokens = append(tokens, string(runes[index:index+2]))
		}
	}
	return tokens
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
