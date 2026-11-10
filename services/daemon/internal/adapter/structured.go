package adapter

import (
	"encoding/json"
	"strings"
)

const (
	eventLifecycle = "lifecycle"
	eventThink     = "think"
	eventTool      = "tool"
	eventKnowledge = "knowledge"
	eventBash      = "bash"
	eventError     = "error"
	eventDone      = "done"
)

func structuredStatus(eventType, title, detail string, extra map[string]any) Event {
	payload := map[string]any{"type": eventType, "title": title}
	if strings.TrimSpace(detail) != "" {
		payload["detail"] = detail
	}
	for key, value := range extra {
		payload[key] = value
	}
	content := title
	if detail != "" {
		content = title + " — " + detail
	}
	return Event{Kind: "status", Content: truncateRunes(content, 8000), Payload: payload}
}

func toolDetail(input map[string]any) string {
	for _, key := range []string{"file_path", "path", "command", "query", "pattern", "url"} {
		if value, ok := input[key].(string); ok && strings.TrimSpace(value) != "" {
			return truncateRunes(strings.TrimSpace(value), 500)
		}
	}
	if len(input) == 0 {
		return ""
	}
	body, err := json.Marshal(input)
	if err != nil {
		return ""
	}
	return truncateRunes(string(body), 500)
}

func commandEvent(
	command, detail string, durationMS int64, exitCode int, hasExit bool, isError bool,
) Event {
	eventType := eventBash
	if isError {
		eventType = eventError
	}
	payload := map[string]any{"type": eventType, "title": command, "command": command}
	if strings.TrimSpace(detail) != "" {
		payload["detail"] = detail
	}
	if durationMS > 0 {
		payload["duration_ms"] = durationMS
	}
	if hasExit {
		payload["exit_code"] = exitCode
	}
	content := command
	if detail != "" {
		content = command + " — " + detail
	}
	return Event{Kind: "status", Content: truncateRunes(content, 8000), Payload: payload}
}

func toolEvent(name, detail string, durationMS int64, isError bool, extra map[string]any) Event {
	eventType := eventTool
	if isError {
		eventType = eventError
	}
	payload := map[string]any{"type": eventType, "title": name}
	if strings.TrimSpace(detail) != "" {
		payload["detail"] = detail
	}
	if durationMS > 0 {
		payload["duration_ms"] = durationMS
	}
	for key, value := range extra {
		payload[key] = value
	}
	content := name
	if detail != "" {
		content = name + " — " + detail
	}
	return Event{Kind: "status", Content: truncateRunes(content, 8000), Payload: payload}
}
