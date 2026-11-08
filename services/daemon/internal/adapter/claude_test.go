package adapter

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestCLIHelper is executed as a child process by the adapter tests. It never
// runs real CLI logic; each mode reproduces one failure or lifecycle shape.
func TestCLIHelper(t *testing.T) {
	mode := helperArg("--hp-mode=")
	if mode == "" {
		return
	}
	heartbeat := helperArg("--hp-heartbeat=")

	switch mode {
	case "success":
		fmt.Fprint(os.Stdout, `{"delivered":"完成","summary":"子进程交付","next_brief":"继续","open_questions":[]}`)
		os.Exit(0)
	case "exit7":
		fmt.Fprintln(os.Stderr, "boom-secret")
		os.Exit(7)
	case "invalid":
		fmt.Fprintln(os.Stdout, "这里只有人类可读日志")
		fmt.Fprintln(os.Stdout, "没有交接 JSON")
		os.Exit(0)
	case "sleep":
		time.Sleep(60 * time.Second)
		os.Exit(0)
	case "spawn-child":
		cmd := exec.Command(os.Args[0],
			"-test.run=TestCLIHelper", "--",
			"--hp-mode=child-heartbeat", "--hp-heartbeat="+heartbeat,
		)
		if err := cmd.Start(); err != nil {
			fmt.Fprintln(os.Stderr, "spawn failed:", err)
			os.Exit(2)
		}
		time.Sleep(60 * time.Second)
		os.Exit(0)
	case "child-heartbeat":
		file, err := os.OpenFile(heartbeat, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			os.Exit(2)
		}
		for {
			fmt.Fprintln(file, time.Now().UnixNano())
			time.Sleep(100 * time.Millisecond)
		}
	}
}

func helperArg(prefix string) string {
	for _, arg := range os.Args {
		if strings.HasPrefix(arg, prefix) {
			return strings.TrimPrefix(arg, prefix)
		}
	}
	return ""
}

func helperArgs(mode string, extra ...string) []string {
	args := []string{"-test.run=TestCLIHelper", "--", "--hp-mode=" + mode}
	return append(args, extra...)
}

func newHelperAdapter(mode string, timeout time.Duration, extra ...string) *ClaudeCodeAdapter {
	return NewClaudeCodeAdapter(os.Args[0], helperArgs(mode, extra...), timeout)
}

type eventCollector struct {
	mu     sync.Mutex
	events []Event
}

func (c *eventCollector) emit(event Event) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.events = append(c.events, event)
	return nil
}

func (c *eventCollector) hasPrefix(prefix string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, event := range c.events {
		if strings.HasPrefix(event.Content, prefix) {
			return true
		}
	}
	return false
}

func TestParseResultHandlesProseAndFences(t *testing.T) {
	result, err := parseResult(`{"delivered":"完成","summary":"完成了任务","next_brief":"继续","open_questions":["问题一"]}`)
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary != "完成了任务" || result.NextBrief != "继续" || len(result.OpenQuestions) != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}

	for _, output := range []string{
		"执行过程\n{\"delivered\":\"完成\",\"summary\":\"完成了任务\"}\n",
		"```json\n{\"delivered\":\"完成\",\"summary\":\"代码块交接\"}\n```",
		`{"summary":"ok"} trailing`,
	} {
		result, err := parseResult(output)
		if err != nil {
			t.Fatalf("expected handoff extraction for %q: %v", output, err)
		}
		if result.Summary == "" {
			t.Fatalf("empty summary for %q", output)
		}
	}

	for _, output := range []string{
		"没有 JSON，只是一些日志",
		`{"delivered":"完成"}`,
		`{"note":"不是交接"}`,
	} {
		if _, err := parseResult(output); err == nil {
			t.Fatalf("expected strict handoff rejection for %q", output)
		}
	}
}

func TestClaudeCodeAdapterSuccess(t *testing.T) {
	events := &eventCollector{}
	result, err := newHelperAdapter("success", 10*time.Second).Run(context.Background(), Invocation{
		WorkDir: t.TempDir(), AgentName: "Mash", HasNext: true,
	}, events.emit)
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary != "子进程交付" || result.NextBrief != "继续" {
		t.Fatalf("result = %+v", result)
	}
}

