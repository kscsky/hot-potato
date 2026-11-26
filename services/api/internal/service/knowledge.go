package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/redact"
	"hotpotato/api/internal/store"
)

const (
	maxKnowledgeTitle   = 160
	maxKnowledgeBody    = 20000
	knowledgeBudget     = 4000
	knowledgeHitLimit   = 5
	maxKnowledgeQuery   = 300
	knowledgeChunkMax   = 1200
	knowledgeChunkSplit = 1000
	knowledgeOverlap    = 50
)

type Knowledge struct {
	Store  *store.Store
	Memory *MemoryIndex
	Box    *SecretBox
}

func NewKnowledge(st *store.Store) *Knowledge {
	return &Knowledge{Store: st}
}

type KnowledgeListResult struct {
	Entries         []domain.KnowledgeEntry
	Counts          domain.KnowledgeCounts
	RetrievalMode   string
	EmbeddingStatus string
	Retrieval       *domain.KnowledgeRetrieval
}

type KnowledgeInput struct {
	Title     string
	Body      string
	Kind      string
	Published bool
}

type DepositInput struct {
	IssueID string
	RunID   *string
	Title   string
	Body    string
	Kind    string
}

func (k *Knowledge) List(
	ctx context.Context, workspaceID, query string, limit int, mode, status string,
) (KnowledgeListResult, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	if status == "" {
		status = "all"
	}
	if status != "all" && status != "draft" && status != "published" && status != "archived" {
		return KnowledgeListResult{}, apperr.Validation(map[string]string{
			"status": "status 只能是 all、draft、published 或 archived。",
		})
	}
	counts, err := k.Store.KnowledgeCounts(ctx, k.Store.Pool, workspaceID)
	if err != nil {
		return KnowledgeListResult{}, apperr.Cause(err)
	}
	mode = strings.TrimSpace(mode)
	if mode == "" {
		mode = "hybrid"
	}
	if mode != "keyword" && mode != "semantic" && mode != "hybrid" {
		return KnowledgeListResult{}, apperr.Validation(map[string]string{
			"mode": "mode 只能是 keyword、semantic 或 hybrid。",
		})
	}
	query = strings.TrimSpace(query)
	if query == "" {
		entries, err := k.Store.ListKnowledgeEntries(ctx, k.Store.Pool, workspaceID, status, limit)
		if err != nil {
			return KnowledgeListResult{}, apperr.Cause(err)
		}
		return KnowledgeListResult{
			Entries: entries, Counts: counts, RetrievalMode: "browse", EmbeddingStatus: k.embeddingStatus(ctx, workspaceID),
		}, nil
	}
	if status == "draft" || status == "archived" {
		return KnowledgeListResult{Entries: []domain.KnowledgeEntry{}, Counts: counts,
			RetrievalMode: "browse", EmbeddingStatus: k.embeddingStatus(ctx, workspaceID)}, nil
	}
	retrieved, err := k.searchKnowledge(ctx, workspaceID, query, mode, limit)
	if err != nil {
		return KnowledgeListResult{}, apperr.Cause(err)
	}
	entries := make([]domain.KnowledgeEntry, 0, len(retrieved.Hits))
	for _, hit := range retrieved.Hits {
		entry, err := k.Store.KnowledgeEntryByID(ctx, k.Store.Pool, workspaceID, hit.EntryID)
		if err != nil {
			if store.IsNotFound(err) {
				continue
			}
			return KnowledgeListResult{}, apperr.Cause(err)
		}
		entries = append(entries, entry)
	}
	embeddingStatus := k.embeddingStatus(ctx, workspaceID)
	if retrieved.Trace.FallbackReason == "embedding_query_failed" {
		embeddingStatus = "degraded"
	}
	return KnowledgeListResult{
		Entries: entries, Counts: counts, RetrievalMode: retrieved.Trace.EffectiveMode,
		EmbeddingStatus: embeddingStatus, Retrieval: &retrieved.Trace,
	}, nil
}

