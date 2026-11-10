package adapter

import (
	"strings"
	"testing"
	"time"
)

func TestClaudeStreamOutputExtractsFinalResult(t *testing.T) {
	raw := strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"s1"}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"处理完成"},{"type":"tool_use","name":"Read"}]}}`,
		`{"type":"result","subtype":"success","is_error":false,"result":"最终总结"}`,
	}, "\n")
	format := claudeStreamOutput{}
	final, err := format.FinalText(raw)
	if err != nil {
		t.Fatal(err)
	}
	if final != "最终总结" {
		t.Fatalf("final = %q", final)
	}
	events := format.Display(
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"处理完成"},{"type":"tool_use","name":"Read"}]}}`,
	)
	if len(events) != 2 || events[0].Content != "处理完成" || events[1].Content != "工具调用：Read" {
		t.Fatalf("events = %+v", events)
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
	events := (codexJSONOutput{}).Display(
		`{"type":"item.completed","item":{"type":"command_execution","command":"go test ./..."}}`,
	)
	if len(events) != 1 || !strings.Contains(events[0].Content, "go test") {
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
	events := (piJSONOutput{}).Display(
		`{"type":"turn_end","message":{"role":"assistant","content":[{"type":"text","text":"处理完成"}]}}`,
	)
	if len(events) != 1 || events[0].Content != "处理完成" {
		t.Fatalf("events = %+v", events)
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
			if _, ok := agent.Output.(claudeStreamOutput); !ok {
				t.Fatalf("%s output = %T", test.id, agent.Output)
			}
		case "codex":
			if _, ok := agent.Output.(codexJSONOutput); !ok {
				t.Fatalf("%s output = %T", test.id, agent.Output)
			}
		case "gemini":
			if _, ok := agent.Output.(geminiJSONOutput); !ok {
				t.Fatalf("%s output = %T", test.id, agent.Output)
			}
		case "pi":
			if _, ok := agent.Output.(piJSONOutput); !ok {
				t.Fatalf("%s output = %T", test.id, agent.Output)
			}
		case "text":
			if agent.Output != nil {
				t.Fatalf("%s output = %T", test.id, agent.Output)
			}
		}
	}
}
