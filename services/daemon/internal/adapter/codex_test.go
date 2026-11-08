package adapter

import (
	"strings"
	"testing"
)

func TestCodexParserAcceptsJSONLAgentMessage(t *testing.T) {
	output := strings.Join([]string{
		`{"type":"thread.started","thread_id":"t1"}`,
		`{"type":"item.completed","item":{"type":"agent_message","text":"{\"delivered\":\"完成\",\"summary\":\"完成交接\",\"next_brief\":\"复核\",\"open_questions\":[],\"citations\":[]}"}}`,
		`{"type":"turn.completed","usage":{"input_tokens":1}}`,
	}, "\n")
	result, err := parseCodexOutput(output)
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary != "完成交接" || result.NextBrief != "复核" {
		t.Fatalf("result = %+v", result)
	}
}

func TestCodexParserAcceptsFinalJSON(t *testing.T) {
	result, err := parseCodexOutput(
		`{"delivered":"完成","summary":"直接输出","next_brief":"","open_questions":[],"citations":[]}`,
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary != "直接输出" {
		t.Fatalf("result = %+v", result)
	}
}

func TestCodexParserRejectsMissingHandoff(t *testing.T) {
	if _, err := parseCodexOutput(`{"type":"turn.completed"}`); err == nil {
		t.Fatal("expected error for missing agent message")
	}
	if _, err := parseCodexOutput(
		`{"type":"item.completed","item":{"type":"agent_message","text":"我只是普通文本"}}`,
	); err == nil {
		t.Fatal("expected error for non-JSON handoff")
	}
}
