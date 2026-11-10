package adapter

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
)

func NewCodexAdapter(cliPath string, args []string, timeout time.Duration) *ClaudeCodeAdapter {
	adapter := NewCLIAdapter("codex", cliPath, args, timeout)
	adapter.Output = &codexJSONOutput{}
	return adapter
}

// parseCodexOutput accepts either the unified final JSON object or the JSONL
// event stream emitted by newer Codex CLIs. Text is only a transport: the
// last agent message must still be the unified handoff JSON.
func parseCodexOutput(output string) (Result, error) {
	if result, err := parseResult(output); err == nil {
		return result, nil
	}
	var candidate string
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.HasPrefix(line, "{") {
			continue
		}
		var event map[string]any
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			continue
		}
		if text := codexMessageText(event); strings.TrimSpace(text) != "" {
			candidate = text
		}
	}
	if strings.TrimSpace(candidate) == "" {
		return Result{}, errors.New("codex output contains no agent message")
	}
	return parseResult(candidate)
}

func codexMessageText(event map[string]any) string {
	if item, ok := event["item"].(map[string]any); ok {
		itemType, _ := item["type"].(string)
		if itemType == "agent_message" {
			if text, ok := item["text"].(string); ok {
				return text
			}
		}
	}
	eventType, _ := event["type"].(string)
	switch eventType {
	case "agent_message":
		if text, ok := event["text"].(string); ok {
			return text
		}
		if message, ok := event["message"].(string); ok {
			return message
		}
	case "response.output_text.done":
		if text, ok := event["text"].(string); ok {
			return text
		}
	}
	if msg, ok := event["msg"].(map[string]any); ok {
		if text, ok := msg["text"].(string); ok {
			return text
		}
	}
	return ""
}
