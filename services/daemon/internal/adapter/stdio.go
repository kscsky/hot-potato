package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"hotpotato/daemon/internal/process"
)

// runStdioOnce speaks one request frame and reads JSONL response frames. It is
// experimental: the default DSH profile is headless, and no real quickwork
// profile is bundled, so this path is only covered by stub-process tests.
func (a *ClaudeCodeAdapter) runStdioOnce(
	ctx context.Context,
	inv Invocation,
	prompt string,
	emit func(Event) error,
) (string, error) {
	if strings.TrimSpace(a.CLIPath) == "" {
		return "", fmt.Errorf("%w: empty CLI path", ErrExecutableNotFound)
	}
	resolved, err := exec.LookPath(a.CLIPath)
	if err != nil {
		return "", fmt.Errorf("%w: %s", ErrExecutableNotFound, a.CLIPath)
	}
	args := append([]string{}, a.Args...)

	var cmd *exec.Cmd
	if a.CommandFactory != nil {
		cmd, err = a.CommandFactory(inv, resolved, args)
		if err != nil {
			return "", fmt.Errorf("%w: %v", ErrStart, err)
		}
	} else {
		cmd = exec.Command(resolved, args...)
		cmd.Dir = inv.WorkDir
		cmd.Env = process.SafeEnv()
		process.Configure(cmd)
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrStart, err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrStart, err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrStart, err)
	}

	if err := emit(Event{Kind: "status", Content: "启动 Agent CLI（stdio）……"}); err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("%w: %v", ErrStart, err)
	}

	stderrTail := &lockedTail{limit: maxStderrTail}
	stderrDone := make(chan struct{})
	go func() {
		defer close(stderrDone)
		scanLines(stderr, func(line string) {
			limited := truncateRunes(line, 8000)
			stderrTail.Write(limited)
			_ = emit(Event{Kind: "stderr", Content: limited})
		})
	}()

	type stdioResult struct {
		Output string
		Status string
	}
	resultCh := make(chan stdioResult, 1)
	stdoutDone := make(chan struct{})
	go func() {
		defer close(stdoutDone)
		scanLines(stdout, func(line string) {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				return
			}
			var frame struct {
				Type    string `json:"type"`
				Content string `json:"content"`
				Name    string `json:"name"`
				Status  string `json:"status"`
				Output  string `json:"output"`
				Message string `json:"message"`
			}
			if err := json.Unmarshal([]byte(trimmed), &frame); err != nil {
				_ = emit(Event{Kind: "stdout", Content: truncateRunes(line, 8000)})
				return
			}
			switch frame.Type {
			case "ready":
				_ = emit(Event{Kind: "status", Content: "执行器已就绪"})
			case "text":
				if strings.TrimSpace(frame.Content) != "" {
					_ = emit(Event{Kind: "stdout", Content: truncateRunes(frame.Content, 8000)})
				}
			case "tool_call":
				name := strings.TrimSpace(frame.Name)
				if name != "" {
					_ = emit(Event{Kind: "status", Content: "工具调用：" + name})
				}
			case "tool_result":
				_ = emit(Event{Kind: "status", Content: "工具返回"})
			case "result":
				select {
				case resultCh <- stdioResult{Output: frame.Output, Status: frame.Status}:
				default:
				}
			default:
				if strings.TrimSpace(frame.Content) != "" {
					_ = emit(Event{Kind: "stdout", Content: truncateRunes(frame.Content, 8000)})
				}
			}
		})
	}()

	cwd := inv.WorkDir
	if a.CommandFactory != nil {
		cwd = "/workspace"
	}
	payload, err := json.Marshal(struct {
		V         int    `json:"v"`
		Type      string `json:"type"`
		RequestID string `json:"request_id"`
		Cwd       string `json:"cwd"`
		Prompt    string `json:"prompt"`
	}{
		V: 1, Type: "execute", RequestID: inv.RunID, Cwd: cwd, Prompt: prompt,
	})
	if err != nil {
		process.KillTree(cmd.Process.Pid)
		return "", fmt.Errorf("%w: %v", ErrStart, err)
	}
	if _, err := stdin.Write(append(payload, '\n')); err != nil {
		process.KillTree(cmd.Process.Pid)
		return "", fmt.Errorf("%w: %v", ErrStart, err)
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	complete := func(result stdioResult) (string, error) {
		if status := strings.ToLower(strings.TrimSpace(result.Status)); status != "" &&
			status != "completed" && status != "success" {
			return "", fmt.Errorf("%w: stdio run finished with status %q", ErrExit, result.Status)
		}
		return strings.TrimSpace(result.Output), nil
	}
	finish := func(result stdioResult) (string, error) {
		_ = stdin.Close()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			process.KillTree(cmd.Process.Pid)
			select {
			case <-done:
			case <-time.After(processExitTimeout):
			}
		}
		waitPipe(stdoutDone)
		waitPipe(stderrDone)
		return complete(result)
	}

	select {
	case result := <-resultCh:
		return finish(result)
	case waitErr := <-done:
		waitPipe(stdoutDone)
		waitPipe(stderrDone)
		select {
		case result := <-resultCh:
			return complete(result)
		default:
		}
		if waitErr != nil {
			code := -1
			if cmd.ProcessState != nil {
				code = cmd.ProcessState.ExitCode()
			}
			return "", &ExitError{
				Code:       code,
				StderrTail: truncateRunes(stderrTail.String(), 2000),
			}
		}
		return "", errors.New("stdio stream ended without a result frame")
	case <-ctx.Done():
		process.KillTree(cmd.Process.Pid)
		select {
		case <-done:
		case <-time.After(processExitTimeout):
			process.KillTree(cmd.Process.Pid)
			select {
			case <-done:
			case <-time.After(processExitTimeout):
			}
		}
		_ = stdin.Close()
		waitPipe(stdoutDone)
		waitPipe(stderrDone)
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "", fmt.Errorf("%w: %v", ErrTimeout, ctx.Err())
		}
		return "", fmt.Errorf("%w: %v", ErrCancelled, ctx.Err())
	}
}