func (k *Knowledge) keywordSearch(
	ctx context.Context, workspaceID, query string, limit int,
) ([]domain.KnowledgeEntry, error) {
	searchQuery := knowledgeSearchQuery(query)
	if searchQuery == "" {
		return []domain.KnowledgeEntry{}, nil
	}
	hits, err := k.Store.SearchKnowledgeChunks(
		ctx, k.Store.Pool, workspaceID, searchQuery, limit,
	)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	seen := map[string]bool{}
	entries := []domain.KnowledgeEntry{}
	for _, hit := range hits {
		if seen[hit.EntryID] {
			continue
		}
		seen[hit.EntryID] = true
		entry, err := k.Store.KnowledgeEntryByID(ctx, k.Store.Pool, workspaceID, hit.EntryID)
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

func mergeHybrid(
	semantic, keyword []domain.KnowledgeEntry, limit int,
) []domain.KnowledgeEntry {
	const rankConstant = 60.0
	scores := map[string]float64{}
	entries := map[string]domain.KnowledgeEntry{}
	for rank, entry := range semantic {
		scores[entry.ID] += 1.0 / (rankConstant + float64(rank+1))
		entries[entry.ID] = entry
	}
	for rank, entry := range keyword {
		scores[entry.ID] += 1.0 / (rankConstant + float64(rank+1))
		if _, ok := entries[entry.ID]; !ok {
			entries[entry.ID] = entry
		}
	}
	type ranked struct {
		entry domain.KnowledgeEntry
		score float64
	}
	items := make([]ranked, 0, len(entries))
	for id, entry := range entries {
		items = append(items, ranked{entry: entry, score: scores[id]})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].score == items[j].score {
			return items[i].entry.CreatedAt.After(items[j].entry.CreatedAt)
		}
		return items[i].score > items[j].score
	})
	if len(items) > limit {
		items = items[:limit]
	}
	result := make([]domain.KnowledgeEntry, 0, len(items))
	for _, item := range items {
		result = append(result, item.entry)
	}
	return result
}

func (k *Knowledge) embeddingStatus(ctx context.Context, workspaceID string) string {
	if k.Memory == nil {
		return "disabled"
	}
	status, err := k.Memory.Status(ctx, workspaceID)
	if err != nil {
		return "unknown"
	}
	if status.Model == "disabled" || status.Model == "" {
		return "disabled"
	}
	switch {
	case status.Indexed > 0:
		return "ready"
	case status.Pending > 0:
		return "pending"
	default:
		return "empty"
	}
}

func (k *Knowledge) Get(ctx context.Context, workspaceID, entryID string) (domain.KnowledgeEntry, error) {
	entry, err := k.Store.KnowledgeEntryByID(ctx, k.Store.Pool, workspaceID, entryID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.KnowledgeEntry{}, apperr.NotFound("knowledge_not_found", "找不到这条知识")
		}
		return domain.KnowledgeEntry{}, apperr.Internal()
	}
	return entry, nil
}

