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
}

func NewKnowledge(st *store.Store) *Knowledge {
	return &Knowledge{Store: st}
}

type KnowledgeListResult struct {
	Entries         []domain.KnowledgeEntry
	RetrievalMode   string
	EmbeddingStatus string
}

type KnowledgeInput struct {
	Title string
	Body  string
}

type DepositInput struct {
	IssueID string
	RunID   *string
	Title   string
	Body    string
}

func (k *Knowledge) List(
	ctx context.Context, workspaceID, query string, limit int, mode string,
) (KnowledgeListResult, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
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
		entries, err := k.Store.ListKnowledgeEntries(ctx, k.Store.Pool, workspaceID, limit)
		if err != nil {
			return KnowledgeListResult{}, apperr.Cause(err)
		}
		return KnowledgeListResult{
			Entries: entries, RetrievalMode: "browse", EmbeddingStatus: k.embeddingStatus(ctx, workspaceID),
		}, nil
	}
	embeddingStatus := k.embeddingStatus(ctx, workspaceID)
	var semanticEntries []domain.KnowledgeEntry
	semanticFailed := false
	if mode != "keyword" && k.Memory != nil && k.Memory.Enabled() &&
		embeddingStatus == "ready" {
		entries, err := k.Memory.Search(ctx, workspaceID, query, limit)
		if err != nil {
			semanticFailed = true
			embeddingStatus = "degraded"
			semanticEntries = nil
		} else {
			semanticEntries = entries
		}
	}
	keywordEntries, err := k.keywordSearch(ctx, workspaceID, query, limit)
	if err != nil {
		return KnowledgeListResult{}, err
	}
	if mode == "semantic" && !semanticFailed &&
		k.Memory != nil && k.Memory.Enabled() {
		return KnowledgeListResult{
			Entries: semanticEntries, RetrievalMode: "semantic",
			EmbeddingStatus: embeddingStatus,
		}, nil
	}
	if mode == "hybrid" && len(semanticEntries) > 0 {
		return KnowledgeListResult{
			Entries:         mergeHybrid(semanticEntries, keywordEntries, limit),
			RetrievalMode:   "hybrid",
			EmbeddingStatus: embeddingStatus,
		}, nil
	}
	return KnowledgeListResult{
		Entries: keywordEntries, RetrievalMode: "keyword",
		EmbeddingStatus: embeddingStatus,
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
	if k.Memory == nil || !k.Memory.Enabled() {
		return "disabled"
	}
	status, err := k.Memory.Status(ctx, workspaceID)
	if err != nil {
		return "unknown"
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
			return domain.KnowledgeEntry{}, apperr.NotFound("knowledge_not_found", "找不到这条团队记忆")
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
		return domain.KnowledgeEntry{}, apperr.Conflict("knowledge_exists", "相同内容的团队记忆已经存在。")
	} else if !store.IsNotFound(err) {
		return domain.KnowledgeEntry{}, apperr.Internal()
	}

	tx, err := k.Store.Pool.Begin(ctx)
	if err != nil {
		return domain.KnowledgeEntry{}, apperr.Internal()
	}
	defer func() { _ = tx.Rollback(ctx) }()
	entry, err := k.Store.CreateKnowledgeEntry(
		ctx, tx, workspaceID, title, body, "manual", nil, nil, &actorID,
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
	if k.Memory != nil {
		_ = k.Memory.IndexEntry(context.WithoutCancel(ctx), workspaceID, entry.ID)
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
		return domain.KnowledgeEntry{}, apperr.Conflict("knowledge_archived", "已归档的团队记忆不能再编辑。")
	}
	title, body, fields := normalizeKnowledge(input)
	if len(fields) > 0 {
		return domain.KnowledgeEntry{}, apperr.Validation(fields)
	}
	if other, err := k.Store.KnowledgeEntryByBodyHash(ctx, k.Store.Pool, workspaceID, body); err == nil &&
		other.ID != entryID {
		return domain.KnowledgeEntry{}, apperr.Conflict("knowledge_exists", "相同内容的团队记忆已经存在。")
	}

	tx, err := k.Store.Pool.Begin(ctx)
	if err != nil {
		return domain.KnowledgeEntry{}, apperr.Internal()
	}
	defer func() { _ = tx.Rollback(ctx) }()
	entry, err := k.Store.UpdateKnowledgeEntry(ctx, tx, workspaceID, entryID, title, body)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.KnowledgeEntry{}, apperr.NotFound("knowledge_not_found", "找不到这条团队记忆")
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
	return k.Get(ctx, workspaceID, entryID)
}

func (k *Knowledge) Archive(ctx context.Context, workspaceID, entryID string) error {
	archived, err := k.Store.ArchiveKnowledgeEntry(ctx, k.Store.Pool, workspaceID, entryID)
	if err != nil {
		return apperr.Internal()
	}
	if !archived {
		return apperr.NotFound("knowledge_not_found", "找不到这条团队记忆")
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
		Title: input.Title, Body: input.Body,
	})
	if len(fields) > 0 {
		return domain.KnowledgeEntry{}, apperr.Validation(fields)
	}
	if existing, err := k.Store.KnowledgeEntryByBodyHash(
		ctx, k.Store.Pool, workspaceID, body,
	); err == nil {
		return domain.KnowledgeEntry{}, apperr.Conflict("knowledge_exists",
			fmt.Sprintf("相同内容的团队记忆已经存在：%s", existing.Title))
	} else if !store.IsNotFound(err) {
		return domain.KnowledgeEntry{}, apperr.Internal()
	}

	tx, err := k.Store.Pool.Begin(ctx)
	if err != nil {
		return domain.KnowledgeEntry{}, apperr.Internal()
	}
	defer func() { _ = tx.Rollback(ctx) }()
	entry, err := k.Store.CreateKnowledgeEntry(
		ctx, tx, workspaceID, title, body, sourceKind, &issue.ID, runID, &actorID,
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
	if k.Memory != nil {
		_ = k.Memory.IndexEntry(context.WithoutCancel(ctx), workspaceID, entry.ID)
	}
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

// NoteForRun builds the single memory block injected into a run. It returns an
// empty note when the issue opts out or nothing matches.
func (k *Knowledge) NoteForRun(
	ctx context.Context,
	issue domain.Issue,
	turn domain.Turn,
	previous *domain.Handoff,
	budget int,
) (string, []domain.RunCitation) {
	if issue.KnowledgeDisabled || budget <= 0 {
		return "", nil
	}
	parts := []string{issue.Title, turn.Title}
	if previous != nil && strings.TrimSpace(previous.Summary) != "" {
		parts = append(parts, previous.Summary)
	}
	query := knowledgeSearchQuery(truncateRunes(strings.Join(parts, " "), maxKnowledgeQuery))
	if query == "" {
		return "", nil
	}
	hits, err := k.Store.SearchKnowledgeChunks(
		ctx, k.Store.Pool, issue.WorkspaceID, query, knowledgeHitLimit,
	)
	if err != nil || len(hits) == 0 {
		return "", nil
	}

	seen := map[string]bool{}
	header := "## 团队记忆（引用时请标注 [M1]、[M2]）\n"
	builder := strings.Builder{}
	builder.WriteString(header)
	citations := []domain.RunCitation{}
	used := utf8.RuneCountInString(header)
	for _, hit := range hits {
		if seen[hit.EntryID] {
			continue
		}
		seen[hit.EntryID] = true
		label := fmt.Sprintf("M%d", len(citations)+1)
		prefix := fmt.Sprintf("[%s] %s\n", label, truncateRunes(hit.Title, 120))
		remaining := budget - used - utf8.RuneCountInString(prefix) - 2
		if remaining < 80 {
			break
		}
		content := truncateRunes(hit.Content, remaining)
		block := prefix + content + "\n\n"
		builder.WriteString(block)
		used += utf8.RuneCountInString(block)
		citations = append(citations, domain.RunCitation{
			EntryID: hit.EntryID, ChunkID: hit.ChunkID,
			Label: label, Score: hit.Score,
		})
	}
	if len(citations) == 0 {
		return "", nil
	}
	return strings.TrimRight(builder.String(), "\n") + "\n", citations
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
