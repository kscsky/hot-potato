package adapter

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// OutputFormat turns one harness's stdout into human-readable run events and
// the assistant's final text. The final text is not required to be handoff
// JSON; format conversion happens after the harness protocol is decoded.
type OutputFormat interface {
	Display(line string) []Event
	FinalText(raw string) (string, error)
}

func NewForID(id, cliPath string, args []string, timeout time.Duration) *ClaudeCodeAdapter {
	agent := NewCLIAdapter(id, cliPath, args, timeout)
	switch id {
	case "claude":
		if argValue(args, "--output-format") == "stream-json" ||
			argValue(args, "--output-format") == "json" {
			agent.Output = claudeStreamOutput{}
		}
	case "codex":
		if hasArg(args, "--json") {
			agent.Output = codexJSONOutput{}
		}
	case "gemini":
		if argValue(args, "--output-format") == "json" || argValue(args, "-o") == "json" {
			agent.Output = geminiJSONOutput{}
		}
	case "pi":
		if argValue(args, "--mode") == "json" {
			agent.Output = piJSONOutput{}
		}
	case "deepseek":
		agent.StdioProtocol = hasArg(args, "--stdio")
	}
	return agent
}

func hasArg(args []string, want string) bool {
	for _, arg := range args {
		if arg == want {
			return true
		}
	}
	return false
}

func argValue(args []string, name string) string {
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == name && index+1 < len(args) {
			return args[index+1]
		}
		if strings.HasPrefix(arg, name+"=") {
			return strings.TrimPrefix(arg, name+"=")
		}
	}
	return ""
}

type textOutput struct{}

func (textOutput) Display(line string) []Event {
	return []Event{{Kind: "stdout", Content: truncateRunes(line, 8000)}}
}

func (textOutput) FinalText(raw string) (string, error) {
	return strings.TrimSpace(raw), nil
}

type claudeStreamOutput struct{}