func (k *Knowledge) Create(
	ctx context.Context, workspaceID, actorID string, input KnowledgeInput,
) (domain.KnowledgeEntry, error) {
	title, body, fields := normalizeKnowledge(input)
	if len(fields) > 0 {
		return domain.KnowledgeEntry{}, apperr.Validation(fields)
	}
	if _, err := k.Store.KnowledgeEntryByBodyHash(ctx, k.Store.Pool, workspaceID, body); err == nil {
		return domain.KnowledgeEntry{}, apperr.Conflict("knowledge_exists", "相同内容的知识已经存在。")
	} else if !store.IsNotFound(err) {
		return domain.KnowledgeEntry{}, apperr.Internal()
	}

	tx, err := k.Store.Pool.Begin(ctx)
	if err != nil {
		return domain.KnowledgeEntry{}, apperr.Internal()
	}
	defer func() { _ = tx.Rollback(ctx) }()
	entry, err := k.Store.CreateKnowledgeEntry(
		ctx, tx, workspaceID, title, body, knowledgeKind(input.Kind), "manual", nil, nil, &actorID, input.Published,
	)
	if err != nil {
		return domain.KnowledgeEntry{}, apperr.Cause(err)
	}
	if err := k.Store.ReplaceKnowledgeChunks(
		ctx, tx, entry.ID, workspaceID, buildKnowledgeChunks(entry.Title, entry.Body),
	); err != nil {
		return domain.KnowledgeEntry{}, apperr.Cause(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.KnowledgeEntry{}, apperr.Internal()
	}
	if k.Memory != nil && input.Published {
		_ = k.Memory.IndexEntry(context.WithoutCancel(ctx), workspaceID, entry.ID)
	} else {
		_ = k.Store.DisableKnowledgeIndex(ctx, workspaceID, entry.ID)
	}
	return k.Get(ctx, workspaceID, entry.ID)
}

func (k *Knowledge) Update(
	ctx context.Context, workspaceID, entryID string, input KnowledgeInput,
) (domain.KnowledgeEntry, error) {
	existing, err := k.Get(ctx, workspaceID, entryID)
	if err != nil {
		return domain.KnowledgeEntry{}, err
	}
	if existing.ArchivedAt != nil {
		return domain.KnowledgeEntry{}, apperr.Conflict("knowledge_archived", "已归档的知识不能再编辑。")
	}
	title, body, fields := normalizeKnowledge(input)
	if len(fields) > 0 {
		return domain.KnowledgeEntry{}, apperr.Validation(fields)
	}
	if other, err := k.Store.KnowledgeEntryByBodyHash(ctx, k.Store.Pool, workspaceID, body); err == nil &&
		other.ID != entryID {
		return domain.KnowledgeEntry{}, apperr.Conflict("knowledge_exists", "相同内容的知识已经存在。")
	}

	tx, err := k.Store.Pool.Begin(ctx)
	if err != nil {
		return domain.KnowledgeEntry{}, apperr.Internal()
	}
	defer func() { _ = tx.Rollback(ctx) }()
	entry, err := k.Store.UpdateKnowledgeEntry(ctx, tx, workspaceID, entryID, title, body, knowledgeKind(input.Kind))
	if err != nil {
		if store.IsNotFound(err) {
			return domain.KnowledgeEntry{}, apperr.NotFound("knowledge_not_found", "找不到这条知识")
		}
		return domain.KnowledgeEntry{}, apperr.Cause(err)
	}
	if err := k.Store.ReplaceKnowledgeChunks(
		ctx, tx, entry.ID, workspaceID, buildKnowledgeChunks(entry.Title, entry.Body),
	); err != nil {
		return domain.KnowledgeEntry{}, apperr.Cause(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.KnowledgeEntry{}, apperr.Internal()
	}
	if k.Memory != nil && existing.PublishedAt != nil {
		_ = k.Memory.IndexEntry(context.WithoutCancel(ctx), workspaceID, entry.ID)
	} else {
		_ = k.Store.DisableKnowledgeIndex(ctx, workspaceID, entry.ID)
	}
	return k.Get(ctx, workspaceID, entryID)
}

func (k *Knowledge) Publish(
	ctx context.Context, workspaceID, entryID string,
) (domain.KnowledgeEntry, error) {
	entry, err := k.Store.PublishKnowledgeEntry(ctx, k.Store.Pool, workspaceID, entryID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.KnowledgeEntry{}, apperr.NotFound("knowledge_not_found", "找不到这条知识")
		}
		return domain.KnowledgeEntry{}, apperr.Cause(err)
	}
	if k.Memory != nil {
		_ = k.Memory.IndexEntry(context.WithoutCancel(ctx), workspaceID, entry.ID)
	} else {
		_ = k.Store.DisableKnowledgeIndex(ctx, workspaceID, entry.ID)
	}
	return k.Get(ctx, workspaceID, entry.ID)
}

func (k *Knowledge) RetryIndex(
	ctx context.Context, workspaceID, entryID string,
) (domain.KnowledgeEntry, error) {
	entry, err := k.Get(ctx, workspaceID, entryID)
	if err != nil {
		return domain.KnowledgeEntry{}, err
	}
	if entry.PublishedAt == nil || entry.ArchivedAt != nil {
		return domain.KnowledgeEntry{}, apperr.Conflict(
			"knowledge_not_published", "只有已发布且未归档的知识可以建立索引。",
		)
	}
	if k.Memory == nil {
		return domain.KnowledgeEntry{}, apperr.New(503, "semantic_memory_disabled", "请先配置向量模型。")
	}
	embedder, err := k.Memory.embedderForWorkspace(ctx, workspaceID)
	if err != nil {
		return domain.KnowledgeEntry{}, apperr.Cause(err)
	}
	if embedder == nil {
		return domain.KnowledgeEntry{}, apperr.New(503, "semantic_memory_disabled", "请先配置向量模型。")
	}
	_ = k.Memory.IndexEntry(context.WithoutCancel(ctx), workspaceID, entry.ID)
	return k.Get(ctx, workspaceID, entry.ID)
}

func (k *Knowledge) EntryCitations(
	ctx context.Context, workspaceID, entryID string,
) ([]domain.KnowledgeCitation, error) {
	if _, err := k.Get(ctx, workspaceID, entryID); err != nil {
		return nil, err
	}
	items, err := k.Store.KnowledgeEntryCitations(ctx, k.Store.Pool, workspaceID, entryID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return items, nil
}

func (k *Knowledge) Archive(ctx context.Context, workspaceID, entryID string) error {
	archived, err := k.Store.ArchiveKnowledgeEntry(ctx, k.Store.Pool, workspaceID, entryID)
	if err != nil {
		return apperr.Internal()
	}
	if !archived {
		return apperr.NotFound("knowledge_not_found", "找不到这条知识")
	}
	return nil
}

func (k *Knowledge) Deposit(
	ctx context.Context, workspaceID, actorID string, input DepositInput,
) (domain.KnowledgeEntry, error) {
	issue, err := k.Store.IssueByID(ctx, k.Store.Pool, workspaceID, strings.TrimSpace(input.IssueID))
	if err != nil {
		if store.IsNotFound(err) {
			return domain.KnowledgeEntry{}, apperr.NotFound("issue_not_found", "找不到任务")
		}
		return domain.KnowledgeEntry{}, apperr.Internal()
	}
	var runID *string
	sourceKind := "issue"
	if input.RunID != nil && strings.TrimSpace(*input.RunID) != "" {
		value := strings.TrimSpace(*input.RunID)
		run, err := k.Store.RunByID(ctx, k.Store.Pool, workspaceID, value)
		if err != nil {
			if store.IsNotFound(err) {
				return domain.KnowledgeEntry{}, apperr.Validation(map[string]string{
					"run_id": "这次运行不在当前任务中。",
				})
			}
			return domain.KnowledgeEntry{}, apperr.Internal()
		}
		if run.IssueID != issue.ID {
			return domain.KnowledgeEntry{}, apperr.Validation(map[string]string{
				"run_id": "这次运行不属于该任务。",
			})
		}
		runID = &value
		sourceKind = "run"
	}

	title, body, fields := normalizeKnowledge(KnowledgeInput{
		Title: input.Title, Body: input.Body, Kind: input.Kind,
	})
	if len(fields) > 0 {
		return domain.KnowledgeEntry{}, apperr.Validation(fields)
	}
	if existing, err := k.Store.KnowledgeEntryByBodyHash(
		ctx, k.Store.Pool, workspaceID, body,
	); err == nil {
		return domain.KnowledgeEntry{}, apperr.Conflict("knowledge_exists",
			fmt.Sprintf("相同内容的知识已经存在：%s", existing.Title))
	} else if !store.IsNotFound(err) {
		return domain.KnowledgeEntry{}, apperr.Internal()
	}

	tx, err := k.Store.Pool.Begin(ctx)
	if err != nil {
		return domain.KnowledgeEntry{}, apperr.Internal()
	}
	defer func() { _ = tx.Rollback(ctx) }()
	entry, err := k.Store.CreateKnowledgeEntry(
		ctx, tx, workspaceID, title, body, knowledgeKind(input.Kind), sourceKind,
		&issue.ID, runID, &actorID, false,
	)
	if err != nil {
		return domain.KnowledgeEntry{}, apperr.Cause(err)
	}
	if err := k.Store.ReplaceKnowledgeChunks(
		ctx, tx, entry.ID, workspaceID, buildKnowledgeChunks(entry.Title, entry.Body),
	); err != nil {
		return domain.KnowledgeEntry{}, apperr.Cause(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.KnowledgeEntry{}, apperr.Internal()
	}
	_ = k.Store.DisableKnowledgeIndex(ctx, workspaceID, entry.ID)
	return k.Get(ctx, workspaceID, entry.ID)
}

func (k *Knowledge) Citations(ctx context.Context, workspaceID, runID string) ([]domain.RunCitation, error) {
	if _, err := k.Store.RunByID(ctx, k.Store.Pool, workspaceID, runID); err != nil {
		if store.IsNotFound(err) {
			return nil, apperr.NotFound("run_not_found", "找不到这次运行")
		}
		return nil, apperr.Internal()
	}
	citations, err := k.Store.RunCitations(ctx, k.Store.Pool, runID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return citations, nil
}

func mergeHybridHits(
	semantic, keyword []domain.KnowledgeHit, limit int,
) []domain.KnowledgeHit {
	const rankConstant = 60.0
	scores := map[string]float64{}
	hits := map[string]domain.KnowledgeHit{}
	for rank, hit := range semantic {
		scores[hit.EntryID] += 1.0 / (rankConstant + float64(rank+1))
		hits[hit.EntryID] = hit
	}
	for rank, hit := range keyword {
		scores[hit.EntryID] += 1.0 / (rankConstant + float64(rank+1))
		if _, ok := hits[hit.EntryID]; !ok {
			hits[hit.EntryID] = hit
		}
	}
	items := make([]domain.KnowledgeHit, 0, len(hits))
	for id, hit := range hits {
		hit.Score = scores[id]
		items = append(items, hit)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Score == items[j].Score {
			return items[i].CreatedAt.After(items[j].CreatedAt)
		}
		return items[i].Score > items[j].Score
	})
	if len(items) > limit {
		items = items[:limit]
	}
	return items
}

func knowledgeKind(raw string) string {
	kind := strings.ToLower(strings.TrimSpace(raw))
	if kind == "" {
		return "lesson"
	}
	return kind
}

func normalizeKnowledge(input KnowledgeInput) (string, string, map[string]string) {
	title := strings.TrimSpace(input.Title)
	body := strings.TrimSpace(redact.Text(input.Body))
	fields := map[string]string{}
	if title == "" {
		fields["title"] = "请填写标题。"
	} else if utf8.RuneCountInString(title) > maxKnowledgeTitle {
		fields["title"] = "标题最多 160 个字符。"
	}
	if body == "" {
		fields["body"] = "请填写内容。"
	} else if utf8.RuneCountInString(body) > maxKnowledgeBody {
		fields["body"] = "内容最多 20000 个字符。"
	}
	switch knowledgeKind(input.Kind) {
	case "convention", "domain", "release", "lesson", "incident":
	default:
		fields["kind"] = "知识类型不合法。"
	}
	return strings.TrimSpace(redact.Text(title)), body, fields
}

// knowledgeSearchText splits CJK characters into single-rune tokens so the
// Postgres 'simple' dictionary can match mixed Chinese content without an
// external segmenter.
func knowledgeSearchText(value string) string {
	var builder strings.Builder
	for _, r := range value {
		if unicode.Is(unicode.Han, r) {
			builder.WriteRune(r)
			builder.WriteByte(' ')
		} else {
			builder.WriteRune(r)
		}
	}
	return builder.String()
}

// knowledgeSearchQuery turns a mixed-language query into an OR expression so
// a memory entry still ranks when only some CJK tokens overlap.
func knowledgeSearchQuery(value string) string {
	terms := []string{}
	seen := map[string]bool{}
	add := func(term string) {
		if term == "" || seen[term] {
			return
		}
		seen[term] = true
		terms = append(terms, term)
	}
	var word strings.Builder
	flush := func() {
		if word.Len() > 0 {
			add(word.String())
			word.Reset()
		}
	}
	for _, r := range value {
		switch {
		case unicode.Is(unicode.Han, r):
			flush()
			add(string(r))
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			word.WriteRune(r)
		default:
			flush()
		}
	}
	flush()
	if len(terms) == 0 {
		return ""
	}
	if len(terms) > 80 {
		terms = terms[:80]
	}
	return strings.Join(terms, " OR ")
}

func buildKnowledgeChunks(title, body string) []store.KnowledgeChunkInput {
	chunks := []store.KnowledgeChunkInput{}
	for _, content := range chunkText(body) {
		chunks = append(chunks, store.KnowledgeChunkInput{
			Content:    content,
			SearchText: knowledgeSearchText(title + " " + content),
		})
	}
	return chunks
}

func chunkText(text string) []string {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if text == "" {
		return []string{}
	}
	paragraphs := strings.Split(text, "\n\n")
	pieces := []string{}
	for _, paragraph := range paragraphs {
		paragraph = strings.TrimSpace(paragraph)
		if paragraph == "" {
			continue
		}
		if utf8.RuneCountInString(paragraph) <= knowledgeChunkMax {
			pieces = append(pieces, paragraph)
			continue
		}
		runes := []rune(paragraph)
		for start := 0; start < len(runes); start += knowledgeChunkSplit - knowledgeOverlap {
			end := start + knowledgeChunkSplit
			if end > len(runes) {
				end = len(runes)
			}
			pieces = append(pieces, string(runes[start:end]))
			if end == len(runes) {
				break
			}
		}
	}

	chunks := []string{}
	current := strings.Builder{}
	for _, piece := range pieces {
		nextLength := utf8.RuneCountInString(current.String()) + utf8.RuneCountInString(piece) + 2
		if current.Len() > 0 && nextLength > knowledgeChunkMax {
			chunks = append(chunks, strings.TrimSpace(current.String()))
			current.Reset()
		}
		if current.Len() > 0 {
			current.WriteString("\n\n")
		}
		current.WriteString(piece)
	}
	if current.Len() > 0 {
		chunks = append(chunks, strings.TrimSpace(current.String()))
	}
	if len(chunks) == 0 {
		return []string{text}
	}
	return chunks
}

func truncateRunes(value string, max int) string {
	if max <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	if max <= 1 {
		return string(runes[:max])
	}
	return string(runes[:max-1]) + "…"
}
