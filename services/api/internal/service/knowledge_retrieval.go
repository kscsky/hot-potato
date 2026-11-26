package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/redact"
)

const (
	knowledgeCandidateLimit    = 20
	knowledgeSemanticThreshold = 0.55
)

type knowledgeRetrievalResult struct {
	Hits  []domain.KnowledgeHit
	Trace domain.KnowledgeRetrieval
}

func knowledgeQuerySources(inputs []domain.KnowledgeQuerySource) (string, []domain.KnowledgeQuerySource) {
	sources := make([]domain.KnowledgeQuerySource, 0, len(inputs))
	perSource := 300
	if len(inputs) > 0 {
		perSource = (maxKnowledgeQuery - len(inputs) + 1) / len(inputs)
		if perSource < 20 {
			perSource = 20
		}
	}
	parts := []string{}
	for _, input := range inputs {
		text := strings.TrimSpace(redact.Text(input.Text))
		if text != "" {
			text = truncateRunes(text, perSource)
		}
		source := domain.KnowledgeQuerySource{Source: input.Source, Text: text, Included: text != ""}
		if text == "" {
			source.Reason = "empty"
		} else {
			parts = append(parts, text)
		}
		sources = append(sources, source)
	}
	return strings.Join(parts, "\n"), sources
}

type knowledgeTerms struct {
	valid    []string
	unigrams []string
}

func tokenizeKnowledgeQuery(value string) knowledgeTerms {
	result := knowledgeTerms{valid: []string{}, unigrams: []string{}}
	seenValid := map[string]bool{}
	seenUnigram := map[string]bool{}
	addValid := func(term string) {
		term = strings.ToLower(strings.TrimSpace(term))
		if term == "" || seenValid[term] || len(result.valid) >= 80 {
			return
		}
		seenValid[term] = true
		result.valid = append(result.valid, term)
	}
	var latin strings.Builder
	flushLatin := func() {
		if utf8.RuneCountInString(latin.String()) >= 2 {
			addValid(latin.String())
		}
		latin.Reset()
	}
	var han []rune
	flushHan := func() {
		for _, r := range han {
			value := string(r)
			if !seenUnigram[value] {
				seenUnigram[value] = true
				result.unigrams = append(result.unigrams, value)
			}
		}
		for index := 0; index+1 < len(han); index++ {
			addValid(string(han[index : index+2]))
		}
		han = nil
	}
	for _, r := range value {
		switch {
		case unicode.Is(unicode.Han, r):
			flushLatin()
			han = append(han, r)
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			flushHan()
			latin.WriteRune(r)
		default:
			flushHan()
			flushLatin()
		}
	}
	flushHan()
	flushLatin()
	return result
}

func compactKnowledgeText(value string) string {
	return strings.ToLower(strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, value))
}

func knowledgeKeywordEvidence(query, title, content string) (
	quality int, score float64, matched, collisions []string, exact bool,
) {
	terms := tokenizeKnowledgeQuery(query)
	document := strings.ToLower(title + " " + content)
	matched = []string{}
	collisions = []string{}
	for _, term := range terms.valid {
		if strings.Contains(document, strings.ToLower(term)) {
			matched = append(matched, term)
		}
	}
	for _, term := range terms.unigrams {
		if !strings.Contains(document, term) {
			continue
		}
		partOfMatch := false
		for _, valid := range matched {
			if strings.Contains(valid, term) {
				partOfMatch = true
				break
			}
		}
		if !partOfMatch {
			collisions = append(collisions, term)
		}
	}
	compactQuery := compactKnowledgeText(query)
	exact = utf8.RuneCountInString(compactQuery) >= 2 && utf8.RuneCountInString(compactQuery) <= 32 &&
		strings.Contains(compactKnowledgeText(title+" "+content), compactQuery)
	if len(terms.valid) > 0 {
		score = float64(len(matched)) / float64(len(terms.valid))
	}
	if exact && len(matched) == 0 {
		quality = 2
	} else {
		quality = len(matched)
	}
	return quality, score, matched, collisions, exact
}