type claudeStreamEvent struct {
	Type    string `json:"type"`
	Subtype string `json:"subtype"`
	IsError bool   `json:"is_error"`
	Result  string `json:"result"`
	Message *struct {
		Role    string `json:"role"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
			Name string `json:"name"`
		} `json:"content"`
	} `json:"message"`
}

func (claudeStreamOutput) Display(line string) []Event {
	var event claudeStreamEvent
	if err := json.Unmarshal([]byte(line), &event); err != nil {
		return nil
	}
	switch event.Type {
	case "assistant":
		if event.Message == nil {
			return nil
		}
		events := make([]Event, 0, len(event.Message.Content))
		for _, block := range event.Message.Content {
			switch block.Type {
			case "text":
				if strings.TrimSpace(block.Text) != "" {
					events = append(events, Event{
						Kind: "stdout", Content: truncateRunes(block.Text, 8000),
					})
				}
			case "tool_use":
				if strings.TrimSpace(block.Name) != "" {
					events = append(events, Event{
						Kind: "status", Content: "工具调用：" + block.Name,
					})
				}
			}
		}
		return events
	case "result":
		if event.IsError {
			return []Event{{
				Kind: "status",
				Content: "Claude 运行失败：" +
					truncateRunes(strings.TrimSpace(event.Result), 500),
			}}
		}
	}
	return nil
}

func (claudeStreamOutput) FinalText(raw string) (string, error) {
	var fallback []string
	var final string
	var lastErr error
	for _, line := range strings.Split(raw, "\n") {
		var event claudeStreamEvent
		if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &event); err != nil {
			continue
		}
		switch event.Type {
		case "assistant":
			if event.Message == nil {
				continue
			}
			for _, block := range event.Message.Content {
				if block.Type == "text" && strings.TrimSpace(block.Text) != "" {
					fallback = append(fallback, block.Text)
				}
			}
		case "result":
			if event.IsError {
				lastErr = fmt.Errorf(
					"claude reported an error: %s",
					truncateRunes(strings.TrimSpace(event.Result), 500),
				)
				continue
			}
			if strings.TrimSpace(event.Result) != "" {
				final = event.Result
			}
		}
	}
	if strings.TrimSpace(final) != "" {
		return final, nil
	}
	if lastErr != nil {
		return "", lastErr
	}
	return strings.Join(fallback, "\n"), nil
}

type codexJSONOutput struct{}

func (codexJSONOutput) Display(line string) []Event {
	var event map[string]any
	if err := json.Unmarshal([]byte(line), &event); err != nil {
		return nil
	}
	eventType := stringValue(event["type"])
	if eventType == "error" {
		return []Event{{
			Kind: "status", Content: "Codex：" + truncateRunes(stringValue(event["message"]), 500),
		}}
	}
	if eventType == "turn.failed" {
		return []Event{{
			Kind: "status", Content: "Codex 运行失败：" + truncateRunes(stringValue(event["message"]), 500),
		}}
	}
	if eventType != "item.completed" {
		return nil
	}
	item, _ := event["item"].(map[string]any)
	if item == nil {
		return nil
	}
	switch stringValue(item["type"]) {
	case "agent_message":
		text := stringValue(item["text"])
		if strings.TrimSpace(text) == "" {
			return nil
		}
		return []Event{{Kind: "stdout", Content: truncateRunes(text, 8000)}}
	case "command_execution":
		command := stringValue(item["command"])
		if strings.TrimSpace(command) == "" {
			return nil
		}
		return []Event{{Kind: "status", Content: "执行命令：" + truncateRunes(command, 300)}}
	case "mcp_tool_call":
		name := stringValue(item["name"])
		if strings.TrimSpace(name) == "" {
			return nil
		}
		return []Event{{Kind: "status", Content: "工具调用：" + name}}
	case "file_change":
		return []Event{{Kind: "status", Content: "文件已修改"}}
	}
	return nil
}

func (codexJSONOutput) FinalText(raw string) (string, error) {
	candidate := ""
	for _, line := range strings.Split(raw, "\n") {
		var event map[string]any
		if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &event); err != nil {
			continue
		}
		if text := codexMessageText(event); strings.TrimSpace(text) != "" {
			candidate = text
		}
	}
	return candidate, nil
}

type geminiJSONOutput struct{}

func (geminiJSONOutput) Display(string) []Event {
	return nil
}

func (geminiJSONOutput) FinalText(raw string) (string, error) {
	type geminiError struct {
		Message string `json:"message"`
		Code    int    `json:"code"`
	}
	type payload struct {
		Response string       `json:"response"`
		Error    *geminiError `json:"error"`
	}
	candidates := jsonObjectCandidates(strings.TrimSpace(raw))
	for index := len(candidates) - 1; index >= 0; index-- {
		var parsed payload
		if err := json.Unmarshal([]byte(candidates[index]), &parsed); err != nil {
			continue
		}
		if parsed.Error != nil {
			return "", fmt.Errorf("gemini reported an error: %s", parsed.Error.Message)
		}
		if strings.TrimSpace(parsed.Response) != "" {
			return parsed.Response, nil
		}
	}
	return "", nil
}

type piJSONOutput struct{}

type piMessage struct {
	Role    string `json:"role"`
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
}

type piEvent struct {
	Type     string      `json:"type"`
	Message  *piMessage  `json:"message"`
	Messages []piMessage `json:"messages"`
}

func (piJSONOutput) Display(line string) []Event {
	var event piEvent
	if err := json.Unmarshal([]byte(line), &event); err != nil {
		return nil
	}
	if event.Type != "turn_end" || event.Message == nil {
		return nil
	}
	text := piMessageText(event.Message)
	if strings.TrimSpace(text) == "" {
		return nil
	}
	return []Event{{Kind: "stdout", Content: truncateRunes(text, 8000)}}
}

func (piJSONOutput) FinalText(raw string) (string, error) {
	candidate := ""
	for _, line := range strings.Split(raw, "\n") {
		var event piEvent
		if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &event); err != nil {
			continue
		}
		switch event.Type {
		case "turn_end":
			if event.Message != nil {
				if text := piMessageText(event.Message); strings.TrimSpace(text) != "" {
					candidate = text
				}
			}
		case "agent_end":
			for index := len(event.Messages) - 1; index >= 0; index-- {
				message := event.Messages[index]
				if message.Role != "assistant" {
					continue
				}
				if text := piMessageText(&message); strings.TrimSpace(text) != "" {
					candidate = text
					break
				}
			}
		}
	}
	return candidate, nil
}

func piMessageText(message *piMessage) string {
	if message == nil || message.Role != "assistant" {
		return ""
	}
	parts := make([]string, 0, len(message.Content))
	for _, block := range message.Content {
		if block.Type == "text" && strings.TrimSpace(block.Text) != "" {
			parts = append(parts, block.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func stringValue(value any) string {
	text, _ := value.(string)
	return text
}
