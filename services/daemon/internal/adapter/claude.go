package adapter

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"hotpotato/daemon/internal/process"
)

const (
	maxStdoutBytes     = 8 << 20
	maxStderrTail      = 16 << 10
	pipeDrainTimeout   = 3 * time.Second
	processExitTimeout = 5 * time.Second
)

type ClaudeCodeAdapter struct {
	ID             string
	CLIPath        string
	Args           []string
	Timeout        time.Duration
	ConvertTimeout time.Duration
	Output         OutputFormat
	StdioProtocol  bool
	ContextLoader  HandoffContextLoader
	CommandFactory func(inv Invocation, hostExecutable string, args []string) (*exec.Cmd, error)
}

func NewClaudeCodeAdapter(cliPath string, args []string, timeout time.Duration) *ClaudeCodeAdapter {
	return NewCLIAdapter("claude", cliPath, args, timeout)
}

func NewCLIAdapter(
	id, cliPath string, args []string, timeout time.Duration,
) *ClaudeCodeAdapter {
	if id == "" {
		id = "claude"
	}
	return &ClaudeCodeAdapter{ID: id, CLIPath: cliPath, Args: args, Timeout: timeout}
}

func (a *ClaudeCodeAdapter) Name() string {
	if a.ID != "" {
		return a.ID
	}
	return "claude"
}

