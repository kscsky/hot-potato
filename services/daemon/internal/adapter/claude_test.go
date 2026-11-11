package adapter

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
	case "prose-then-json":
		if strings.Contains(lastHelperArg(), "交接格式转换器") {
			fmt.Fprint(os.Stdout,
				`{"delivered":"转换后的交付","summary":"转换后的摘要","next_brief":"继续","open_questions":[],"citations":[]}`)
		} else {
			fmt.Fprintln(os.Stdout, "第一棒已交接。")
			fmt.Fprintln(os.Stdout, "人类可读的工作总结，没有交接 JSON。")
		}
		os.Exit(0)
	case "write-handoff":
		handoff := `{"delivered":"文件交付","summary":"从运行目录文件读取的交接","next_brief":"继续","open_questions":[],"citations":[]}`
		if err := os.WriteFile("HANDOFF.json", []byte(handoff), 0o600); err != nil {
			fmt.Fprintln(os.Stderr, "write handoff failed:", err)
			os.Exit(2)
		}
		fmt.Fprintln(os.Stdout, "已把交接写入 HANDOFF.json。")
		os.Exit(0)
	case "clarify-valid":
		fmt.Fprint(os.Stdout,
			`{"status":"ready","message":"直接清楚","understanding":{"task":"t","decisions":[],"plan":[],"risks":[]},"assumptions":[]}`)
		os.Exit(0)
	case "clarify-broken-then-repaired":
		if strings.Contains(lastHelperArg(), "预检结果格式转换器") {
			fmt.Fprint(os.Stdout,
				`{"status":"ready","message":"修复完成","understanding":{"task":"修复后的理解","decisions":[],"plan":[],"risks":[]},"assumptions":[]}`)
		} else {
			// 模拟真实故障：risks 数组后漏了逗号，JSON 语法损坏。
			fmt.Fprint(os.Stdout, "{\"status\":\"ready\",\"message\":\"m\",\"understanding\":{\"task\":\"t\",\"decisions\":[],\"plan\":[],\"risks\":[\"a\"]}\n\n\"assumptions\":[]}")
		}
		os.Exit(0)
	case "clarify-broken-unfixable":
		fmt.Fprintln(os.Stdout, "预检助手的人类可读碎碎念，没有任何 JSON。")
		os.Exit(0)
	case "delivered-only":
		fmt.Fprint(os.Stdout, `{"delivered":"只有交付，没有摘要","open_questions":[]}`)
		os.Exit(0)
	case "invocation-prose-then-json":
		if strings.Contains(lastHelperArg(), "调用结果格式转换器") {
			fmt.Fprint(os.Stdout, `{"delivered":"转换交付","summary":"转换摘要"}`)
		} else {
			fmt.Fprintln(os.Stdout, "这里是直接调用的自然语言回复。")
		}
		os.Exit(0)
	case "missing-next-then-json":
		if strings.Contains(lastHelperArg(), "交接格式转换器") {
			fmt.Fprint(os.Stdout,
				`{"delivered":"转换后的交付","summary":"转换后的摘要","next_brief":"下一棒继续","open_questions":[],"citations":[]}`)
		} else {
			fmt.Fprint(os.Stdout,
				`{"delivered":"第一版交付","summary":"第一版摘要","next_brief":"","open_questions":[],"citations":[]}`)
		}
		os.Exit(0)
	case "write-invalid-handoff":
		if strings.Contains(lastHelperArg(), "交接格式转换器") {
			fmt.Fprint(os.Stdout,
				`{"delivered":"转换后的交付","summary":"转换后的摘要","next_brief":"下一棒继续","open_questions":[],"citations":[]}`)
			os.Exit(0)
		}
		handoff := `{"delivered":"文件交付","summary":"文件里的摘要","next_brief":"","open_questions":[],"citations":[]}`
		if err := os.WriteFile("HANDOFF.json", []byte(handoff), 0o600); err != nil {
			fmt.Fprintln(os.Stderr, "write handoff failed:", err)
			os.Exit(2)
		}
		fmt.Fprintln(os.Stdout, "文件已写入，但本棒没有输出交接 JSON。")
		os.Exit(0)
	case "prose-with-comment-check":
		if strings.Contains(lastHelperArg(), "交接格式转换器") {
			prompt := lastHelperArg()
			if !strings.Contains(prompt, "最近评论（仅作参考上下文") ||
				!strings.Contains(prompt, "参考评论内容") {
				fmt.Fprintln(os.Stderr, "conversion prompt missing comment context")
				os.Exit(3)
			}
			fmt.Fprint(os.Stdout,
				`{"delivered":"带评论的转换","summary":"转换时带上了评论","next_brief":"继续","open_questions":[],"citations":[]}`)
			os.Exit(0)
		}
		fmt.Fprintln(os.Stdout, "只有人类可读总结，没有交接 JSON。")
		os.Exit(0)
	case "prose-then-sleep":
		if strings.Contains(lastHelperArg(), "交接格式转换器") {
			time.Sleep(60 * time.Second)
			os.Exit(0)
		}
		fmt.Fprintln(os.Stdout, "只有人类可读总结，没有交接 JSON。")
		os.Exit(0)
	case "stdio":
		scanner := bufio.NewScanner(os.Stdin)
		if !scanner.Scan() {
			fmt.Fprintln(os.Stderr, "missing execute frame")
			os.Exit(2)
		}
		var request struct {
			V         int    `json:"v"`
			Type      string `json:"type"`
			RequestID string `json:"request_id"`
			Cwd       string `json:"cwd"`
			Prompt    string `json:"prompt"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &request); err != nil ||
			request.V != 1 || request.Type != "execute" ||
			request.RequestID == "" || request.Cwd == "" || request.Prompt == "" {
			fmt.Fprintln(os.Stderr, "invalid execute frame")
			os.Exit(2)
		}
		ready, _ := json.Marshal(map[string]string{"type": "ready"})
		fmt.Fprintln(os.Stdout, string(ready))
		text, _ := json.Marshal(map[string]string{
			"type": "text", "content": "处理中",
		})
		fmt.Fprintln(os.Stdout, string(text))
		result, _ := json.Marshal(map[string]string{
			"type":   "result",
			"status": "completed",
			"output": `{"delivered":"stdio 交付","summary":"stdio 结果帧摘要","next_brief":"继续","open_questions":[],"citations":[]}`,
		})
		fmt.Fprintln(os.Stdout, string(result))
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

func lastHelperArg() string {
	if len(os.Args) == 0 {
		return ""
	}
	return os.Args[len(os.Args)-1]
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

func TestValidateHandoffMirrorsAPIRules(t *testing.T) {
	result := Result{Summary: "摘要", NextBrief: ""}
	if err := validateHandoff(&result, true); err == nil {
		t.Fatal("expected missing next_brief to fail")
	}
	result.NextBrief = "继续"
	if err := validateHandoff(&result, true); err != nil {
		t.Fatal(err)
	}
	if err := validateHandoff(&result, false); err != nil {
		t.Fatal(err)
	}

	result.Summary = strings.Repeat("摘", 4001)
	if err := validateHandoff(&result, true); err == nil {
		t.Fatal("expected oversized summary to fail")
	}
	result.Summary = "摘要"
	result.OpenQuestions = make([]string, 51)
	if err := validateHandoff(&result, true); err != nil {
		t.Fatalf("empty questions should be filtered before the limit check: %v", err)
	}
	if len(result.OpenQuestions) != 0 {
		t.Fatalf("empty questions were not normalized: %v", result.OpenQuestions)
	}

	result.OpenQuestions = []string{"  " + strings.Repeat("问", 500) + "  "}
	if err := validateHandoff(&result, true); err != nil {
		t.Fatalf("trimmed question should be accepted: %v", err)
	}
	if result.OpenQuestions[0] != strings.Repeat("问", 500) {
		t.Fatalf("question was not trimmed: %q", result.OpenQuestions[0])
	}

	result.OpenQuestions = make([]string, 51)
	for index := range result.OpenQuestions {
		result.OpenQuestions[index] = "问题"
	}
	if err := validateHandoff(&result, true); err == nil {
		t.Fatal("expected too many non-empty questions to fail")
	}
	result.OpenQuestions = []string{strings.Repeat("问", 501)}
	if err := validateHandoff(&result, true); err == nil {
		t.Fatal("expected oversized question to fail")
	}
}

func TestPromptFileArgumentForBatchShims(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("batch shims are Windows-only")
	}
	dir := t.TempDir()
	prompt := "第一行\n{\"summary\":\"带引号的多行任务\"}"
	arg, cleanup, err := promptFileArgument(filepath.Join(dir, "dsh.cmd"), dir, prompt)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(arg) == "" || strings.Contains(arg, "\n") {
		t.Fatalf("argument = %q", arg)
	}
	matches, err := filepath.Glob(filepath.Join(dir, ".hotpotato-prompt-*"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("prompt files = %v, err = %v", matches, err)
	}
	body, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != prompt {
		t.Fatalf("prompt body = %q", string(body))
	}
	cleanup()
	if _, err := os.Stat(matches[0]); !os.IsNotExist(err) {
		t.Fatalf("prompt file was not removed: %v", err)
	}

	arg, _, err = promptFileArgument(filepath.Join(dir, "claude.exe"), dir, prompt)
	if err != nil {
		t.Fatal(err)
	}
	if arg != prompt {
		t.Fatalf("exe argument was replaced: %q", arg)
	}
}

func TestParseResultCoercesStringLists(t *testing.T) {
	result, err := parseResult(
		`{"delivered":["第一项","第二项"],"summary":["摘要一","摘要二"],"next_brief":["继续"],"open_questions":["问题"],"citations":["M1"]}`,
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Delivered != "第一项\n第二项" || result.Summary != "摘要一\n摘要二" {
		t.Fatalf("result = %+v", result)
	}
	if result.NextBrief != "继续" || len(result.OpenQuestions) != 1 || len(result.Citations) != 1 {
		t.Fatalf("result = %+v", result)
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

func TestClaudeCodeAdapterClarifyValidSkipsRepair(t *testing.T) {
	events := &eventCollector{}
	result, err := newHelperAdapter("clarify-valid", 10*time.Second).Run(
		context.Background(),
		Invocation{Mode: "clarify", WorkDir: t.TempDir(), AgentName: "Mash"},
		events.emit,
	)
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(result.Clarify, &payload); err != nil || payload.Status != "ready" {
		t.Fatalf("clarify = %s, err = %v", result.Clarify, err)
	}
	if events.hasPrefix("预检输出不是合法 JSON") {
		t.Fatalf("valid clarify output must not trigger repair: %+v", events.events)
	}
}

func TestClaudeCodeAdapterRepairsMalformedClarify(t *testing.T) {
	events := &eventCollector{}
	result, err := newHelperAdapter("clarify-broken-then-repaired", 10*time.Second).Run(
		context.Background(),
		Invocation{Mode: "clarify", WorkDir: t.TempDir(), AgentName: "Mash"},
		events.emit,
	)
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(result.Clarify, &payload); err != nil || payload.Status != "ready" {
		t.Fatalf("clarify = %s, err = %v", result.Clarify, err)
	}
	if !events.hasPrefix("预检输出不是合法 JSON") {
		t.Fatalf("repair status event missing: %+v", events.events)
	}
}

func TestClaudeCodeAdapterClarifyUnfixableFails(t *testing.T) {
	_, err := newHelperAdapter("clarify-broken-unfixable", 10*time.Second).Run(
		context.Background(),
		Invocation{Mode: "clarify", WorkDir: t.TempDir(), AgentName: "Mash"},
		func(Event) error { return nil },
	)
	if !errors.Is(err, ErrInvalidInvocation) {
		t.Fatalf("error = %v, want ErrInvalidInvocation", err)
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

func TestClaudeCodeAdapterConvertsProseHandoff(t *testing.T) {
	events := &eventCollector{}
	result, err := newHelperAdapter("prose-then-json", 10*time.Second).Run(
		context.Background(),
		Invocation{WorkDir: t.TempDir(), AgentName: "Mash", HasNext: true},
		events.emit,
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary != "转换后的摘要" || result.NextBrief != "继续" {
		t.Fatalf("result = %+v", result)
	}
	if !events.hasPrefix("最终输出不是有效交接") {
		t.Fatalf("conversion status event missing: %+v", events.events)
	}
}

func TestClaudeCodeAdapterAcceptsDeliveredOnlyInvocation(t *testing.T) {
	result, err := newHelperAdapter("delivered-only", 10*time.Second).Run(
		context.Background(),
		Invocation{Mode: "invocation", WorkDir: t.TempDir(), AgentName: "Mash"},
		func(Event) error { return nil },
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Delivered != "只有交付，没有摘要" || result.Summary != "" {
		t.Fatalf("result = %+v", result)
	}
}

func TestClaudeCodeAdapterConvertsInvocationProse(t *testing.T) {
	result, err := newHelperAdapter("invocation-prose-then-json", 10*time.Second).Run(
		context.Background(),
		Invocation{Mode: "invocation", WorkDir: t.TempDir(), AgentName: "Mash"},
		func(Event) error { return nil },
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Delivered != "转换交付" || result.Summary != "转换摘要" {
		t.Fatalf("result = %+v", result)
	}
}

func TestClaudeCodeAdapterFallsBackToFreeTextInvocation(t *testing.T) {
	events := &eventCollector{}
	result, err := newHelperAdapter("invalid", 10*time.Second).Run(
		context.Background(),
		Invocation{Mode: "invocation", WorkDir: t.TempDir(), AgentName: "Mash"},
		events.emit,
	)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Delivered, "这里只有人类可读日志") {
		t.Fatalf("result = %+v", result)
	}
	if !events.hasPrefix("调用结果按自由文本交付") {
		t.Fatalf("fallback status missing: %+v", events.events)
	}
}

func TestValidateInvocationResultAllowsFreeFormFields(t *testing.T) {
	result, err := parseInvocationResult(`{"summary":"只有摘要"}`)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateInvocationResult(&result); err != nil {
		t.Fatal(err)
	}
	result = Result{Delivered: "回复", OpenQuestions: make([]string, 51)}
	if err := validateInvocationResult(&result); err != nil {
		t.Fatal(err)
	}
	result = Result{
		Delivered: "回复", OpenQuestions: []string{"  ", "  问题  "},
	}
	if err := validateInvocationResult(&result); err != nil {
		t.Fatal(err)
	}
	if len(result.OpenQuestions) != 1 || result.OpenQuestions[0] != "问题" {
		t.Fatalf("questions were not normalized: %v", result.OpenQuestions)
	}
	result = Result{}
	if err := validateInvocationResult(&result); err == nil {
		t.Fatal("expected empty invocation result to fail")
	}
}

func TestClaudeCodeAdapterAddsCommentContextToConversion(t *testing.T) {
	agent := newHelperAdapter("prose-with-comment-check", 10*time.Second)
	agent.ContextLoader = func(
		context.Context, Invocation,
	) ([]CommentRef, error) {
		return []CommentRef{{
			Author: "Alice", Body: "参考评论内容",
			CreatedAt: time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC),
		}}, nil
	}
	result, err := agent.Run(context.Background(), Invocation{
		Mode: "turn", RunID: "run-1", LeaseID: "lease-1",
		WorkDir: t.TempDir(), AgentName: "Mash", HasNext: true,
	}, func(Event) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary != "转换时带上了评论" {
		t.Fatalf("result = %+v", result)
	}
}

func TestClaudeCodeAdapterConvertsMissingNextBrief(t *testing.T) {
	events := &eventCollector{}
	result, err := newHelperAdapter("missing-next-then-json", 10*time.Second).Run(
		context.Background(),
		Invocation{WorkDir: t.TempDir(), AgentName: "Mash", HasNext: true},
		events.emit,
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary != "转换后的摘要" || result.NextBrief != "下一棒继续" {
		t.Fatalf("result = %+v", result)
	}
	if !events.hasPrefix("最终输出不是有效交接") {
		t.Fatalf("conversion status event missing: %+v", events.events)
	}
}

func TestClaudeCodeAdapterRejectsIncompleteHandoffFile(t *testing.T) {
	result, err := newHelperAdapter("write-invalid-handoff", 10*time.Second).Run(
		context.Background(),
		Invocation{WorkDir: t.TempDir(), AgentName: "Mash", HasNext: true},
		func(Event) error { return nil },
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary != "转换后的摘要" {
		t.Fatalf("file fallback accepted an incomplete handoff: %+v", result)
	}
}

func TestClaudeCodeAdapterConversionTimeout(t *testing.T) {
	agent := newHelperAdapter("prose-then-sleep", 10*time.Second)
	agent.ConvertTimeout = 300 * time.Millisecond
	start := time.Now()
	_, err := agent.Run(context.Background(), Invocation{
		WorkDir: t.TempDir(), AgentName: "Mash", HasNext: true,
	}, func(Event) error { return nil })
	if !errors.Is(err, ErrInvalidHandoff) {
		t.Fatalf("error = %v, want ErrInvalidHandoff", err)
	}
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Fatalf("conversion timeout took too long: %s", elapsed)
	}
}

func TestClaudeCodeAdapterUsesRunHandoffFile(t *testing.T) {
	result, err := newHelperAdapter("write-handoff", 10*time.Second).Run(
		context.Background(),
		Invocation{WorkDir: t.TempDir(), AgentName: "Mash", HasNext: true},
		func(Event) error { return nil },
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary != "从运行目录文件读取的交接" {
		t.Fatalf("result = %+v", result)
	}
}

func TestClaudeCodeAdapterRejectsStaleHandoffFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "HANDOFF.json")
	if err := os.WriteFile(path, []byte(
		`{"delivered":"旧文件","summary":"不应该被使用","next_brief":"","open_questions":[],"citations":[]}`,
	), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	_, err := newHelperAdapter("invalid", 10*time.Second).Run(
		context.Background(),
		Invocation{WorkDir: dir, AgentName: "Mash"},
		func(Event) error { return nil },
	)
	if !errors.Is(err, ErrInvalidHandoff) {
		t.Fatalf("error = %v, want ErrInvalidHandoff", err)
	}
}

func TestStdioAdapterReadsResultFrame(t *testing.T) {
	agent := NewForID(
		"deepseek", os.Args[0],
		append(helperArgs("stdio"), "--stdio"), 10*time.Second,
	)
	if !agent.StdioProtocol {
		t.Fatal("stdio protocol was not enabled")
	}
	events := &eventCollector{}
	result, err := agent.Run(context.Background(), Invocation{
		RunID: "run-stdio", WorkDir: t.TempDir(), AgentName: "Harness", HasNext: true,
	}, events.emit)
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary != "stdio 结果帧摘要" {
		t.Fatalf("result = %+v", result)
	}
	if !events.hasPrefix("执行器已就绪") {
		t.Fatalf("stdio events missing ready frame: %+v", events.events)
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