func (k *Knowledge) retrieveKnowledge(
	ctx context.Context, workspaceID string, sources []domain.KnowledgeQuerySource,
	mode string, resultLimit, characterBudget int,
) (knowledgeRetrievalResult, error) {
	query, sources := knowledgeQuerySources(sources)
	trace := domain.KnowledgeRetrieval{
		Version: 1, Query: query, Sources: sources, Mode: mode, EffectiveMode: "keyword",
		Threshold: knowledgeSemanticThreshold, CandidateLimit: knowledgeCandidateLimit,
		ResultLimit: resultLimit, CharacterBudget: characterBudget,
		Candidates: []domain.KnowledgeCandidate{},
	}
	if query == "" {
		trace.EffectiveMode = "empty"
		trace.FallbackReason = "empty_query"
		return knowledgeRetrievalResult{Hits: []domain.KnowledgeHit{}, Trace: trace}, nil
	}
	var semanticHits []domain.KnowledgeHit
	semanticEnabled := false
	embeddingConfigured := false
	if mode != "keyword" && k.Memory != nil {
		embedder, err := k.Memory.embedderForWorkspace(ctx, workspaceID)
		switch {
		case err != nil:
			trace.FallbackReason = "embedding_configuration_unavailable"
		case embedder == nil:
			trace.FallbackReason = "embedding_not_configured"
		default:
			embeddingConfigured = true
			semanticEnabled = true
			trace.Model = embedder.Model()
			trace.Dims = embedder.Dimensions()
			semanticHits, err = k.Memory.SearchHits(ctx, workspaceID, query, knowledgeCandidateLimit)
			if err != nil {
				trace.FallbackReason = "embedding_query_failed"
				semanticEnabled = false
				semanticHits = nil
			}
		}
	} else if mode != "keyword" {
		trace.FallbackReason = "embedding_not_configured"
	}
	terms := tokenizeKnowledgeQuery(query)
	keywordHits, err := k.Store.SearchKnowledgeChunkTerms(
		ctx, k.Store.Pool, workspaceID, terms.valid, embeddingConfigured, knowledgeCandidateLimit,
	)
	if err != nil {
		return knowledgeRetrievalResult{}, err
	}

	candidates := map[string]*domain.KnowledgeCandidate{}
	order := []string{}
	ensure := func(hit domain.KnowledgeHit) *domain.KnowledgeCandidate {
		if existing, ok := candidates[hit.EntryID]; ok {
			return existing
		}
		candidate := &domain.KnowledgeCandidate{
			EntryID: hit.EntryID, ChunkID: hit.ChunkID, Title: hit.Title, Content: hit.Content,
			MatchedTerms: []string{}, CollisionTerms: []string{},
		}
		candidates[hit.EntryID] = candidate
		order = append(order, hit.EntryID)
		return candidate
	}
	for index, hit := range semanticHits {
		candidate := ensure(hit)
		score := hit.Score
		candidate.SemanticScore = &score
		candidate.SemanticRank = index + 1
	}
	for index, hit := range keywordHits {
		candidate := ensure(hit)
		candidate.KeywordRank = index + 1
		if candidate.ChunkID == "" {
			candidate.ChunkID = hit.ChunkID
			candidate.Content = hit.Content
		}
	}
	for _, id := range order {
		candidate := candidates[id]
		quality, keywordScore, matched, collisions, exact := knowledgeKeywordEvidence(
			query, candidate.Title, candidate.Content,
		)
		candidate.KeywordQuality = quality
		candidate.KeywordScore = keywordScore
		candidate.MatchedTerms = matched
		candidate.CollisionTerms = collisions
		candidate.ExactMatch = exact
		if candidate.SemanticRank > 0 {
			candidate.RRFScore += 1.0 / (60.0 + float64(candidate.SemanticRank))
		}
		if candidate.KeywordRank > 0 {
			candidate.RRFScore += 1.0 / (60.0 + float64(candidate.KeywordRank))
		}
	}
	sort.Slice(order, func(i, j int) bool {
		left, right := candidates[order[i]], candidates[order[j]]
		if left.RRFScore != right.RRFScore {
			return left.RRFScore > right.RRFScore
		}
		if left.SemanticScore != nil && right.SemanticScore != nil && *left.SemanticScore != *right.SemanticScore {
			return *left.SemanticScore > *right.SemanticScore
		}
		return left.Title < right.Title
	})

	hits := []domain.KnowledgeHit{}
	createdAt := map[string]domain.KnowledgeHit{}
	for _, hit := range semanticHits {
		createdAt[hit.EntryID] = hit
	}
	for _, hit := range keywordHits {
		if _, ok := createdAt[hit.EntryID]; !ok {
			createdAt[hit.EntryID] = hit
		}
	}
	trace.Candidates = make([]domain.KnowledgeCandidate, 0, len(order))
	for _, id := range order {
		candidate := candidates[id]
		eligible := candidate.SemanticScore != nil && *candidate.SemanticScore >= knowledgeSemanticThreshold ||
			candidate.ExactMatch || candidate.KeywordQuality >= 2
		candidate.Decision = "filtered"
		switch {
		case eligible && len(hits) < resultLimit:
			candidate.Decision = "selected"
			candidate.Reason = "passed_relevance"
			hit := createdAt[id]
			hit.Score = candidate.RRFScore
			hits = append(hits, hit)
		case eligible:
			candidate.Reason = "result_limit"
		case candidate.SemanticScore != nil && *candidate.SemanticScore < knowledgeSemanticThreshold && len(candidate.CollisionTerms) > 0:
			candidate.Reason = "single_character_collision"
		case candidate.SemanticScore != nil && *candidate.SemanticScore < knowledgeSemanticThreshold:
			candidate.Reason = "below_semantic_threshold"
		default:
			candidate.Reason = "insufficient_keyword_evidence"
		}
		candidate.Rank = len(trace.Candidates) + 1
		trace.Candidates = append(trace.Candidates, *candidate)
	}
	if semanticEnabled {
		if mode == "semantic" {
			trace.EffectiveMode = "semantic"
		} else {
			trace.EffectiveMode = "hybrid"
		}
		trace.FallbackReason = ""
	}
	recountKnowledgeDecisions(&trace)
	return knowledgeRetrievalResult{Hits: hits, Trace: trace}, nil
}