func (a *ClaudeCodeAdapter) Run(
	ctx context.Context,
	inv Invocation,
	emit func(Event) error,
) (Result, error) {
	if a.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, a.Timeout)
		defer cancel()
	}
	invocationMode := inv.Mode == "invocation"
	parse := parseResult
	validate := func(result *Result) error {
		return validateHandoff(result, inv.HasNext)
	}
	if invocationMode {
		parse = parseInvocationResult
		validate = validateInvocationResult
	}

	handoffBaseline := snapshotRunHandoffs(inv.WorkDir)
	var totalUsage Usage
	finalText, finalUsage, err := a.runOnce(ctx, inv, buildPrompt(inv), emit)
	if err != nil {
		return Result{}, err
	}
	totalUsage.Add(finalUsage)
	finish := func(result Result) (Result, error) {
		result.Usage = totalUsage
		normalizeContract(&result)
		verifyArtifacts(&result, inv.WorkDir)
		return result, nil
	}

	if inv.Mode == "clarify" {
		raw, clarifyErr := parseClarifyResult(finalText)
		if clarifyErr == nil {
			return Result{Clarify: raw, Usage: totalUsage, OpenQuestions: []string{}}, nil
		}
		if errors.Is(ctx.Err(), context.Canceled) {
			return Result{}, fmt.Errorf("%w: %v", ErrCancelled, ctx.Err())
		}
		// The model often produces the right content with broken JSON syntax
		// (dropped comma, truncated object). Give it one repair pass instead of
		// failing the whole preflight.
		_ = emit(Event{Kind: "status", Content: "预检输出不是合法 JSON，正在修复格式……"})
		convertInv := inv
		convertDir, dirErr := os.MkdirTemp("", "hp-clarify-")
		if dirErr == nil {
			convertInv.WorkDir = convertDir
			defer func() { _ = os.RemoveAll(convertDir) }()
		}
		conversionCtx, cancelConversion := conversionContext(ctx, a.convertTimeout())
		converted, convertUsage, convertErr := a.runOnce(
			conversionCtx, convertInv, buildClarifyConvertPrompt(inv, finalText),
			func(Event) error { return nil },
		)
		totalUsage.Add(convertUsage)
		cancelConversion()
		if convertErr == nil {
			if repaired, parseErr := parseClarifyResult(converted); parseErr == nil {
				_ = emit(Event{Kind: "status", Content: "预检格式修复完成"})
				return Result{Clarify: repaired, Usage: totalUsage, OpenQuestions: []string{}}, nil
			}
		}
		if errors.Is(convertErr, ErrCancelled) && errors.Is(ctx.Err(), context.Canceled) {
			return Result{}, convertErr
		}
		return Result{}, &OutputError{
			Raw: truncateRunes(strings.TrimSpace(finalText), 65536),
			Err: fmt.Errorf("%w: %v", ErrInvalidInvocation, clarifyErr),
		}
	}

	result, parseErr := parse(finalText)
	if parseErr == nil {
		if validationErr := validate(&result); validationErr == nil {
			return finish(result)
		} else {
			parseErr = validationErr
		}
	}

	handoffFile := readRunHandoff(inv.WorkDir, handoffBaseline)
	if handoffFile != "" {
		if fileResult, fileErr := parse(handoffFile); fileErr == nil {
			if validationErr := validate(&fileResult); validationErr == nil {
				return finish(fileResult)
			}
		}
	}

	if errors.Is(ctx.Err(), context.Canceled) {
		return Result{}, fmt.Errorf("%w: %v", ErrCancelled, ctx.Err())
	}

	statusText := "最终输出不是有效交接，正在转换为交接格式……"
	if invocationMode {
		statusText = "最终输出不是结构化调用结果，正在转换……"
	}
	if err := emit(Event{Kind: "status", Content: statusText}); err != nil {
		return Result{}, err
	}
	convertInv := inv
	convertDir, dirErr := os.MkdirTemp("", "hp-handoff-")
	if dirErr == nil {
		convertInv.WorkDir = convertDir
		defer func() { _ = os.RemoveAll(convertDir) }()
	}

	conversionCtx, cancelConversion := conversionContext(ctx, a.convertTimeout())
	comments := a.loadConvertComments(conversionCtx, inv, emit)
	convertPrompt := buildHandoffConvertPrompt(inv, finalText, handoffFile, comments)
	if invocationMode {
		convertPrompt = buildInvocationConvertPrompt(inv, finalText, handoffFile, comments)
	}
	converted, convertUsage, convertErr := a.runOnce(
		conversionCtx, convertInv, convertPrompt, func(Event) error { return nil },
	)
	totalUsage.Add(convertUsage)
	cancelConversion()

	var convertValidationErr error
	if convertErr == nil {
		if convertedResult, convertParseErr := parse(converted); convertParseErr == nil {
			if validationErr := validate(&convertedResult); validationErr == nil {
				_ = emit(Event{Kind: "status", Content: "格式转换完成"})
				return finish(convertedResult)
			} else {
				convertValidationErr = validationErr
			}
		}
	}

	if errors.Is(convertErr, ErrCancelled) && errors.Is(ctx.Err(), context.Canceled) {
		return Result{}, convertErr
	}

	if invocationMode {
		fallbackText := strings.TrimSpace(finalText)
		if fallbackText == "" {
			fallbackText = strings.TrimSpace(converted)
		}
		if fallbackText == "" {
			fallbackText = strings.TrimSpace(handoffFile)
		}
		if fallbackText != "" {
			fallback := Result{Delivered: fallbackText, OpenQuestions: []string{}}
			if validationErr := validateInvocationResult(&fallback); validationErr == nil {
				_ = emit(Event{Kind: "status", Content: "调用结果按自由文本交付"})
				return finish(fallback)
			}
		}
	}

	tail := finalText
	if strings.TrimSpace(converted) != "" {
		tail = converted
	}
	errorKind := "invalid_handoff"
	var invalidErr error = ErrInvalidHandoff
	if invocationMode {
		errorKind = "invalid_invocation"
		invalidErr = ErrInvalidInvocation
	}
	_ = emit(Event{
		Kind:    "status",
		Content: errorKind + ": " + truncateRunes(tail, 2000),
	})
	raw := strings.TrimSpace(strings.Join(
		[]string{strings.TrimSpace(finalText), strings.TrimSpace(converted), strings.TrimSpace(handoffFile)},
		"\n\n── ── ──\n\n",
	))
	wrap := func(cause error) error {
		if cause == nil {
			cause = invalidErr
		}
		return &OutputError{Raw: truncateRunes(raw, 65536), Err: fmt.Errorf("%w: %v", invalidErr, cause)}
	}
	switch {
	case convertValidationErr != nil:
		return Result{}, wrap(convertValidationErr)
	case convertErr != nil:
		return Result{}, wrap(convertErr)
	default:
		return Result{}, wrap(parseErr)
	}
}

func (a *ClaudeCodeAdapter) convertTimeout() time.Duration {
	if a.ConvertTimeout > 0 {
		return a.ConvertTimeout
	}
	return 60 * time.Second
}

func conversionContext(parent context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), timeout)
	if errors.Is(parent.Err(), context.Canceled) {
		cancel()
		return ctx, func() {}
	}
	stop := context.AfterFunc(parent, func() {
		if errors.Is(parent.Err(), context.Canceled) {
			cancel()
		}
	})
	return ctx, func() {
		stop()
		cancel()
	}
}

func (a *ClaudeCodeAdapter) outputFormat() OutputFormat {
	if a.Output == nil {
		return textOutput{}
	}
	return a.Output
}

