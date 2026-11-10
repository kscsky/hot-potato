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
	Reset()
	Usage() Usage
}

func NewForID(id, cliPath string, args []string, timeout time.Duration) *ClaudeCodeAdapter {
	agent := NewCLIAdapter(id, cliPath, args, timeout)
	switch id {
	case "claude":
		if argValue(args, "--output-format") == "stream-json" ||
			argValue(args, "--output-format") == "json" {
			agent.Output = &claudeStreamOutput{}
		}
	case "codex":
		if hasArg(args, "--json") {
			agent.Output = &codexJSONOutput{}
		}
	case "gemini":
		if argValue(args, "--output-format") == "json" || argValue(args, "-o") == "json" {
			agent.Output = geminiJSONOutput{}
		}
	case "pi":
		if argValue(args, "--mode") == "json" {
			agent.Output = &piJSONOutput{}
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

func (textOutput) Reset() {}

func (textOutput) Usage() Usage { return Usage{} }

func (textOutput) Display(line string) []Event {
	if looksLikeResultJSON(line) {
		return nil
	}
	return []Event{{Kind: "stdout", Content: truncateRunes(line, 8000)}}
}

func (textOutput) FinalText(raw string) (string, error) {
	return strings.TrimSpace(raw), nil
}

func looksLikeResultJSON(value string) bool {
	trimmed := strings.TrimSpace(value)
	if !strings.HasPrefix(trimmed, "{") {
		return false
	}
	var object map[string]any
	if err := json.Unmarshal([]byte(trimmed), &object); err != nil {
		return false
	}
	for _, key := range []string{"delivered", "summary", "next_brief"} {
		if _, ok := object[key]; ok {
			return true
		}
	}
	return false
}

type claudePendingTool struct {
	name    string
	input   map[string]any
	started time.Time
}

type claudeStreamOutput struct {
	pendingText strings.Builder
	tools       map[string]claudePendingTool
	usage       Usage
}

func (c *claudeStreamOutput) Reset() {
	c.pendingText.Reset()
	c.tools = map[string]claudePendingTool{}
	c.usage = Usage{}
}

func (c *claudeStreamOutput) Usage() Usage { return c.usage }

type claudeStreamEvent struct {
	Type         string  `json:"type"`
	Subtype      string  `json:"subtype"`
	IsError      bool    `json:"is_error"`
	Result       string  `json:"result"`
	TotalCostUSD float64 `json:"total_cost_usd"`
	Usage        *struct {
		InputTokens          int64 `json:"input_tokens"`
		OutputTokens         int64 `json:"output_tokens"`
		CacheReadInputTokens int64 `json:"cache_read_input_tokens"`
	} `json:"usage"`
	Message *struct {
		Role    string `json:"role"`
		Content []struct {
			Type      string         `json:"type"`
			Text      string         `json:"text"`
			Thinking  string         `json:"thinking"`
			Name      string         `json:"name"`
			ID        string         `json:"id"`
			ToolUseID string         `json:"tool_use_id"`
			IsError   bool           `json:"is_error"`
			Input     map[string]any `json:"input"`
		} `json:"content"`
	} `json:"message"`
}

func (c *claudeStreamOutput) Display(line string) []Event {
	var event claudeStreamEvent
	if err := json.Unmarshal([]byte(line), &event); err != nil {
		return nil
	}
	if c.tools == nil {
		c.tools = map[string]claudePendingTool{}
	}
	switch event.Type {
	case "assistant":
		if event.Message == nil {
			return nil
		}
		events := make([]Event, 0, len(event.Message.Content))
		for _, block := range event.Message.Content {
			switch block.Type {
			case "thinking":
				if strings.TrimSpace(block.Thinking) != "" {
					events = append(events, structuredStatus(
						eventThink, "思考", truncateRunes(strings.TrimSpace(block.Thinking), 1000), nil,
					))
				}
			case "text":
				if strings.TrimSpace(block.Text) != "" {
					c.pendingText.WriteString(block.Text)
					c.pendingText.WriteString("\n")
				}
			case "tool_use":
				c.flushPendingText(&events)
				if strings.TrimSpace(block.Name) == "" {
					continue
				}
				c.usage.ToolCalls++
				c.tools[block.ID] = claudePendingTool{
					name: block.Name, input: block.Input, started: time.Now(),
				}
			}
		}
		return events
	case "user":
		if event.Message == nil {
			return nil
		}
		events := make([]Event, 0, len(event.Message.Content))
		for _, block := range event.Message.Content {
			if block.Type != "tool_result" {
				continue
			}
			pending, ok := c.tools[block.ToolUseID]
			if !ok {
				continue
			}
			delete(c.tools, block.ToolUseID)
			duration := time.Since(pending.started).Milliseconds()
			events = append(events, toolEvent(
				pending.name, toolDetail(pending.input), duration, block.IsError, nil,
			))
		}
		return events
	case "result":
		if event.Usage != nil {
			c.usage.InputTokens += event.Usage.InputTokens
			c.usage.OutputTokens += event.Usage.OutputTokens
			c.usage.CacheReadTokens += event.Usage.CacheReadInputTokens
		}
		c.usage.CostUSD += event.TotalCostUSD
		if event.IsError {
			c.pendingText.Reset()
			return nil
		}
		// The result is the final answer or handoff; it belongs in the result
		// card, not the run log.
		c.pendingText.Reset()
	}
	return nil
}

func (c *claudeStreamOutput) flushPendingText(events *[]Event) {
	text := strings.TrimSpace(c.pendingText.String())
	c.pendingText.Reset()
	if text == "" {
		return
	}
	*events = append(*events, structuredStatus(
		eventThink, "思考", truncateRunes(text, 1200), nil,
	))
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

type codexPendingCommand struct {
	command string
	started time.Time
}

type codexJSONOutput struct {
	commands map[string]codexPendingCommand
	usage    Usage
}

func (c *codexJSONOutput) Reset() {
	c.commands = map[string]codexPendingCommand{}
	c.usage = Usage{}
}

func (c *codexJSONOutput) Usage() Usage { return c.usage }

func (c *codexJSONOutput) Display(line string) []Event {
	var event map[string]any
	if err := json.Unmarshal([]byte(line), &event); err != nil {
		return nil
	}
	if c.commands == nil {
		c.commands = map[string]codexPendingCommand{}
	}
	eventType := stringValue(event["type"])
	switch eventType {
	case "error", "turn.failed":
		return nil
	case "turn.completed":
		if usage, ok := event["usage"].(map[string]any); ok {
			c.usage.InputTokens += int64Value(usage["input_tokens"])
			c.usage.OutputTokens += int64Value(usage["output_tokens"])
			c.usage.CacheReadTokens += int64Value(usage["cached_input_tokens"])
		}
		return nil
	case "item.started":
		item, _ := event["item"].(map[string]any)
		if item == nil || stringValue(item["type"]) != "command_execution" {
			return nil
		}
		key := codexItemKey(item)
		c.commands[key] = codexPendingCommand{
			command: stringValue(item["command"]), started: time.Now(),
		}
		return nil
	case "item.completed":
		item, _ := event["item"].(map[string]any)
		if item == nil {
			return nil
		}
		switch stringValue(item["type"]) {
		case "agent_message":
			// Final answer/handoff; not a run-log line.
			return nil
		case "command_execution":
			key := codexItemKey(item)
			pending := c.commands[key]
			delete(c.commands, key)
			command := strings.TrimSpace(stringValue(item["command"]))
			if command == "" {
				command = pending.command
			}
			duration := int64(0)
			if !pending.started.IsZero() {
				duration = time.Since(pending.started).Milliseconds()
			}
			exitCode, hasExit := intValue(item["exit_code"])
			c.usage.ToolCalls++
			return []Event{commandEvent(
				command, commandOutputDetail(item), duration, exitCode, hasExit,
				hasExit && exitCode != 0,
			)}
		case "file_change":
			c.usage.ToolCalls++
			return []Event{toolEvent(
				"文件修改", codexFileChangeDetail(item), 0, false, nil,
			)}
		case "mcp_tool_call":
			name := stringValue(item["name"])
			if name == "" {
				name = "工具调用"
			}
			arguments, _ := item["arguments"].(map[string]any)
			c.usage.ToolCalls++
			return []Event{toolEvent(name, toolDetail(arguments), 0, false, nil)}
		}
	}
	return nil
}

func codexItemKey(item map[string]any) string {
	if id := stringValue(item["id"]); id != "" {
		return id
	}
	if command := stringValue(item["command"]); command != "" {
		return command
	}
	return fmt.Sprintf("%p", item)
}

func commandOutputDetail(item map[string]any) string {
	output := stringValue(item["aggregated_output"])
	lines := strings.Split(strings.TrimSpace(output), "\n")
	for index := len(lines) - 1; index >= 0; index-- {
		if strings.TrimSpace(lines[index]) != "" {
			return truncateRunes(strings.TrimSpace(lines[index]), 300)
		}
	}
	return ""
}

func codexFileChangeDetail(item map[string]any) string {
	changes, _ := item["changes"].([]any)
	paths := make([]string, 0, len(changes))
	for _, raw := range changes {
		change, _ := raw.(map[string]any)
		path := stringValue(change["path"])
		if path == "" {
			path = stringValue(change["file"])
		}
		if path != "" {
			paths = append(paths, path)
		}
	}
	return truncateRunes(strings.Join(paths, ", "), 500)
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

func (geminiJSONOutput) Reset() {}

func (geminiJSONOutput) Usage() Usage { return Usage{} }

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

type piPendingTool struct {
	name    string
	args    map[string]any
	started time.Time
}

type piJSONOutput struct {
	tools map[string]piPendingTool
	usage Usage
}

func (p *piJSONOutput) Reset() {
	p.tools = map[string]piPendingTool{}
	p.usage = Usage{}
}

func (p *piJSONOutput) Usage() Usage { return p.usage }

type piUsage struct {
	Input       int64 `json:"input"`
	Output      int64 `json:"output"`
	CacheRead   int64 `json:"cacheRead"`
	TotalTokens int64 `json:"totalTokens"`
	Cost        *struct {
		Total float64 `json:"total"`
	} `json:"cost"`
}

type piMessage struct {
	Role    string   `json:"role"`
	Usage   *piUsage `json:"usage"`
	Content []struct {
		Type      string         `json:"type"`
		Text      string         `json:"text"`
		Thinking  string         `json:"thinking"`
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	} `json:"content"`
}

type piEvent struct {
	Type       string         `json:"type"`
	Message    *piMessage     `json:"message"`
	Messages   []piMessage    `json:"messages"`
	ToolCallID string         `json:"toolCallId"`
	ToolName   string         `json:"toolName"`
	Args       map[string]any `json:"args"`
	IsError    bool           `json:"isError"`
	Usage      *piUsage       `json:"usage"`
}

func (p *piJSONOutput) Display(line string) []Event {
	var event piEvent
	if err := json.Unmarshal([]byte(line), &event); err != nil {
		return nil
	}
	if p.tools == nil {
		p.tools = map[string]piPendingTool{}
	}
	switch event.Type {
	case "tool_execution_start":
		if event.ToolCallID == "" {
			return nil
		}
		p.tools[event.ToolCallID] = piPendingTool{
			name: event.ToolName, args: event.Args, started: time.Now(),
		}
		return nil
	case "tool_execution_end":
		pending, ok := p.tools[event.ToolCallID]
		if !ok {
			pending = piPendingTool{name: event.ToolName, args: event.Args, started: time.Now()}
		}
		delete(p.tools, event.ToolCallID)
		duration := time.Since(pending.started).Milliseconds()
		name := pending.name
		if name == "" {
			name = event.ToolName
		}
		p.usage.ToolCalls++
		if strings.EqualFold(name, "bash") || strings.EqualFold(name, "shell") {
			if command := stringValue(pending.args["command"]); command != "" {
				exitCode := 0
				if event.IsError {
					exitCode = 1
				}
				return []Event{commandEvent(
					command, "", duration, exitCode, true, event.IsError,
				)}
			}
		}
		return []Event{toolEvent(name, toolDetail(pending.args), duration, event.IsError, nil)}
	case "turn_end":
		usage := event.Usage
		if usage == nil && event.Message != nil {
			usage = event.Message.Usage
		}
		if usage != nil {
			p.usage.InputTokens += usage.Input
			p.usage.OutputTokens += usage.Output
			p.usage.CacheReadTokens += usage.CacheRead
			if usage.Cost != nil {
				p.usage.CostUSD += usage.Cost.Total
			}
		}
		if event.Message != nil {
			thinking := piThinkingText(event.Message)
			if thinking != "" {
				return []Event{structuredStatus(
					eventThink, "思考", truncateRunes(thinking, 1000), nil,
				)}
			}
		}
	}
	return nil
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

func piThinkingText(message *piMessage) string {
	if message == nil || message.Role != "assistant" {
		return ""
	}
	parts := make([]string, 0, len(message.Content))
	for _, block := range message.Content {
		if block.Type == "thinking" && strings.TrimSpace(block.Thinking) != "" {
			parts = append(parts, block.Thinking)
		}
	}
	return strings.Join(parts, "\n")
}

func stringValue(value any) string {
	text, _ := value.(string)
	return text
}

func intValue(value any) (int, bool) {
	switch typed := value.(type) {
	case float64:
		return int(typed), true
	case int:
		return typed, true
	default:
		return 0, false
	}
}

func int64Value(value any) int64 {
	number, _ := intValue(value)
	return int64(number)
}
