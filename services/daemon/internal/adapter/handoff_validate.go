package adapter

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// Mirrors services/api/internal/relay.ValidateHandoff. Keep the limits in
// sync; failing here avoids sending a result the API would reject after the
// run has already consumed a model call.
const (
	maxHandoffSummary      = 4000
	maxHandoffNextBrief    = 2000
	maxHandoffQuestions    = 50
	maxHandoffQuestionSize = 500
)

func validateHandoff(result *Result, hasNext bool) error {
	fields := map[string]string{}
	result.Summary = strings.TrimSpace(result.Summary)
	result.NextBrief = strings.TrimSpace(result.NextBrief)
	result.OpenQuestions = normalizeOpenQuestions(result.OpenQuestions)

	switch {
	case result.Summary == "":
		fields["summary"] = "请写下这一棒的摘要。"
	case utf8.RuneCountInString(result.Summary) > maxHandoffSummary:
		fields["summary"] = "摘要最多 4000 个字符。"
	}

	switch {
	case hasNext && result.NextBrief == "":
		fields["next_brief"] = "请告诉下一棒承接人要做什么。"
	case utf8.RuneCountInString(result.NextBrief) > maxHandoffNextBrief:
		fields["next_brief"] = "下一棒说明最多 2000 个字符。"
	}

	if len(result.OpenQuestions) > maxHandoffQuestions {
		fields["open_questions"] = "未决问题最多 50 条。"
	} else {
		for _, question := range result.OpenQuestions {
			if utf8.RuneCountInString(question) > maxHandoffQuestionSize {
				fields["open_questions"] = "每条问题最多 500 个字符。"
				break
			}
		}
	}

	if len(fields) == 0 {
		return nil
	}
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, fmt.Sprintf("%s: %s", key, fields[key]))
	}
	return fmt.Errorf("%s", strings.Join(parts, "; "))
}

func normalizeOpenQuestions(questions []string) []string {
	normalized := make([]string, 0, len(questions))
	for _, question := range questions {
		if trimmed := strings.TrimSpace(question); trimmed != "" {
			normalized = append(normalized, trimmed)
		}
	}
	return normalized
}
