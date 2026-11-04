package adapter

import (
	"context"
	"testing"
	"time"
)

func TestParseResultFindsEmbeddedJSON(t *testing.T) {
	output := `这里是执行过程
{"delivered":"完成","summary":"完成了任务","next_brief":"继续","open_questions":["问题一"]}
`
	result := parseResult(output)
	if result.Summary != "完成了任务" || result.NextBrief != "继续" {
		t.Fatalf("unexpected result: %+v", result)
	}
	if len(result.OpenQuestions) != 1 {
		t.Fatalf("questions = %v", result.OpenQuestions)
	}
}

func TestParseResultFallsBackToText(t *testing.T) {
	result := parseResult("没有 JSON，只是一些日志")
	if result.Summary != "没有 JSON，只是一些日志" {
		t.Fatalf("fallback summary = %q", result.Summary)
	}
}

func TestFakeAdapter(t *testing.T) {
	fake := &FakeAdapter{Delay: 10 * time.Millisecond}
	var events []Event
	result, err := fake.Run(context.Background(), Invocation{
		TurnTitle: "第一棒", AgentName: "Mash", HasNext: true,
	}, func(event Event) error {
		events = append(events, event)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary == "" || result.NextBrief == "" {
		t.Fatalf("result = %+v", result)
	}
	if len(events) == 0 {
		t.Fatal("fake adapter emitted no events")
	}
}

func TestFakeAdapterRespectsCancellation(t *testing.T) {
	fake := &FakeAdapter{Delay: 2 * time.Second}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := fake.Run(ctx, Invocation{}, func(Event) error { return nil }); err == nil {
		t.Fatal("expected cancellation error")
	}
}
