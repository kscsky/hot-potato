package adapter

import (
	"errors"
	"fmt"
	"testing"
)

func TestClassifyFailure(t *testing.T) {
	cases := []struct {
		name        string
		err         error
		wantClass   string
		wantSubtype string
	}{
		{
			name:        "timeout",
			err:         fmt.Errorf("run: %w", ErrTimeout),
			wantClass:   ClassTimeout,
			wantSubtype: "执行超时",
		},
		{
			name:        "invalid handoff is parse",
			err:         fmt.Errorf("parse: %w", ErrInvalidHandoff),
			wantClass:   ClassParse,
			wantSubtype: "输出缺少交接契约",
		},
		{
			name: "invalid invocation wrapped in output error is parse",
			err: &OutputError{
				Raw: "some model text",
				Err: fmt.Errorf("%w: no clarify result", ErrInvalidInvocation),
			},
			wantClass:   ClassParse,
			wantSubtype: "输出缺少交接契约",
		},
		{
			name:        "executable not found is infra",
			err:         fmt.Errorf("spawn: %w", ErrExecutableNotFound),
			wantClass:   ClassInfra,
			wantSubtype: "CLI 未安装",
		},
		{
			name:        "start failure is infra",
			err:         fmt.Errorf("spawn: %w", ErrStart),
			wantClass:   ClassInfra,
			wantSubtype: "进程启动失败",
		},
		{
			name: "exit error with 502 gateway is infra",
			err: &ExitError{
				Code:       1,
				StderrTail: "dsh: SERVER: 502 Bad Gateway\nPowered by ch999ws18\ntengine",
			},
			wantClass:   ClassInfra,
			wantSubtype: "网关错误 502",
		},
		{
			name: "exit error with 503 is infra",
			err: &ExitError{
				Code:       1,
				StderrTail: "upstream returned 503 Service Unavailable",
			},
			wantClass:   ClassInfra,
			wantSubtype: "网关错误 503",
		},
		{
			name: "exit error with connection refused is infra",
			err: &ExitError{
				Code:       1,
				StderrTail: "dial tcp 127.0.0.1:443: connection refused",
			},
			wantClass:   ClassInfra,
			wantSubtype: "网络不可达",
		},
		{
			name:        "plain exit error is exit class",
			err:         &ExitError{Code: 2, StderrTail: "usage: dsh [flags]"},
			wantClass:   ClassExit,
			wantSubtype: "exit code 2",
		},
		{
			name:        "unknown error falls back to infra",
			err:         errors.New("mkdir failed: permission denied"),
			wantClass:   ClassInfra,
			wantSubtype: "平台内部错误",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			class, subtype := ClassifyFailure(tc.err)
			if class != tc.wantClass {
				t.Fatalf("class = %q, want %q", class, tc.wantClass)
			}
			if subtype != tc.wantSubtype {
				t.Fatalf("subtype = %q, want %q", subtype, tc.wantSubtype)
			}
		})
	}
}

func TestRetryableClass(t *testing.T) {
	if !RetryableClass(ClassInfra) {
		t.Fatal("infra should be retryable")
	}
	for _, class := range []string{ClassParse, ClassExit, ClassTimeout, ""} {
		if RetryableClass(class) {
			t.Fatalf("class %q should not be retryable", class)
		}
	}
}

func TestRawFailureOutput(t *testing.T) {
	t.Run("output error wins", func(t *testing.T) {
		err := &OutputError{
			Raw: "raw model output",
			Err: &ExitError{Code: 1, StderrTail: "stderr tail"},
		}
		if got := RawFailureOutput(err); got != "raw model output" {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("falls back to stderr tail", func(t *testing.T) {
		err := fmt.Errorf("run: %w", &ExitError{Code: 1, StderrTail: "stderr tail"})
		if got := RawFailureOutput(err); got != "stderr tail" {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("empty when neither", func(t *testing.T) {
		if got := RawFailureOutput(errors.New("boom")); got != "" {
			t.Fatalf("got %q, want empty", got)
		}
	})
	t.Run("blank raw falls through to stderr", func(t *testing.T) {
		err := &OutputError{
			Raw: "   ",
			Err: &ExitError{Code: 1, StderrTail: "stderr tail"},
		}
		// OutputError.Unwrap 返回内层错误，errors.As 仍能找到 ExitError。
		if got := RawFailureOutput(err); got != "stderr tail" {
			t.Fatalf("got %q", got)
		}
	})
}

func TestClassifyFailureInfraPatternsCaseInsensitive(t *testing.T) {
	err := &ExitError{Code: 1, StderrTail: "Error: TRANSPORT TERMINATED"}
	class, subtype := ClassifyFailure(err)
	if class != ClassInfra {
		t.Fatalf("class = %q, want infra", class)
	}
	if subtype == "" {
		t.Fatal("subtype should not be empty")
	}
}
