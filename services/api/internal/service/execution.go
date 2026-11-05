package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/redact"
	"hotpotato/api/internal/relay"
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

type Execution struct {
	Store              *store.Store
	EventMaxBytes      int64
	EventRetentionDays int
	lastCleanup        time.Time
}

func NewExecution(st *store.Store) *Execution {
	return &Execution{Store: st}
}

func (e *Execution) Heartbeat(ctx context.Context, runtime domain.Runtime, version string) (int, error) {
	tx, err := e.Store.Pool.Begin(ctx)
	if err != nil {
		return 0, apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	current, err := e.Store.RuntimeByID(ctx, tx, runtime.WorkspaceID, runtime.ID)
	if err != nil {
		if store.IsNotFound(err) {
			return 0, invalidRuntimeToken()
		}
		return 0, apperr.Cause(err)
	}
	if current.RevokedAt != nil {
		return 0, invalidRuntimeToken()
	}
	if err := e.Store.SetRuntimeOnline(ctx, tx, runtime.ID, version, time.Now()); err != nil {
		return 0, apperr.Cause(err)
	}

	turns, err := e.Store.WaitingTurnsForRuntime(ctx, tx, runtime.ID)
	if err != nil {
		return 0, apperr.Cause(err)
	}
	for _, turn := range turns {
		maxAttempt, err := e.Store.MaxAttemptForTurn(ctx, tx, turn.TurnID)
		if err != nil {
			return 0, apperr.Cause(err)
		}
		if maxAttempt >= daemonMaxAttempts {
			if err := e.Store.SetWaitingTurnReason(ctx, tx, turn.TurnID, string(relay.ReasonAgentFailed)); err != nil {
				return 0, apperr.Cause(err)
			}
			payload := map[string]any{
				"turn_id":     turn.TurnID,
				"runtime_id":  runtime.ID,
				"reason":      string(relay.ReasonAgentFailed),
				"error_code":  "retry_exhausted",
				"actor_label": runtime.Name + " 重试次数已用尽",
			}
			if err := e.Store.InsertActivity(
				ctx, tx, turn.WorkspaceID, turn.IssueID, "system", nil, "turn.waiting", payload,
			); err != nil {
				return 0, apperr.Cause(err)
			}
			if err := e.Store.InsertOutboxEvent(
				ctx, tx, turn.WorkspaceID, turn.IssueID, "turn.waiting", payload,
			); err != nil {
				return 0, apperr.Cause(err)
			}
			continue
		}
		if err := e.Store.ActivateTurn(ctx, tx, turn.TurnID, string(relay.StateRunning), nil, nil); err != nil {
			return 0, apperr.Cause(err)
		}
		runtimeID := runtime.ID
		if err := e.Store.CreateQueuedRun(
			ctx, tx, turn.WorkspaceID, turn.IssueID, turn.TurnID, turn.AgentID,
			&runtimeID, maxAttempt+1, daemonMaxAttempts,
		); err != nil {
			return 0, apperr.Cause(err)
		}
		payload := map[string]any{
			"turn_id":     turn.TurnID,
			"runtime_id":  runtime.ID,
			"state":       "running",
			"actor_label": runtime.Name + " 上线，自动恢复",
		}
		if err := e.Store.InsertActivity(
			ctx, tx, turn.WorkspaceID, turn.IssueID, "system", nil, "turn.started", payload,
		); err != nil {
			return 0, apperr.Cause(err)
		}
		if err := e.Store.InsertOutboxEvent(
			ctx, tx, turn.WorkspaceID, turn.IssueID, "turn.started", payload,
		); err != nil {
			return 0, apperr.Cause(err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, apperr.Cause(err)
	}
	return len(turns), nil
}

func (e *Execution) Claim(
	ctx context.Context,
	runtime domain.Runtime,
) (*store.DaemonRunContext, *domain.Handoff, error) {
	tx, err := e.Store.Pool.Begin(ctx)
	if err != nil {
		return nil, nil, apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	runCtx, err := e.Store.ClaimDaemonRun(ctx, tx, runtime.ID, LeaseDuration)
	if err != nil {
		return nil, nil, apperr.Cause(err)
	}
	if runCtx == nil {
		return nil, nil, nil
	}
	previous, err := e.Store.LatestAcceptedHandoffBeforePosition(
		ctx, tx, runCtx.IssueID, runCtx.TurnPosition,
	)
	if err != nil {
		return nil, nil, apperr.Cause(err)
	}

	actorID := runCtx.AgentID
	payload := map[string]any{
		"run_id":      runCtx.RunID,
		"turn_id":     runCtx.TurnID,
		"runtime_id":  runtime.ID,
		"runtime":     runtime.Name,
		"attempt":     runCtx.Attempt,
		"agent_label": runCtx.AgentName,
		"actor_label": runCtx.AgentName,
	}
	if err := e.Store.InsertActivity(
		ctx, tx, runCtx.WorkspaceID, runCtx.IssueID, "agent", &actorID, "run.started", payload,
	); err != nil {
		return nil, nil, apperr.Cause(err)
	}
	if err := e.Store.InsertOutboxEvent(
		ctx, tx, runCtx.WorkspaceID, runCtx.IssueID, "run.started", payload,
	); err != nil {
		return nil, nil, apperr.Cause(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, nil, apperr.Cause(err)
	}
	return runCtx, previous, nil
}

func (e *Execution) RunHeartbeat(
	ctx context.Context,
	runtime domain.Runtime,
	runID, leaseID string,
) (bool, time.Time, error) {
	cancelRequested, expiresAt, err := e.Store.ExtendRunLease(
		ctx, e.Store.Pool, runtime.ID, runID, leaseID, LeaseDuration,
	)
	if err != nil {
		if errors.Is(err, store.ErrStaleLease) {
			return false, time.Time{}, staleLease()
		}
		return false, time.Time{}, apperr.Cause(err)
	}
	return cancelRequested, expiresAt, nil
}

type RunEventInput struct {
	Seq     int
	Kind    string
	Content string
	Payload map[string]any
}

func (e *Execution) AppendEvents(
	ctx context.Context,
	runtime domain.Runtime,
	runID, leaseID string,
	inputs []RunEventInput,
) (int, error) {
	if len(inputs) == 0 || len(inputs) > maxEventBatch {
		return 0, apperr.Validation(map[string]string{
			"events": "每批需要 1 到 100 条事件。",
		})
	}
	total := 0
	events := make([]domain.RunEvent, 0, len(inputs))
	for _, input := range inputs {
		switch input.Kind {
		case "status", "stdout", "stderr", "heartbeat":
		default:
			return 0, apperr.Validation(map[string]string{
				"events": "事件类型不合法。",
			})
		}
		if input.Seq <= 0 {
			return 0, apperr.Validation(map[string]string{
				"events": "事件序号必须大于 0。",
			})
		}
		content := redact.Text(input.Content)
		if utf8.RuneCountInString(content) > maxEventContent {
			return 0, apperr.Validation(map[string]string{
				"events": "单条日志最多 8000 个字符。",
			})
		}
		total += len(content)
		if total > maxEventTotal {
			return 0, apperr.Validation(map[string]string{
				"events": "单批日志总量超过限制。",
			})
		}
		events = append(events, domain.RunEvent{
			RunID: runID, Seq: input.Seq, Kind: input.Kind,
			Content: content, Payload: input.Payload,
		})
	}

	tx, err := e.Store.Pool.Begin(ctx)
	if err != nil {
		return 0, apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, _, err := e.Store.ExtendRunLease(
		ctx, tx, runtime.ID, runID, leaseID, LeaseDuration,
	); err != nil {
		if errors.Is(err, store.ErrStaleLease) {
			return 0, staleLease()
		}
		return 0, apperr.Cause(err)
	}
	maxBytes := e.EventMaxBytes
	if maxBytes <= 0 {
		maxBytes = defaultRunEventMaxBytes
	}
	allowed, err := e.Store.ReserveRunLogBytes(ctx, tx, runID, total, maxBytes)
	if err != nil {
		return 0, apperr.Cause(err)
	}

	accepted := 0
	truncated := false
	if allowed {
		accepted, err = e.Store.InsertRunEvents(ctx, tx, runID, events)
		if err != nil {
			return 0, apperr.Cause(err)
		}
	} else if marked, err := e.Store.MarkRunLogTruncated(ctx, tx, runID); err != nil {
		return 0, apperr.Cause(err)
	} else if marked {
		seq, err := e.Store.NextRunEventSeq(ctx, tx, runID)
		if err != nil {
			return 0, apperr.Cause(err)
		}
		if _, err := e.Store.InsertRunEvents(ctx, tx, runID, []domain.RunEvent{{
			RunID: runID, Seq: seq, Kind: "status",
			Content: "log_truncated: 运行日志已达到上限，后续输出不再保存。",
			Payload: map[string]any{"limit_bytes": maxBytes},
		}}); err != nil {
			return 0, apperr.Cause(err)
		}
		truncated = true
	}

	if accepted > 0 || truncated {
		payload := map[string]any{
			"run_id":    runID,
			"count":     accepted,
			"latest":    events[len(events)-1].Seq,
			"runtime":   runtime.Name,
			"truncated": truncated,
		}
		run, err := e.Store.RunByID(ctx, tx, runtime.WorkspaceID, runID)
		if err == nil {
			if err := e.Store.InsertOutboxEvent(
				ctx, tx, runtime.WorkspaceID, run.IssueID, "run.events", payload,
			); err != nil {
				return 0, apperr.Cause(err)
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, apperr.Cause(err)
	}
	return accepted, nil
}

type CompleteInput struct {
	Delivered     string
	Summary       string
	NextBrief     string
	OpenQuestions []string
}

func (e *Execution) Complete(
	ctx context.Context,
	runtime domain.Runtime,
	runID, leaseID string,
	input CompleteInput,
) error {
	input.Summary = strings.TrimSpace(input.Summary)
	input.NextBrief = strings.TrimSpace(input.NextBrief)
	questions := make([]string, 0, len(input.OpenQuestions))
	for _, question := range input.OpenQuestions {
		if trimmed := strings.TrimSpace(question); trimmed != "" {
			questions = append(questions, trimmed)
		}
	}

	tx, err := e.Store.Pool.Begin(ctx)
	if err != nil {
		return apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	run, err := e.ownedRunForUpdate(ctx, tx, runtime, runID)
	if err != nil {
		return err
	}
	if run.Status == "succeeded" {
		return nil
	}
	if run.CancelRequestedAt != nil {
		return apperr.Conflict("cancel_requested", "这次运行已经请求取消，不能再提交结果。")
	}
	if run.Status != "running" {
		return runStateChanged()
	}
	if err := e.checkLease(run, leaseID); err != nil {
		return err
	}

	turn, err := e.Store.TurnByIDForUpdateLoose(ctx, tx, run.TurnID)
	if err != nil {
		return runNotFound()
	}
	if turn.State != "running" || turn.HolderKind != "agent" || turn.HolderID != run.AgentID {
		if _, err := e.Store.SucceedRun(ctx, tx, runID, outputPayload(input, questions)); err != nil {
			return apperr.Cause(err)
		}
		return tx.Commit(ctx)
	}

	hasNext, err := e.Store.HasLaterTurn(ctx, tx, run.IssueID, turn.Position)
	if err != nil {
		return apperr.Cause(err)
	}
	if fields := relay.ValidateHandoff(input.Summary, input.NextBrief, hasNext, questions); len(fields) > 0 {
		return apperr.Validation(fields)
	}

	ok, err := e.Store.SucceedRun(ctx, tx, runID, outputPayload(input, questions))
	if err != nil {
		return apperr.Cause(err)
	}
	if !ok {
		return runStateChanged()
	}
	handoff, err := e.Store.CreateHandoff(
		ctx, tx, run.TurnID, "agent", run.AgentID,
		input.Summary, input.NextBrief, questions, nil,
	)
	if err != nil {
		return apperr.Cause(err)
	}
	if err := e.Store.SetTurnReview(ctx, tx, run.TurnID); err != nil {
		return apperr.Cause(err)
	}
	agentLabel := e.agentName(ctx, tx, run)
	payload := map[string]any{
		"turn_id":     run.TurnID,
		"run_id":      run.ID,
		"handoff_id":  handoff.ID,
		"agent_label": agentLabel,
		"actor_label": agentLabel,
	}
	actorID := run.AgentID
	if err := e.Store.InsertActivity(
		ctx, tx, runtime.WorkspaceID, run.IssueID, "agent", &actorID, "turn.review_requested", payload,
	); err != nil {
		return apperr.Cause(err)
	}
	if err := e.Store.InsertOutboxEvent(
		ctx, tx, runtime.WorkspaceID, run.IssueID, "turn.review_requested", payload,
	); err != nil {
		return apperr.Cause(err)
	}
	if err := e.Store.InsertOutboxEvent(
		ctx, tx, runtime.WorkspaceID, run.IssueID, "run.updated",
		map[string]any{"run_id": run.ID, "status": "succeeded"},
	); err != nil {
		return apperr.Cause(err)
	}
	return tx.Commit(ctx)
}

type FailInput struct {
	Code    string
	Message string
	Outcome string
}

var nonRetryableRunFailures = map[string]bool{
	"cli_not_found":    true,
	"cli_start_failed": true,
	"cli_exit":         true,
	"invalid_handoff":  true,
	"invalid_output":   true,
	"workdir_error":    true,
	"cancelled":        true,
	"timeout":          true,
}

func (e *Execution) Fail(
	ctx context.Context,
	runtime domain.Runtime,
	runID, leaseID string,
	input FailInput,
) error {
	input.Code = strings.TrimSpace(input.Code)
	if input.Code == "" {
		input.Code = "runner_error"
	}
	if input.Code == "cancelled" {
		input.Message = "用户取消了这次运行。"
	}

	outcome := strings.TrimSpace(input.Outcome)
	if outcome == "" {
		if input.Code == "cancelled" || input.Code == "timeout" {
			outcome = "cancelled"
		} else {
			outcome = "failed"
		}
	}
	if outcome != "failed" && outcome != "cancelled" {
		return apperr.Validation(map[string]string{
			"outcome": "outcome 只能是 failed 或 cancelled。",
		})
	}
	cancelled := outcome == "cancelled"

	input.Message = strings.TrimSpace(input.Message)
	if utf8.RuneCountInString(input.Message) > 500 {
		input.Message = string([]rune(input.Message)[:500])
	}

	tx, err := e.Store.Pool.Begin(ctx)
	if err != nil {
		return apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	run, err := e.ownedRunForUpdate(ctx, tx, runtime, runID)
	if err != nil {
		return err
	}
	if run.Status == "failed" || run.Status == "cancelled" {
		return nil
	}
	if run.Status != "running" {
		return runStateChanged()
	}
	if err := e.checkLease(run, leaseID); err != nil {
		return err
	}
	if cancelled {
		if _, err := e.Store.MarkRunCancelled(ctx, tx, runID, input.Code, input.Message); err != nil {
			return apperr.Cause(err)
		}
	} else if _, err := e.Store.FailRun(ctx, tx, runID, input.Code, input.Message); err != nil {
		return apperr.Cause(err)
	}

	turn, err := e.Store.TurnByIDForUpdateLoose(ctx, tx, run.TurnID)
	if err != nil {
		return apperr.Cause(err)
	}
	if turn.State == "running" {
		switch {
		case cancelled, nonRetryableRunFailures[input.Code]:
			if err := e.Store.SetTurnWaiting(ctx, tx, run.TurnID, string(relay.ReasonAgentFailed)); err != nil {
				return apperr.Cause(err)
			}
			e.turnWaitingEvent(ctx, tx, runtime, run, "agent_failed", input.Code)
		case run.Attempt < run.MaxAttempts:
			if err := e.retry(ctx, tx, run, runtime); err != nil {
				return err
			}
		default:
			if err := e.Store.SetTurnWaiting(ctx, tx, run.TurnID, string(relay.ReasonAgentFailed)); err != nil {
				return apperr.Cause(err)
			}
			e.turnWaitingEvent(ctx, tx, runtime, run, "agent_failed", input.Code)
		}
	}
	status := "failed"
	if cancelled {
		status = "cancelled"
	}
	if err := e.Store.InsertOutboxEvent(
		ctx, tx, runtime.WorkspaceID, run.IssueID, "run.updated",
		map[string]any{"run_id": run.ID, "status": status, "error_code": input.Code},
	); err != nil {
		return apperr.Cause(err)
	}
	return tx.Commit(ctx)
}

func (e *Execution) CancelRun(ctx context.Context, workspaceID, runID string, actor Actor) (domain.Run, error) {
	run, err := e.Store.RunByID(ctx, e.Store.Pool, workspaceID, runID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Run{}, runNotFound()
		}
		return domain.Run{}, apperr.Cause(err)
	}
	issue, err := e.Store.IssueByID(ctx, e.Store.Pool, workspaceID, run.IssueID)
	if err != nil {
		return domain.Run{}, apperr.Internal()
	}
	if !actor.CanManage && issue.CreatedBy != actor.UserID {
		return domain.Run{}, apperr.Forbidden("forbidden", "只有工作区管理者或任务创建者可以取消运行。")
	}

	tx, err := e.Store.Pool.Begin(ctx)
	if err != nil {
		return domain.Run{}, apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	locked, err := e.Store.RunByIDForUpdate(ctx, tx, workspaceID, runID)
	if err != nil {
		return domain.Run{}, apperr.Cause(err)
	}
	switch locked.Status {
	case "queued":
		if err := e.Store.CancelQueuedRun(ctx, tx, runID); err != nil {
			return domain.Run{}, apperr.Cause(err)
		}
		turn, err := e.Store.TurnByIDForUpdateLoose(ctx, tx, locked.TurnID)
		if err == nil && turn.State == "running" {
			if err := e.Store.SetTurnWaiting(ctx, tx, locked.TurnID, string(relay.ReasonAgentFailed)); err != nil {
				return domain.Run{}, apperr.Cause(err)
			}
			e.turnWaitingEvent(ctx, tx, domain.Runtime{ID: "", Name: "用户"}, locked, "agent_failed", "cancelled")
		}
	case "running":
		requested, err := e.Store.RequestRunCancel(ctx, tx, runID, workspaceID)
		if err != nil {
			return domain.Run{}, apperr.Cause(err)
		}
		if requested {
			payload := map[string]any{
				"run_id":      runID,
				"turn_id":     locked.TurnID,
				"actor_label": actor.DisplayName,
			}
			actorID := actor.UserID
			if err := e.Store.InsertActivity(
				ctx, tx, workspaceID, locked.IssueID, "member", &actorID, "run.cancel_requested", payload,
			); err != nil {
				return domain.Run{}, apperr.Cause(err)
			}
			if err := e.Store.InsertOutboxEvent(
				ctx, tx, workspaceID, locked.IssueID, "run.updated",
				map[string]any{"run_id": runID, "status": "cancelling"},
			); err != nil {
				return domain.Run{}, apperr.Cause(err)
			}
		}
	default:
		return domain.Run{}, runStateChanged()
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Run{}, apperr.Cause(err)
	}
	updated, err := e.Store.RunByID(ctx, e.Store.Pool, workspaceID, runID)
	if err != nil {
		return domain.Run{}, apperr.Cause(err)
	}
	return updated, nil
}

func (e *Execution) ListRuns(ctx context.Context, workspaceID, issueID string) ([]domain.Run, error) {
	if _, err := e.Store.IssueByID(ctx, e.Store.Pool, workspaceID, issueID); err != nil {
		if store.IsNotFound(err) {
			return nil, apperr.NotFound("issue_not_found", "找不到任务")
		}
		return nil, apperr.Cause(err)
	}
	runs, err := e.Store.RunsForIssue(ctx, e.Store.Pool, issueID, 20)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return runs, nil
}

func (e *Execution) ListEvents(ctx context.Context, workspaceID, runID string, after int64, limit int) ([]domain.RunEvent, error) {
	if _, err := e.Store.RunByID(ctx, e.Store.Pool, workspaceID, runID); err != nil {
		if store.IsNotFound(err) {
			return nil, runNotFound()
		}
		return nil, apperr.Cause(err)
	}
	if limit <= 0 {
		limit = 200
	}
	if limit > 500 {
		limit = 500
	}
	events, err := e.Store.RunEventsAfter(ctx, e.Store.Pool, runID, after, limit)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return events, nil
}

func (e *Execution) RunMaintenance(ctx context.Context, logger *slog.Logger) {
	e.runMaintenanceTick(ctx, logger)
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.runMaintenanceTick(ctx, logger)
		}
	}
}

func (e *Execution) runMaintenanceTick(ctx context.Context, logger *slog.Logger) {
	e.RecoverExpiredLeases(ctx, logger)
	e.MarkStaleRuntimesOffline(ctx, logger)
	if e.EventRetentionDays > 0 && (e.lastCleanup.IsZero() || time.Since(e.lastCleanup) >= time.Hour) {
		e.CleanupRunEvents(ctx, logger)
		e.lastCleanup = time.Now()
	}
}

func (e *Execution) CleanupRunEvents(ctx context.Context, logger *slog.Logger) {
	if e.EventRetentionDays <= 0 {
		return
	}
	cutoff := time.Now().AddDate(0, 0, -e.EventRetentionDays)
	deleted := 0
	for {
		count, err := e.Store.DeleteOldRunEvents(ctx, cutoff, 5000)
		if err != nil {
			logger.Error("清理运行日志失败", "error", err)
			return
		}
		deleted += count
		if count < 5000 {
			break
		}
	}
	if deleted > 0 {
		logger.Info("已清理过期运行日志", "deleted", deleted, "retention_days", e.EventRetentionDays)
	}
}

func (e *Execution) RecoverExpiredLeases(ctx context.Context, logger *slog.Logger) {
	runs, err := e.Store.ExpiredLeaseRuns(ctx)
	if err != nil {
		logger.Error("租约扫描失败", "error", err)
		return
	}
	for _, candidate := range runs {
		tx, err := e.Store.Pool.Begin(ctx)
		if err != nil {
			logger.Error("处理过期租约失败", "error", err)
			continue
		}
		run, err := e.Store.RunByIDForUpdate(ctx, tx, candidate.WorkspaceID, candidate.ID)
		if err != nil || run.Status != "running" || run.LeaseExpiresAt == nil ||
			run.LeaseExpiresAt.After(time.Now()) {
			_ = tx.Rollback(ctx)
			continue
		}
		if _, err := e.Store.FailRun(ctx, tx, run.ID, "worker_lost", "运行时未在租约内上报进度。"); err != nil {
			_ = tx.Rollback(ctx)
			continue
		}
		online := false
		var runtime domain.Runtime
		if run.RuntimeID != nil {
			if loaded, err := e.Store.RuntimeByID(ctx, tx, run.WorkspaceID, *run.RuntimeID); err == nil {
				runtime = loaded
				online = loaded.IsOnline(time.Now())
			}
		}
		turn, turnErr := e.Store.TurnByIDForUpdateLoose(ctx, tx, run.TurnID)
		if turnErr == nil && turn.State == "running" {
			switch {
			case !online:
				_ = e.Store.SetTurnWaiting(ctx, tx, run.TurnID, string(relay.ReasonRuntimeOffline))
				e.turnWaitingEvent(ctx, tx, runtime, run, "runtime_offline", "worker_lost")
			case run.Attempt < run.MaxAttempts:
				_ = e.retry(ctx, tx, run, runtime)
			default:
				_ = e.Store.SetTurnWaiting(ctx, tx, run.TurnID, string(relay.ReasonAgentFailed))
				e.turnWaitingEvent(ctx, tx, runtime, run, "agent_failed", "worker_lost")
			}
		}
		_ = e.Store.InsertOutboxEvent(
			ctx, tx, run.WorkspaceID, run.IssueID, "run.updated",
			map[string]any{"run_id": run.ID, "status": "failed", "error_code": "worker_lost"},
		)
		if err := tx.Commit(ctx); err != nil {
			logger.Error("提交过期租约失败", "error", err)
		}
	}
}

func (e *Execution) MarkStaleRuntimesOffline(ctx context.Context, logger *slog.Logger) {
	runtimes, err := e.Store.StaleRuntimes(ctx)
	if err != nil {
		logger.Error("运行时在线扫描失败", "error", err)
		return
	}
	for _, runtime := range runtimes {
		tx, err := e.Store.Pool.Begin(ctx)
		if err != nil {
			logger.Error("处理离线运行时失败", "error", err)
			continue
		}
		if err := e.Store.SetRuntimeOffline(ctx, tx, runtime.ID); err != nil {
			_ = tx.Rollback(ctx)
			continue
		}
		turns, err := e.Store.StopTurnsForRuntime(ctx, tx, runtime.ID, string(relay.ReasonRuntimeOffline))
		if err != nil {
			_ = tx.Rollback(ctx)
			continue
		}
		if err := e.Store.CancelActiveRunsForRuntime(ctx, tx, runtime.ID); err != nil {
			_ = tx.Rollback(ctx)
			continue
		}
		for _, held := range turns {
			payload := map[string]any{
				"turn_id":     held.ID,
				"runtime_id":  runtime.ID,
				"reason":      string(relay.ReasonRuntimeOffline),
				"actor_label": runtime.Name + " 离线",
			}
			_ = e.Store.InsertActivity(
				ctx, tx, runtime.WorkspaceID, held.IssueID, "system", nil, "turn.waiting", payload,
			)
			_ = e.Store.InsertOutboxEvent(
				ctx, tx, runtime.WorkspaceID, held.IssueID, "turn.waiting", payload,
			)
		}
		if err := tx.Commit(ctx); err != nil {
			logger.Error("提交离线运行时失败", "error", err)
		}
	}
}

func (e *Execution) ownedRunForUpdate(
	ctx context.Context,
	tx store.DB,
	runtime domain.Runtime,
	runID string,
) (domain.Run, error) {
	run, err := e.Store.RunByIDForUpdate(ctx, tx, runtime.WorkspaceID, runID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Run{}, runNotFound()
		}
		return domain.Run{}, apperr.Cause(err)
	}
	if run.RuntimeID == nil || *run.RuntimeID != runtime.ID {
		return domain.Run{}, runNotFound()
	}
	return run, nil
}

func (e *Execution) checkLease(run domain.Run, leaseID string) error {
	if run.LeaseID == nil || *run.LeaseID != leaseID {
		return staleLease()
	}
	if run.LeaseExpiresAt == nil || run.LeaseExpiresAt.Before(time.Now()) {
		return leaseExpired()
	}
	return nil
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

func (e *Execution) agentName(ctx context.Context, tx store.DB, run domain.Run) string {
	agent, err := e.Store.AgentByID(ctx, tx, run.WorkspaceID, run.AgentID)
	if err != nil {
		return ""
	}
	return agent.Name
}

func outputPayload(input CompleteInput, questions []string) map[string]any {
	if questions == nil {
		questions = []string{}
	}
	return map[string]any{
		"delivered":      input.Delivered,
		"summary":        input.Summary,
		"next_brief":     input.NextBrief,
		"open_questions": questions,
	}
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
