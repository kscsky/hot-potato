package adapter

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"

	"hotpotato/daemon/internal/process"
)

type ClaudeCodeAdapter struct {
	CLIPath string
	Args    []string
	Timeout time.Duration
}

func NewClaudeCodeAdapter(cliPath string, args []string, timeout time.Duration) *ClaudeCodeAdapter {
	return &ClaudeCodeAdapter{CLIPath: cliPath, Args: args, Timeout: timeout}
}

func (a *ClaudeCodeAdapter) Name() string {
	return "claude"
}

func (a *ClaudeCodeAdapter) Run(
	ctx context.Context,
	inv Invocation,
	emit func(Event) error,
) (Result, error) {
	prompt := buildPrompt(inv)
	args := append(append([]string{}, a.Args...), prompt)
	cmd := exec.Command(a.CLIPath, args...)
	cmd.Dir = inv.WorkDir
	cmd.Env = process.SafeEnv()
	process.Configure(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return Result{}, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return Result{}, err
	}

	if err := emit(Event{Kind: "status", Content: "启动 Agent CLI……"}); err != nil {
		return Result{}, err
	}
	if err := cmd.Start(); err != nil {
		return Result{}, fmt.Errorf("启动 CLI 失败: %w", err)
	}

	var stdoutBuffer bytes.Buffer
	stdoutDone := make(chan struct{})
	stderrDone := make(chan struct{})
	go func() {
		defer close(stdoutDone)
		scanLines(stdout, func(line string) {
			limited := truncateRunes(line, 8000)
			if stdoutBuffer.Len() < 2<<20 {
				stdoutBuffer.WriteString(limited)
				stdoutBuffer.WriteByte('\n')
			}
			_ = emit(Event{Kind: "stdout", Content: limited})
		})
	}()
	go func() {
		defer close(stderrDone)
		scanLines(stderr, func(line string) {
			_ = emit(Event{Kind: "stderr", Content: truncateRunes(line, 8000)})
		})
	}()

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	select {
	case err := <-done:
		<-stdoutDone
		<-stderrDone
		if err != nil {
			return Result{}, fmt.Errorf("CLI 退出失败: %w", err)
		}
	case <-ctx.Done():
		if cmd.Process != nil {
			process.KillTree(cmd.Process.Pid)
		}
		<-done
		<-stdoutDone
		<-stderrDone
		return Result{}, ctx.Err()
	}

	result := parseResult(stdoutBuffer.String())
	if strings.TrimSpace(result.Summary) == "" {
		return Result{}, errors.New("CLI 没有返回可解析的交接内容")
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

func parseResult(output string) Result {
	trimmed := strings.TrimSpace(output)
	if result, ok := decodeResult(trimmed); ok {
		return result
	}
	for start := len(trimmed) - 1; start >= 0; start-- {
		if trimmed[start] != '{' {
			continue
		}
		end := matchingBrace(trimmed, start)
		if end == -1 {
			continue
		}
		if result, ok := decodeResult(trimmed[start : end+1]); ok {
			return result
		}
	}
	return Result{
		Delivered: truncateRunes(trimmed, 2000),
		Summary:   truncateRunes(trimmed, 4000),
	}
}

func decodeResult(value string) (Result, bool) {
	var result Result
	if err := json.Unmarshal([]byte(value), &result); err != nil {
		return Result{}, false
	}
	if strings.TrimSpace(result.Summary) == "" {
		return Result{}, false
	}
	if result.OpenQuestions == nil {
		result.OpenQuestions = []string{}
	}
	return result, true
}

func matchingBrace(value string, start int) int {
	depth := 0
	inString := false
	escaped := false
	for index := start; index < len(value); index++ {
		ch := value[index]
		if inString {
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inString = false
			}
			continue
		}
		switch ch {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return index
			}
		}
	}
	return -1
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}
