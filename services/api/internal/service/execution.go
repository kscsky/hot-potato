package service

import (
	"context"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/ratelimit"
	"hotpotato/api/internal/store"
)

const (
	LeaseDuration           = 30 * time.Second
	daemonRetryDelay        = 5 * time.Second
	daemonMaxAttempts       = 2
	maxEventBatch           = 100
	maxEventContent         = 8000
	maxEventTotal           = 200_000
	defaultRunEventMaxBytes = 1 << 20
)

type InvocationReplier interface {
	Reply(ctx context.Context, invocation domain.Invocation, text string) error
}

type Execution struct {
	Store              *store.Store
	Notifier           *Notifications
	Injections         *Injections
	Playbooks          *Playbooks
	Replier            InvocationReplier
	EventMaxBytes      int64
	EventRetentionDays int
	lastCleanup        time.Time
	CommentLimiter     ratelimit.Limiter
	// MinDaemonVersion, when set, is the oldest daemon build allowed to claim
	// runs. Deploys stamp daemons as YYYYMMDD-HHMMSS-sha; "dev" and empty are
	// always too old. Heartbeats stay open so old daemons remain observable.
	MinDaemonVersion string
	// AutoPreflight, when set, is invoked after a runtime comes back online for
	// each manual issue whose turn was parked at needs_start instead of being
	// force-run. Wired in main to Clarifications.MaybeAutoPreflight.
	AutoPreflight func(ctx context.Context, workspaceID, issueID string)
	// ManualGateActive reports whether manual issues must pass the start gate;
	// disabled in mock mode so tests keep the auto-run behavior.
	ManualGateActive func() bool
}

func NewExecution(st *store.Store) *Execution {
	return &Execution{
		Store:          st,
		Notifier:       NewNotifications(st),
		Injections:     NewInjections(st),
		CommentLimiter: ratelimit.New(10, time.Minute),
	}
}

func (e *Execution) retry(ctx context.Context, tx store.DB, run domain.Run, runtime domain.Runtime) error {
	rc := &store.RunContext{
		RunID: run.ID, WorkspaceID: run.WorkspaceID, IssueID: run.IssueID,
		TurnID: run.TurnID, AgentID: run.AgentID, RuntimeID: run.RuntimeID,
		Attempt: run.Attempt, MaxAttempts: run.MaxAttempts,
	}
	if err := e.Store.CreateRetryRun(ctx, tx, rc, time.Now().Add(daemonRetryDelay)); err != nil {
		return apperr.Cause(err)
	}
	payload := map[string]any{
		"turn_id":     run.TurnID,
		"run_id":      run.ID,
		"attempt":     run.Attempt + 1,
		"runtime":     runtime.Name,
		"actor_label": runtime.Name,
	}
	if err := e.Store.InsertActivity(
		ctx, tx, run.WorkspaceID, run.IssueID, "system", nil, "turn.retry_scheduled", payload,
	); err != nil {
		return apperr.Cause(err)
	}
	return e.Store.InsertOutboxEvent(
		ctx, tx, run.WorkspaceID, run.IssueID, "run.updated",
		map[string]any{"run_id": run.ID, "status": "retry_scheduled"},
	)
}

func (e *Execution) turnWaitingEvent(
	ctx context.Context,
	tx store.DB,
	runtime domain.Runtime,
	run domain.Run,
	reason, errorCode string,
) {
	label := runtime.Name
	if label == "" {
		label = "系统"
	}
	payload := map[string]any{
		"turn_id":     run.TurnID,
		"run_id":      run.ID,
		"reason":      reason,
		"error_code":  errorCode,
		"actor_label": label,
	}
	_ = e.Store.InsertActivity(
		ctx, tx, run.WorkspaceID, run.IssueID, "system", nil, "turn.waiting", payload,
	)
	_ = e.Store.InsertOutboxEvent(
		ctx, tx, run.WorkspaceID, run.IssueID, "turn.waiting", payload,
	)
}

func runNotFound() *apperr.Error {
	return apperr.NotFound("run_not_found", "找不到这次运行")
}

func staleLease() *apperr.Error {
	return apperr.Conflict("stale_lease", "租约已失效，请停止本次运行。")
}

func leaseExpired() *apperr.Error {
	return apperr.Conflict("lease_expired", "租约已过期，结果未被接受。")
}

func runStateChanged() *apperr.Error {
	return apperr.Conflict("run_state_changed", "这次运行的状态已经变化。")
}