func (a *ClaudeCodeAdapter) runOnce(
	ctx context.Context,
	inv Invocation,
	prompt string,
	emit func(Event) error,
) (string, Usage, error) {
	if a.StdioProtocol {
		text, err := a.runStdioOnce(ctx, inv, prompt, emit)
		return text, Usage{}, err
	}

	if strings.TrimSpace(a.CLIPath) == "" {
		return "", Usage{}, fmt.Errorf("%w: empty CLI path", ErrExecutableNotFound)
	}
	resolved, err := exec.LookPath(a.CLIPath)
	if err != nil {
		return "", Usage{}, fmt.Errorf("%w: %s", ErrExecutableNotFound, a.CLIPath)
	}

	argument, cleanupPrompt, err := promptFileArgument(resolved, inv.WorkDir, prompt)
	if err != nil {
		return "", Usage{}, fmt.Errorf("%w: %v", ErrStart, err)
	}
	defer cleanupPrompt()
	baseArgs := a.Args
	if inv.Mode == "clarify" {
		baseArgs = clarifyReadOnlyArgs(a.Name(), a.Args, clarifyAllowedMCPTools(inv)...)
	}
	baseArgs = applyModelArg(baseArgs, inv.AgentModel)
	baseArgs, cleanupMCP, err := a.prepareMCPArgs(inv, baseArgs)
	if err != nil {
		return "", Usage{}, fmt.Errorf("%w: %v", ErrStart, err)
	}
	defer cleanupMCP()
	args := append(append([]string{}, baseArgs...), argument)
	format := a.outputFormat()
	format.Reset()

	var cmd *exec.Cmd
	if a.CommandFactory != nil {
		cmd, err = a.CommandFactory(inv, resolved, args)
		if err != nil {
			return "", Usage{}, fmt.Errorf("%w: %v", ErrStart, err)
		}
	} else {
		cmd = exec.Command(resolved, args...)
		cmd.Dir = inv.WorkDir
		cmd.Env = process.SafeEnv()
		process.Configure(cmd)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", Usage{}, fmt.Errorf("%w: %v", ErrStart, err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return "", Usage{}, fmt.Errorf("%w: %v", ErrStart, err)
	}

	if err := cmd.Start(); err != nil {
		// The executable was already resolved by LookPath above. A start
		// failure here is a working-directory or process setup failure.
		return "", Usage{}, fmt.Errorf("%w: %v", ErrStart, err)
	}

	stdoutBuffer := &lockedBuffer{limit: maxStdoutBytes}
	stderrTail := &lockedTail{limit: maxStderrTail}
	stdoutDone := make(chan struct{})
	stderrDone := make(chan struct{})

	go func() {
		defer close(stdoutDone)
		scanLines(stdout, func(line string) {
			stdoutBuffer.Write(line)
			for _, event := range format.Display(line) {
				_ = emit(event)
			}
		})
	}()
	go func() {
		defer close(stderrDone)
		scanLines(stderr, func(line string) {
			limited := truncateRunes(line, 8000)
			stderrTail.Write(limited)
			_ = emit(Event{Kind: "stderr", Content: limited})
		})
	}()

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	select {
	case waitErr := <-done:
		waitPipe(stdoutDone)
		waitPipe(stderrDone)
		if waitErr != nil {
			code := -1
			if cmd.ProcessState != nil {
				code = cmd.ProcessState.ExitCode()
			}
			return "", format.Usage(), &ExitError{
				Code:       code,
				StderrTail: truncateRunes(stderrTail.String(), 2000),
			}
		}
	case <-ctx.Done():
		if cmd.Process != nil {
			process.KillTree(cmd.Process.Pid)
		}
		select {
		case <-done:
		case <-time.After(processExitTimeout):
			// The direct child ignored termination; force the tree again.
			if cmd.Process != nil {
				process.KillTree(cmd.Process.Pid)
			}
			select {
			case <-done:
			case <-time.After(processExitTimeout):
			}
		}
		_ = stdout.Close()
		_ = stderr.Close()
		waitPipe(stdoutDone)
		waitPipe(stderrDone)

		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", format.Usage(), fmt.Errorf("%w: %v", ErrTimeout, ctx.Err())
		}
		return "", format.Usage(), fmt.Errorf("%w: %v", ErrCancelled, ctx.Err())
	}

	finalText, err := format.FinalText(stdoutBuffer.String())
	if err != nil {
		return "", format.Usage(), err
	}
	return strings.TrimSpace(finalText), format.Usage(), nil
}

