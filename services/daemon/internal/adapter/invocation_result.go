package adapter

import (
	"encoding/json"
	"errors"
	"strings"
)

// Invocation results are free-form answers, not relay handoffs. The API
// accepts them when delivered or summary is non-empty; relay limits such as
// next_brief and open_questions are only relevant when a promotion is applied.
func parseInvocationResult(output string) (Result, error) {
	trimmed := strings.TrimSpace(output)
	if trimmed == "" {
		return Result{}, errors.New("empty output")
	}
	candidates := jsonObjectCandidates(trimmed)
	if len(candidates) == 0 {
		return Result{}, errors.New("output contains no JSON object")
	}
	var lastErr error
	for index := len(candidates) - 1; index >= 0; index-- {
		result, err := decodeResult(candidates[index])
		if err != nil {
			lastErr = err
			continue
		}
		if result.OpenQuestions == nil {
			result.OpenQuestions = []string{}
		}
		return result, nil
	}
	if lastErr == nil {
		lastErr = errors.New("no invocation result object found")
	}
	return Result{}, lastErr
}

// parseClarifyResult extracts the strict JSON object used by the read-only
// preflight invocation. It must not be converted into a handoff.
func parseClarifyResult(output string) ([]byte, error) {
	trimmed := strings.TrimSpace(output)
	if trimmed == "" {
		return nil, errors.New("empty clarify output")
	}
	candidates := jsonObjectCandidates(trimmed)
	for index := len(candidates) - 1; index >= 0; index-- {
		var payload struct {
			Status    string            `json:"status"`
			Questions []json.RawMessage `json:"questions"`
		}
		if err := json.Unmarshal([]byte(candidates[index]), &payload); err != nil {
			continue
		}
		switch payload.Status {
		case "questions":
			if len(payload.Questions) == 0 {
				continue
			}
			return []byte(candidates[index]), nil
		case "ready":
			return []byte(candidates[index]), nil
		}
	}
	return nil, errors.New("output contains no clarify result")
}

func validateInvocationResult(result *Result) error {
	result.Delivered = strings.TrimSpace(result.Delivered)
	result.Summary = strings.TrimSpace(result.Summary)
	result.OpenQuestions = normalizeOpenQuestions(result.OpenQuestions)
	if result.Delivered == "" && result.Summary == "" {
		return errors.New("delivered or summary is required")
	}
	return nil
}
