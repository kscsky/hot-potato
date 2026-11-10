package adapter

import (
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

func validateInvocationResult(result *Result) error {
	result.Delivered = strings.TrimSpace(result.Delivered)
	result.Summary = strings.TrimSpace(result.Summary)
	if result.Delivered == "" && result.Summary == "" {
		return errors.New("delivered or summary is required")
	}
	if result.OpenQuestions == nil {
		result.OpenQuestions = []string{}
	}
	return nil
}