// Windows npm CLIs are .cmd shims. cmd.exe re-parses their command line, which
// truncates multi-line prompts containing JSON quotes. Pass a short indirection
// and let the harness read the full prompt from its working directory instead.
func promptFileArgument(
	resolved, workDir, prompt string,
) (string, func(), error) {
	if runtime.GOOS != "windows" || strings.TrimSpace(workDir) == "" {
		return prompt, func() {}, nil
	}
	switch strings.ToLower(filepath.Ext(resolved)) {
	case ".cmd", ".bat":
	default:
		return prompt, func() {}, nil
	}
	file, err := os.CreateTemp(workDir, ".hotpotato-prompt-*.md")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.Remove(file.Name()) }
	if _, err := file.WriteString(prompt); err != nil {
		_ = file.Close()
		cleanup()
		return "", nil, err
	}
	if err := file.Close(); err != nil {
		cleanup()
		return "", nil, err
	}
	return "你的完整任务说明在运行目录的文件 " + filepath.Base(file.Name()) +
		" 中。请先读取这个文件，严格按文件中的要求执行，不要只根据这句话作答。", cleanup, nil
}

func scanLines(reader io.Reader, emit func(string)) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), maxStdoutBytes)
	for scanner.Scan() {
		emit(scanner.Text())
	}
}

func waitPipe(done <-chan struct{}) {
	select {
	case <-done:
	case <-time.After(pipeDrainTimeout):
	}
}

func parseResult(output string) (Result, error) {
	trimmed := strings.TrimSpace(output)
	if trimmed == "" {
		return Result{}, errors.New("empty output")
	}
	candidates := jsonObjectCandidates(trimmed)
	if len(candidates) == 0 {
		return Result{}, errors.New("output contains no JSON object")
	}
	var lastErr error
	for index := len(candidates) - 1; index >= 0; index-- {
		result, err := decodeResult(candidates[index])
		if err != nil {
			lastErr = err
			continue
		}
		if strings.TrimSpace(result.Summary) == "" {
			lastErr = errors.New("summary is empty")
			continue
		}
		if result.OpenQuestions == nil {
			result.OpenQuestions = []string{}
		}
		return result, nil
	}
	if lastErr == nil {
		lastErr = errors.New("no handoff JSON object found")
	}
	return Result{}, lastErr
}

// decodeResult accepts the canonical schema and, for harnesses that answer
// with lists instead of strings, coerces those lists at the boundary.
func decodeResult(candidate string) (Result, error) {
	var result Result
	if err := json.Unmarshal([]byte(candidate), &result); err == nil {
		return result, nil
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(candidate), &raw); err != nil {
		return Result{}, err
	}
	return Result{
		Delivered:     coerceText(raw["delivered"]),
		Summary:       coerceText(raw["summary"]),
		NextBrief:     coerceText(raw["next_brief"]),
		OpenQuestions: coerceList(raw["open_questions"]),
		Citations:     coerceList(raw["citations"]),
	}, nil
}

func coerceText(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case []any:
		parts := make([]string, 0, len(typed))
		for _, item := range typed {
			if text := coerceText(item); strings.TrimSpace(text) != "" {
				parts = append(parts, text)
			}
		}
		return strings.Join(parts, "\n")
	default:
		return ""
	}
}

func coerceList(value any) []string {
	switch typed := value.(type) {
	case []any:
		items := make([]string, 0, len(typed))
		for _, item := range typed {
			if text := coerceText(item); strings.TrimSpace(text) != "" {
				items = append(items, text)
			}
		}
		return items
	case string:
		if strings.TrimSpace(typed) == "" {
			return []string{}
		}
		return []string{typed}
	default:
		return []string{}
	}
}

// jsonObjectCandidates finds balanced top-level JSON objects in prose or
// fenced output. The last valid handoff object wins, which keeps CLI logs and
// explanations from breaking otherwise valid handoffs.
func jsonObjectCandidates(value string) []string {
	candidates := []string{}
	depth := 0
	start := -1
	inString := false
	escaped := false
	for index, char := range value {
		if inString {
			if escaped {
				escaped = false
				continue
			}
			if char == '\\' {
				escaped = true
				continue
			}
			if char == '"' {
				inString = false
			}
			continue
		}
		switch char {
		case '"':
			inString = true
		case '{':
			if depth == 0 {
				start = index
			}
			depth++
		case '}':
			if depth == 0 {
				continue
			}
			depth--
			if depth == 0 && start >= 0 {
				candidates = append(candidates, value[start:index+1])
				start = -1
			}
		}
	}
	return candidates
}

type lockedBuffer struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	limit int
}

func (b *lockedBuffer) Write(value string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	remaining := b.limit - b.buf.Len()
	if remaining <= 0 {
		return
	}
	if len(value) > remaining {
		value = value[:remaining]
	}
	b.buf.WriteString(value)
	b.buf.WriteByte('\n')
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type lockedTail struct {
	mu    sync.Mutex
	buf   []byte
	limit int
}

func (t *lockedTail) Write(value string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, value...)
	t.buf = append(t.buf, '\n')
	if len(t.buf) > t.limit {
		t.buf = t.buf[len(t.buf)-t.limit:]
	}
}

func (t *lockedTail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf)
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}