func recountKnowledgeDecisions(trace *domain.KnowledgeRetrieval) {
	trace.SelectedCount = 0
	trace.FilteredCount = 0
	for _, candidate := range trace.Candidates {
		if candidate.Decision == "selected" || candidate.Decision == "injected" {
			trace.SelectedCount++
		} else {
			trace.FilteredCount++
		}
	}
}

func (k *Knowledge) searchKnowledge(
	ctx context.Context, workspaceID, query, mode string, limit int,
) (knowledgeRetrievalResult, error) {
	if limit <= 0 || limit > knowledgeHitLimit {
		limit = knowledgeHitLimit
	}
	return k.retrieveKnowledge(ctx, workspaceID, []domain.KnowledgeQuerySource{{
		Source: "search", Text: query,
	}}, mode, limit, 0)
}

func (k *Knowledge) RetrieveForRun(
	ctx context.Context, issue domain.Issue, turn domain.Turn, previous *domain.Handoff, budget int,
) (string, []domain.RunCitation, domain.KnowledgeRetrieval) {
	previousSummary := ""
	if previous != nil {
		previousSummary = previous.Summary
	}
	sources := []domain.KnowledgeQuerySource{
		{Source: "issue_title", Text: issue.Title},
		{Source: "issue_description", Text: issue.Description},
		{Source: "turn_brief", Text: turn.Brief},
		{Source: "previous_summary", Text: previousSummary},
	}
	if issue.KnowledgeDisabled || budget <= 0 {
		query, explainedSources := knowledgeQuerySources(sources)
		return "", nil, domain.KnowledgeRetrieval{
			Version: 1, Query: query, Sources: explainedSources, Mode: "hybrid", EffectiveMode: "disabled",
			FallbackReason: "knowledge_disabled", Threshold: knowledgeSemanticThreshold,
			ResultLimit: knowledgeHitLimit, CharacterBudget: budget,
			Candidates: []domain.KnowledgeCandidate{},
		}
	}
	result, err := k.retrieveKnowledge(ctx, issue.WorkspaceID, sources, "hybrid", knowledgeHitLimit, budget)
	if err != nil {
		query, explainedSources := knowledgeQuerySources(sources)
		result.Trace = domain.KnowledgeRetrieval{
			Version: 1, Query: query, Sources: explainedSources, Mode: "hybrid", EffectiveMode: "unavailable",
			FallbackReason: "retrieval_storage_failed", Threshold: knowledgeSemanticThreshold,
			CandidateLimit: knowledgeCandidateLimit, ResultLimit: knowledgeHitLimit,
			CharacterBudget: budget, Candidates: []domain.KnowledgeCandidate{},
		}
		return "", nil, result.Trace
	}
	candidateIndexes := map[string]int{}
	for index := range result.Trace.Candidates {
		candidateIndexes[result.Trace.Candidates[index].EntryID] = index
	}
	header := "## 团队知识（引用时请标注 [M1]、[M2]）\n"
	builder := strings.Builder{}
	builder.WriteString(header)
	citations := []domain.RunCitation{}
	used := utf8.RuneCountInString(header)
	for _, hit := range result.Hits {
		index := candidateIndexes[hit.EntryID]
		candidate := &result.Trace.Candidates[index]
		label := fmt.Sprintf("M%d", len(citations)+1)
		prefix := fmt.Sprintf("[%s] %s\n", label, truncateRunes(hit.Title, 120))
		remaining := budget - used - utf8.RuneCountInString(prefix) - 2
		if remaining < 80 {
			candidate.Decision = "filtered"
			candidate.Reason = "character_budget"
			continue
		}
		content := truncateRunes(hit.Content, remaining)
		block := prefix + content + "\n\n"
		builder.WriteString(block)
		used += utf8.RuneCountInString(block)
		candidate.Decision = "injected"
		candidate.Reason = "passed_relevance_and_budget"
		citations = append(citations, domain.RunCitation{
			EntryID: hit.EntryID, ChunkID: hit.ChunkID, Label: label, Score: candidate.RRFScore,
			SemanticScore: candidate.SemanticScore, KeywordScore: floatPointer(candidate.KeywordScore),
			RRFScore: candidate.RRFScore, ReviewState: "unreviewed",
		})
	}
	recountKnowledgeDecisions(&result.Trace)
	if len(citations) == 0 {
		return "", nil, result.Trace
	}
	return strings.TrimRight(builder.String(), "\n") + "\n", citations, result.Trace
}

func floatPointer(value float64) *float64 {
	return &value
}

func (k *Knowledge) NoteForRun(
	ctx context.Context, issue domain.Issue, turn domain.Turn, previous *domain.Handoff, budget int,
) (string, []domain.RunCitation) {
	note, citations, _ := k.RetrieveForRun(ctx, issue, turn, previous, budget)
	return note, citations
}