func TestClaudeCodeAdapterExecutableNotFound(t *testing.T) {
	agent := NewClaudeCodeAdapter("hp-cli-that-does-not-exist-"+fmt.Sprint(time.Now().UnixNano()),
		nil, 5*time.Second)
	_, err := agent.Run(context.Background(), Invocation{WorkDir: t.TempDir()}, func(Event) error { return nil })
	if !errors.Is(err, ErrExecutableNotFound) {
		t.Fatalf("error = %v, want ErrExecutableNotFound", err)
	}
}

func TestClaudeCodeAdapterStartFailure(t *testing.T) {
	workDir := filepath.Join(t.TempDir(), "missing-workdir")
	_, err := newHelperAdapter("success", 5*time.Second).Run(context.Background(), Invocation{
		WorkDir: workDir,
	}, func(Event) error { return nil })
	if !errors.Is(err, ErrStart) {
		t.Fatalf("error = %v, want ErrStart", err)
	}
}

func TestClaudeCodeAdapterNonZeroExit(t *testing.T) {
	_, err := newHelperAdapter("exit7", 10*time.Second).Run(context.Background(), Invocation{
		WorkDir: t.TempDir(),
	}, func(Event) error { return nil })
	var exit *ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("error = %v, want ExitError", err)
	}
	if exit.Code != 7 || !strings.Contains(exit.StderrTail, "boom-secret") {
		t.Fatalf("exit error = %+v", exit)
	}
	if !errors.Is(err, ErrExit) {
		t.Fatalf("error = %v, want ErrExit", err)
	}
}

func TestClaudeCodeAdapterInvalidHandoff(t *testing.T) {
	events := &eventCollector{}
	_, err := newHelperAdapter("invalid", 10*time.Second).Run(context.Background(), Invocation{
		WorkDir: t.TempDir(),
	}, events.emit)
	if !errors.Is(err, ErrInvalidHandoff) {
		t.Fatalf("error = %v, want ErrInvalidHandoff", err)
	}
	if !events.hasPrefix("invalid_handoff:") {
		t.Fatalf("events = %+v, want invalid_handoff tail", events.events)
	}
}

func TestClaudeCodeAdapterTimeout(t *testing.T) {
	start := time.Now()
	_, err := newHelperAdapter("sleep", 300*time.Millisecond).Run(context.Background(), Invocation{
		WorkDir: t.TempDir(),
	}, func(Event) error { return nil })
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("error = %v, want ErrTimeout", err)
	}
	if elapsed := time.Since(start); elapsed > 15*time.Second {
		t.Fatalf("timeout took too long: %s", elapsed)
	}
}

func TestClaudeCodeAdapterCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(300 * time.Millisecond)
		cancel()
	}()
	_, err := newHelperAdapter("sleep", 30*time.Second).Run(ctx, Invocation{
		WorkDir: t.TempDir(),
	}, func(Event) error { return nil })
	if !errors.Is(err, ErrCancelled) {
		t.Fatalf("error = %v, want ErrCancelled", err)
	}
}

func TestClaudeCodeAdapterCancellationKillsProcessTree(t *testing.T) {
	heartbeat := filepath.Join(t.TempDir(), "heartbeat.log")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := newHelperAdapter("spawn-child", 30*time.Second, "--hp-heartbeat="+heartbeat).
			Run(ctx, Invocation{WorkDir: t.TempDir()}, func(Event) error { return nil })
		done <- err
	}()

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if info, err := os.Stat(heartbeat); err == nil && info.Size() > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	before, err := os.Stat(heartbeat)
	if err != nil || before.Size() == 0 {
		cancel()
		t.Fatalf("child did not start writing heartbeat: %v", err)
	}

	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, ErrCancelled) {
			t.Fatalf("error = %v, want ErrCancelled", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("adapter did not return after cancellation")
	}

	time.Sleep(500 * time.Millisecond)
	first, err := os.Stat(heartbeat)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(700 * time.Millisecond)
	second, err := os.Stat(heartbeat)
	if err != nil {
		t.Fatal(err)
	}
	if second.Size() != first.Size() {
		t.Fatalf("child process survived cancellation: %d -> %d bytes", first.Size(), second.Size())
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
