package loop

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"hotpotato/daemon/internal/adapter"
)

type scriptedAdapter struct {
	errs  []error
	calls int
}

func (s *scriptedAdapter) Name() string { return "scripted" }

func (s *scriptedAdapter) Run(context.Context, adapter.Invocation, func(adapter.Event) error) (adapter.Result, error) {
	s.calls++
	if s.calls <= len(s.errs) {
		return adapter.Result{}, s.errs[s.calls-1]
	}
	return adapter.Result{Summary: "ok"}, nil
}

func withFastBackoffs(t *testing.T) {
	t.Helper()
	orig := infraRetryBackoffs
	infraRetryBackoffs = []time.Duration{time.Millisecond, time.Millisecond}
	t.Cleanup(func() { infraRetryBackoffs = orig })
}

func collectEvents() (func(adapter.Event) error, func() []adapter.Event) {
	var events []adapter.Event
	emit := func(event adapter.Event) error {
		events = append(events, event)
		return nil
	}
	return emit, func() []adapter.Event { return events }
}

func retryEvents(events []adapter.Event) int {
	count := 0
	for _, event := range events {
		if event.Kind == "retry" {
			count++
		}
	}
	return count
}

func TestRunWithInfraRetryRetriesGatewayFailures(t *testing.T) {
	withFastBackoffs(t)
	gatewayErr := &adapter.ExitError{Code: 1, StderrTail: "SERVER: 502 Bad Gateway\ntengine"}
	agent := &scriptedAdapter{errs: []error{gatewayErr, gatewayErr}}
	emit, events := collectEvents()

	result, err := (&Loop{}).runWithInfraRetry(
		context.Background(), &atomic.Bool{}, agent, adapter.Invocation{}, emit,
	)
	if err != nil {
		t.Fatalf("expected success after retries, got %v", err)
	}
	if result.Summary != "ok" {
		t.Fatalf("summary = %q", result.Summary)
	}
	if agent.calls != 3 {
		t.Fatalf("calls = %d, want 3 (initial + 2 retries)", agent.calls)
	}
	if got := retryEvents(events()); got != 2 {
		t.Fatalf("retry events = %d, want 2", got)
	}
}

func TestRunWithInfraRetryDoesNotRetryParseFailures(t *testing.T) {
	withFastBackoffs(t)
	parseErr := fmt.Errorf("parse: %w", adapter.ErrInvalidInvocation)
	agent := &scriptedAdapter{errs: []error{parseErr}}
	emit, events := collectEvents()

	_, err := (&Loop{}).runWithInfraRetry(
		context.Background(), &atomic.Bool{}, agent, adapter.Invocation{}, emit,
	)
	if err == nil {
		t.Fatal("expected parse error to propagate")
	}
	if agent.calls != 1 {
		t.Fatalf("calls = %d, want 1 (parse failures are not retryable)", agent.calls)
	}
	if got := retryEvents(events()); got != 0 {
		t.Fatalf("retry events = %d, want 0", got)
	}
}

func TestRunWithInfraRetryDoesNotRetryPlainExitCodes(t *testing.T) {
	withFastBackoffs(t)
	exitErr := &adapter.ExitError{Code: 2, StderrTail: "usage: dsh [flags]"}
	agent := &scriptedAdapter{errs: []error{exitErr}}
	emit, _ := collectEvents()

	_, err := (&Loop{}).runWithInfraRetry(
		context.Background(), &atomic.Bool{}, agent, adapter.Invocation{}, emit,
	)
	if err == nil {
		t.Fatal("expected exit error to propagate")
	}
	if agent.calls != 1 {
		t.Fatalf("calls = %d, want 1", agent.calls)
	}
}

func TestRunWithInfraRetryExhaustsBackoffs(t *testing.T) {
	withFastBackoffs(t)
	gatewayErr := &adapter.ExitError{Code: 1, StderrTail: "502 Bad Gateway"}
	agent := &scriptedAdapter{errs: []error{gatewayErr, gatewayErr, gatewayErr, gatewayErr}}
	emit, _ := collectEvents()

	_, err := (&Loop{}).runWithInfraRetry(
		context.Background(), &atomic.Bool{}, agent, adapter.Invocation{}, emit,
	)
	if err == nil {
		t.Fatal("expected error after exhausting retries")
	}
	if agent.calls != 3 {
		t.Fatalf("calls = %d, want 3 (initial + 2 retries)", agent.calls)
	}
}

func TestRunWithInfraRetryRespectsCancellation(t *testing.T) {
	withFastBackoffs(t)
	gatewayErr := &adapter.ExitError{Code: 1, StderrTail: "502 Bad Gateway"}
	agent := &scriptedAdapter{errs: []error{gatewayErr, gatewayErr}}
	emit, _ := collectEvents()
	cancelled := &atomic.Bool{}
	cancelled.Store(true)

	_, err := (&Loop{}).runWithInfraRetry(
		context.Background(), cancelled, agent, adapter.Invocation{}, emit,
	)
	if err == nil {
		t.Fatal("expected error")
	}
	if agent.calls != 1 {
		t.Fatalf("calls = %d, want 1 (cancelled before first retry)", agent.calls)
	}
}
