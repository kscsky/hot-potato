package adapter

import (
	"strings"
	"testing"
	"time"
)

func TestClaudeStreamOutputExtractsFinalResult(t *testing.T) {
	raw := strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"s1"}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"处理完成"},{"type":"tool_use","id":"tool-1","name":"Read","input":{"file_path":"a.txt"}}]}}`,
		`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"tool-1","is_error":false,"content":"ok"}]}}`,
		`{"type":"result","subtype":"success","is_error":false,"result":"最终总结","total_cost_usd":0.12,"usage":{"input_tokens":100,"output_tokens":20,"cache_read_input_tokens":50}}`,
	}, "\n")
	format := &claudeStreamOutput{}
	format.Reset()
	final, err := format.FinalText(raw)
	if err != nil {
		t.Fatal(err)
	}
	if final != "最终总结" {
		t.Fatalf("final = %q", final)
	}

	var events []Event
	for _, line := range strings.Split(raw, "\n") {
		events = append(events, format.Display(line)...)
	}
	if len(events) != 2 {
		t.Fatalf("events = %+v", events)
	}
	if events[0].Payload["type"] != "think" || !strings.Contains(events[0].Content, "处理完成") {
		t.Fatalf("think event = %+v", events[0])
	}
	if events[1].Payload["type"] != "tool" || events[1].Payload["title"] != "Read" ||
		events[1].Payload["detail"] != "a.txt" {
		t.Fatalf("tool event = %+v", events[1])
	}
	usage := format.Usage()
	if usage.InputTokens != 100 || usage.OutputTokens != 20 ||
		usage.CacheReadTokens != 50 || usage.CostUSD != 0.12 || usage.ToolCalls != 1 {
		t.Fatalf("usage = %+v", usage)
	}
}

func TestClaudeStreamOutputReportsError(t *testing.T) {
	_, err := (claudeStreamOutput{}).FinalText(
		`{"type":"result","is_error":true,"result":"rate limited"}`,
	)
	if err == nil || !strings.Contains(err.Error(), "rate limited") {
		t.Fatalf("error = %v", err)
	}
}

func TestCodexJSONOutputExtractsAgentMessage(t *testing.T) {
	raw := strings.Join([]string{
		`{"type":"thread.started","thread_id":"t1"}`,
		`{"type":"item.completed","item":{"type":"agent_message","text":"第一段"}}`,
		`{"type":"item.completed","item":{"type":"agent_message","text":"最终总结"}}`,
		`{"type":"turn.completed","usage":{"input_tokens":1}}`,
	}, "\n")
	final, err := (codexJSONOutput{}).FinalText(raw)
	if err != nil {
		t.Fatal(err)
	}
	if final != "最终总结" {
		t.Fatalf("final = %q", final)
	}
	format := &codexJSONOutput{}
	format.Reset()
	format.Display(`{"type":"item.started","item":{"id":"c1","type":"command_execution","command":"go test ./..."}}`)
	events := format.Display(
		`{"type":"item.completed","item":{"id":"c1","type":"command_execution","command":"go test ./...","exit_code":0}}`,
	)
	if len(events) != 1 || events[0].Payload["type"] != "bash" ||
		events[0].Payload["title"] != "go test ./..." ||
		events[0].Payload["exit_code"] != 0 {
		t.Fatalf("events = %+v", events)
	}
}

func TestGeminiJSONOutputExtractsResponse(t *testing.T) {
	raw := `{"session_id":"s1","response":"最终总结","stats":{"total_tokens":1}}`
	final, err := (geminiJSONOutput{}).FinalText(raw)
	if err != nil {
		t.Fatal(err)
	}
	if final != "最终总结" {
		t.Fatalf("final = %q", final)
	}
	_, err = (geminiJSONOutput{}).FinalText(
		`{"session_id":"s1","error":{"type":"Error","message":"missing GEMINI_API_KEY","code":41}}`,
	)
	if err == nil || !strings.Contains(err.Error(), "GEMINI_API_KEY") {
		t.Fatalf("error = %v", err)
	}
}

func TestPiJSONOutputExtractsTurnEnd(t *testing.T) {
	raw := strings.Join([]string{
		`{"type":"turn_start"}`,
		`{"type":"turn_end","message":{"role":"assistant","content":[{"type":"text","text":"最终总结"}]}}`,
		`{"type":"agent_end","messages":[{"role":"assistant","content":[{"type":"text","text":"最终总结"}]}]}`,
	}, "\n")
	final, err := (piJSONOutput{}).FinalText(raw)
	if err != nil {
		t.Fatal(err)
	}
	if final != "最终总结" {
		t.Fatalf("final = %q", final)
	}
	format := &piJSONOutput{}
	format.Reset()
	format.Display(`{"type":"tool_execution_start","toolCallId":"t1","toolName":"read","args":{"path":"a.txt"}}`)
	events := format.Display(
		`{"type":"tool_execution_end","toolCallId":"t1","toolName":"read","isError":false}`,
	)
	if len(events) != 1 || events[0].Payload["type"] != "tool" ||
		events[0].Payload["title"] != "read" || events[0].Payload["detail"] != "a.txt" {
		t.Fatalf("events = %+v", events)
	}
	format.Display(`{"type":"turn_end","message":{"role":"assistant","usage":{"input":100,"output":20,"cacheRead":50,"cost":{"total":0.03}},"content":[{"type":"thinking","thinking":"先看文件"}]}}`)
	usage := format.Usage()
	if usage.InputTokens != 100 || usage.OutputTokens != 20 ||
		usage.CacheReadTokens != 50 || usage.CostUSD != 0.03 || usage.ToolCalls != 1 {
		t.Fatalf("usage = %+v", usage)
	}
}

func TestNewForIDSelectsStructuredOutput(t *testing.T) {
	cases := []struct {
		id    string
		args  []string
		want  string
		stdio bool
	}{
		{"claude", []string{"-p", "--output-format", "stream-json", "--verbose"}, "claude", false},
		{"codex", []string{"exec", "--json"}, "codex", false},
		{"gemini", []string{"--output-format", "json", "-p"}, "gemini", false},
		{"pi", []string{"-p", "--mode", "json"}, "pi", false},
		{"deepseek", []string{"--profile", "headless"}, "text", false},
		{"deepseek", []string{"--profile", "quickwork", "--stdio"}, "text", true},
	}
	for _, test := range cases {
		agent := NewForID(test.id, "cli", test.args, time.Second)
		if test.stdio != agent.StdioProtocol {
			t.Fatalf("%s stdio = %v", test.id, agent.StdioProtocol)
		}
		switch test.want {
		case "claude":
			if _, ok := agent.Output.(*claudeStreamOutput); !ok {
				t.Fatalf("%s output = %T", test.id, agent.Output)
			}
		case "codex":
			if _, ok := agent.Output.(*codexJSONOutput); !ok {
				t.Fatalf("%s output = %T", test.id, agent.Output)
			}
		case "gemini":
			if _, ok := agent.Output.(geminiJSONOutput); !ok {
				t.Fatalf("%s output = %T", test.id, agent.Output)
			}
		case "pi":
			if _, ok := agent.Output.(*piJSONOutput); !ok {
				t.Fatalf("%s output = %T", test.id, agent.Output)
			}
		case "text":
			if agent.Output != nil {
				t.Fatalf("%s output = %T", test.id, agent.Output)
			}
		}
	}
}
