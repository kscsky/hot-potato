package service

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/redact"
	"hotpotato/api/internal/store"
)

type KnowledgeCitationMention struct {
	Count    int
	Excerpts []string
}

type RunCitationDetails struct {
	Citations           []domain.RunCitation
	Retrieval           domain.KnowledgeRetrieval
	StructuredCitations []string
	Mentions            map[string]KnowledgeCitationMention
}

func (k *Knowledge) CitationDetails(
	ctx context.Context, workspaceID, runID string,
) (RunCitationDetails, error) {
	run, err := k.Store.RunByID(ctx, k.Store.Pool, workspaceID, runID)
	if err != nil {
		if store.IsNotFound(err) {
			return RunCitationDetails{}, apperr.NotFound("run_not_found", "找不到这次运行")
		}
		return RunCitationDetails{}, apperr.Internal()
	}
	citations, err := k.Store.RunCitations(ctx, k.Store.Pool, runID)
	if err != nil {
		return RunCitationDetails{}, apperr.Cause(err)
	}
	retrieval, err := k.Store.RunKnowledgeRetrieval(ctx, k.Store.Pool, runID)
	if err != nil {
		return RunCitationDetails{}, apperr.Cause(err)
	}
	summary, _ := run.Output["summary"].(string)
	structured := []string{}
	if raw, ok := run.Output["citations"].([]any); ok {
		for _, value := range raw {
			if label, ok := value.(string); ok && strings.TrimSpace(label) != "" {
				structured = append(structured, strings.ToUpper(strings.TrimSpace(label)))
			}
		}
	}
	mentions := map[string]KnowledgeCitationMention{}
	for _, citation := range citations {
		mentions[citation.EntryID] = knowledgeCitationMention(summary, citation.Label)
	}
	return RunCitationDetails{
		Citations: citations, Retrieval: retrieval, StructuredCitations: structured, Mentions: mentions,
	}, nil
}

func knowledgeCitationMention(summary, label string) KnowledgeCitationMention {
	pattern := regexp.MustCompile(`(?i)\[` + regexp.QuoteMeta(label) + `\]`)
	locations := pattern.FindAllStringIndex(summary, -1)
	mention := KnowledgeCitationMention{Count: len(locations), Excerpts: []string{}}
	runes := []rune(summary)
	for index, location := range locations {
		if index >= 3 {
			break
		}
		startByte := location[0]
		endByte := location[1]
		start := len([]rune(summary[:startByte])) - 90
		end := len([]rune(summary[:endByte])) + 110
		if start < 0 {
			start = 0
		}
		if end > len(runes) {
			end = len(runes)
		}
		excerpt := strings.TrimSpace(string(runes[start:end]))
		if start > 0 {
			excerpt = "…" + excerpt
		}
		if end < len(runes) {
			excerpt += "…"
		}
		mention.Excerpts = append(mention.Excerpts, redact.Text(excerpt))
	}
	return mention
}

func (k *Knowledge) ReviewCitation(
	ctx context.Context, workspaceID, runID, entryID, actorID, decision string, confirmed bool,
) (RunCitationDetails, error) {
	if decision != "aligned" && decision != "context_only" {
		return RunCitationDetails{}, apperr.Validation(map[string]string{
			"decision": "核验决定只能是 aligned 或 context_only。",
		})
	}
	details, err := k.CitationDetails(ctx, workspaceID, runID)
	if err != nil {
		return RunCitationDetails{}, err
	}
	var citation *domain.RunCitation
	for index := range details.Citations {
		if details.Citations[index].EntryID == entryID {
			citation = &details.Citations[index]
			break
		}
	}
	if citation == nil {
		return RunCitationDetails{}, apperr.NotFound("citation_not_found", "这条知识没有带入本次运行")
	}
	if decision == "aligned" {
		if !confirmed {
			return RunCitationDetails{}, apperr.Validation(map[string]string{
				"confirmed": "登记正式引用前，请确认摘要编号与知识原文指向一致。",
			})
		}
		if details.Mentions[entryID].Count == 0 {
			return RunCitationDetails{}, apperr.Conflict(
				"citation_mention_missing", fmt.Sprintf("摘要中没有出现 [%s]，不能登记为正式引用。", citation.Label),
			)
		}
	}
	if err := k.Store.ReviewRunCitation(
		ctx, k.Store.Pool, runID, entryID, actorID, decision,
	); err != nil {
		return RunCitationDetails{}, apperr.Cause(err)
	}
	return k.CitationDetails(ctx, workspaceID, runID)
}
