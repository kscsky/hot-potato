package adapter

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os/exec"
	"strings"
	"sync"
	"time"

	"hotpotato/daemon/internal/process"
)

const (
	maxStdoutBytes     = 2 << 20
	maxStderrTail      = 16 << 10
	pipeDrainTimeout   = 3 * time.Second
	processExitTimeout = 5 * time.Second
)

type ClaudeCodeAdapter struct {
	ID             string
	CLIPath        string
	Args           []string
	Timeout        time.Duration
	Parser         func(string) (Result, error)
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
	prompt := buildPrompt(inv)
	args := append(append([]string{}, a.Args...), prompt)

	if strings.TrimSpace(a.CLIPath) == "" {
		return Result{}, fmt.Errorf("%w: empty CLI path", ErrExecutableNotFound)
	}
	resolved, err := exec.LookPath(a.CLIPath)
	if err != nil {
		return Result{}, fmt.Errorf("%w: %s", ErrExecutableNotFound, a.CLIPath)
	}

	var cmd *exec.Cmd
	if a.CommandFactory != nil {
		cmd, err = a.CommandFactory(inv, resolved, args)
		if err != nil {
			return Result{}, fmt.Errorf("%w: %v", ErrStart, err)
		}
	} else {
		cmd = exec.Command(resolved, args...)
		cmd.Dir = inv.WorkDir
		cmd.Env = process.SafeEnv()
		process.Configure(cmd)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return Result{}, fmt.Errorf("%w: %v", ErrStart, err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return Result{}, fmt.Errorf("%w: %v", ErrStart, err)
	}

	if err := emit(Event{Kind: "status", Content: "启动 Agent CLI……"}); err != nil {
		return Result{}, err
	}
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
			return Result{}, fmt.Errorf("%w: %v", ErrExecutableNotFound, err)
		}
		return Result{}, fmt.Errorf("%w: %v", ErrStart, err)
	}

	stdoutBuffer := &lockedBuffer{limit: maxStdoutBytes}
	stderrTail := &lockedTail{limit: maxStderrTail}
	stdoutDone := make(chan struct{})
	stderrDone := make(chan struct{})

	go func() {
		defer close(stdoutDone)
		scanLines(stdout, func(line string) {
			limited := truncateRunes(line, 8000)
			stdoutBuffer.Write(limited)
			_ = emit(Event{Kind: "stdout", Content: limited})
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
			return Result{}, &ExitError{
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
			return Result{}, fmt.Errorf("%w: %v", ErrTimeout, ctx.Err())
		}
		return Result{}, fmt.Errorf("%w: %v", ErrCancelled, ctx.Err())
	}

	output := strings.TrimSpace(stdoutBuffer.String())
	parse := parseResult
	if a.Parser != nil {
		parse = a.Parser
	}
	result, parseErr := parse(output)
	if parseErr != nil {
		_ = emit(Event{
			Kind:    "status",
			Content: "invalid_handoff: " + truncateRunes(output, 2000),
		})
		return Result{}, fmt.Errorf("%w: %v", ErrInvalidHandoff, parseErr)
	}
	return result, nil
}

func scanLines(reader io.Reader, emit func(string)) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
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
		var result Result
		if err := json.Unmarshal([]byte(candidates[index]), &result); err != nil {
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
