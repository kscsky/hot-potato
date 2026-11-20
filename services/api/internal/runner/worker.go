package runner

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"hotpotato/api/internal/relay"
	"hotpotato/api/internal/service"
	"hotpotato/api/internal/store"
)

type Config struct {
	PollInterval      time.Duration
	HeartbeatInterval time.Duration
	LeaseTimeout      time.Duration
	RetryDelay        time.Duration
	MaxAttempts       int
}

func DefaultConfig() Config {
	return Config{
		PollInterval:      500 * time.Millisecond,
		HeartbeatInterval: 5 * time.Second,
		LeaseTimeout:      30 * time.Second,
		RetryDelay:        30 * time.Second,
		MaxAttempts:       2,
	}
}

type Worker struct {
	store    *store.Store
	runner   Runner
	logger   *slog.Logger
	cfg      Config
	notifier *service.Notifications
}

func NewWorker(st *store.Store, r Runner, logger *slog.Logger, cfg Config) *Worker {
	return &Worker{
		store: st, runner: r, logger: logger, cfg: cfg,
		notifier: service.NewNotifications(st),
	}
}

func (w *Worker) Run(ctx context.Context) {
	w.recoverStale(ctx)
	ticker := time.NewTicker(w.cfg.PollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.recoverStale(ctx)
			w.drain(ctx)
		}
	}
}

func (w *Worker) drain(ctx context.Context) {
	for ctx.Err() == nil {
		runCtx, err := w.store.ClaimRun(ctx)
		if err != nil {
			w.logger.Error("claim run failed", "error", err)
			return
		}
		if runCtx == nil {
			return
		}
		if err := w.execute(ctx, runCtx); err != nil && !errors.Is(err, context.Canceled) {
			w.logger.Error("run failed", "run_id", runCtx.RunID, "error", err)
		}
	}
}

func (w *Worker) execute(ctx context.Context, runCtx *store.RunContext) error {
	w.logger.Info("run started",
		"run_id", runCtx.RunID,
		"issue_id", runCtx.IssueID,
		"turn_id", runCtx.TurnID,
		"attempt", runCtx.Attempt,
	)

	heartbeatCtx, stopHeartbeat := context.WithCancel(ctx)
	defer stopHeartbeat()
	go w.heartbeat(heartbeatCtx, runCtx.RunID)

	result, err := w.runner.Run(ctx, Request{
		RunID:         runCtx.RunID,
		WorkspaceID:   runCtx.WorkspaceID,
		IssueID:       runCtx.IssueID,
		TurnID:        runCtx.TurnID,
		AgentID:       runCtx.AgentID,
		AgentName:     runCtx.AgentName,
		TurnTitle:     runCtx.TurnTitle,
		TurnBrief:     runCtx.TurnBrief,
		KnowledgeNote: runCtx.KnowledgeNote,
		SkillsNote:    runCtx.SkillsNote,
		Attempt:       runCtx.Attempt,
		HasNext:       runCtx.HasNext,
	})
	stopHeartbeat()

	if err != nil {
		if ctx.Err() != nil {
			// Shutting down: return the work to the queue without consuming an attempt.
			if requeueErr := w.store.RequeueRun(context.WithoutCancel(ctx), runCtx.RunID); requeueErr != nil {
				w.logger.Error("requeue run failed", "run_id", runCtx.RunID, "error", requeueErr)
			}
			return ctx.Err()
		}
		return w.handleFailure(ctx, runCtx, AsFailure(err))
	}

	if fields := relay.ValidateHandoff(result.Summary, result.NextBrief, runCtx.HasNext, result.OpenQuestions); len(fields) > 0 {
		return w.handleFailure(ctx, runCtx, &Failure{
			Code:    "invalid_output",
			Message: "执行器返回的交接内容不完整。",
		})
	}

	if w.store.RunCancelRequested(ctx, runCtx.RunID) {
		return w.handleFailure(ctx, runCtx, &Failure{
			Code:    "cancelled",
			Message: "用户取消了这次运行。",
		})
	}

	return w.handleSuccess(ctx, runCtx, result)
}

func (w *Worker) heartbeat(ctx context.Context, runID string) {
	ticker := time.NewTicker(w.cfg.HeartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := w.store.HeartbeatRun(ctx, runID); err != nil && ctx.Err() == nil {
				w.logger.Warn("heartbeat failed", "run_id", runID, "error", err)
			}
		}
	}
}

func (w *Worker) handleSuccess(ctx context.Context, runCtx *store.RunContext, result Result) error {
	// Persist the result even if shutdown was requested after it completed.
	ctx = context.WithoutCancel(ctx)

	tx, err := w.store.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	turn, err := w.store.TurnByIDForUpdateLoose(ctx, tx, runCtx.TurnID)
	if err != nil {
		return err
	}

	// The turn may have been reassigned or skipped while the run was in flight.
	if turn.State != "running" || turn.HolderKind != "agent" || turn.HolderID != runCtx.AgentID {
		if _, err := w.store.SucceedRun(ctx, tx, runCtx.RunID, outputPayload(result)); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}

	ok, err := w.store.SucceedRun(ctx, tx, runCtx.RunID, outputPayload(result))
	if err != nil || !ok {
		return err
	}

	var contractJSON []byte
	if !result.Contract.IsZero() {
		contractJSON, err = json.Marshal(result.Contract)
		if err != nil {
			return err
		}
	}
	handoff, err := w.store.CreateHandoff(
		ctx, tx, runCtx.TurnID, "agent", runCtx.AgentID,
		result.Summary, result.NextBrief, result.OpenQuestions, contractJSON, nil,
	)
	if err != nil {
		return err
	}
	if err := w.store.SetTurnReview(ctx, tx, runCtx.TurnID); err != nil {
		return err
	}

	payload := map[string]any{
		"turn_id":     runCtx.TurnID,
		"run_id":      runCtx.RunID,
		"handoff_id":  handoff.ID,
		"agent_label": runCtx.AgentName,
		"actor_label": runCtx.AgentName,
	}
	actorID := runCtx.AgentID
	if err := w.store.InsertActivity(
		ctx, tx, runCtx.WorkspaceID, runCtx.IssueID, "agent", &actorID, "turn.review_requested", payload,
	); err != nil {
		return err
	}
	if err := w.store.InsertOutboxEvent(
		ctx, tx, runCtx.WorkspaceID, runCtx.IssueID, "turn.review_requested", payload,
	); err != nil {
		return err
	}
	if err := w.notifier.NotifyReviewReady(
		ctx, tx, runCtx.WorkspaceID, runCtx.IssueID, &actorID,
	); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}
	w.logger.Info("run succeeded", "run_id", runCtx.RunID, "handoff_id", handoff.ID)
	return nil
}

func (w *Worker) handleFailure(ctx context.Context, runCtx *store.RunContext, failure *Failure) error {
	tx, err := w.store.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	ok, err := w.store.FailRun(ctx, tx, runCtx.RunID, failure.Code, failure.Message, "", "", "")
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}

	turn, err := w.store.TurnByIDForUpdateLoose(ctx, tx, runCtx.TurnID)
	if err != nil {
		return err
	}
	if turn.State == "running" {
		if failure.Code == "cancelled" {
			if err := w.store.SetTurnWaiting(ctx, tx, runCtx.TurnID, string(relay.ReasonAgentFailed)); err != nil {
				return err
			}
			payload := map[string]any{
				"turn_id":     runCtx.TurnID,
				"run_id":      runCtx.RunID,
				"reason":      string(relay.ReasonAgentFailed),
				"error_code":  failure.Code,
				"actor_label": runCtx.AgentName,
			}
			if err := w.store.InsertActivity(
				ctx, tx, runCtx.WorkspaceID, runCtx.IssueID, "system", nil, "turn.waiting", payload,
			); err != nil {
				return err
			}
			if err := w.store.InsertOutboxEvent(
				ctx, tx, runCtx.WorkspaceID, runCtx.IssueID, "turn.waiting", payload,
			); err != nil {
				return err
			}
		} else if runCtx.Attempt < runCtx.MaxAttempts {
			if err := w.store.CreateRetryRun(ctx, tx, runCtx, time.Now().Add(w.cfg.RetryDelay)); err != nil {
				return err
			}
			payload := map[string]any{
				"turn_id":     runCtx.TurnID,
				"run_id":      runCtx.RunID,
				"attempt":     runCtx.Attempt + 1,
				"error_code":  failure.Code,
				"actor_label": runCtx.AgentName,
			}
			if err := w.store.InsertActivity(
				ctx, tx, runCtx.WorkspaceID, runCtx.IssueID, "agent", &runCtx.AgentID, "turn.retry_scheduled", payload,
			); err != nil {
				return err
			}
			if err := w.store.InsertOutboxEvent(
				ctx, tx, runCtx.WorkspaceID, runCtx.IssueID, "turn.retry_scheduled", payload,
			); err != nil {
				return err
			}
		} else {
			if err := w.store.SetTurnWaiting(ctx, tx, runCtx.TurnID, string(relay.ReasonAgentFailed)); err != nil {
				return err
			}
			payload := map[string]any{
				"turn_id":     runCtx.TurnID,
				"run_id":      runCtx.RunID,
				"reason":      string(relay.ReasonAgentFailed),
				"error_code":  failure.Code,
				"actor_label": runCtx.AgentName,
			}
			if err := w.store.InsertActivity(
				ctx, tx, runCtx.WorkspaceID, runCtx.IssueID, "agent", &runCtx.AgentID, "turn.waiting", payload,
			); err != nil {
				return err
			}
			if err := w.store.InsertOutboxEvent(
				ctx, tx, runCtx.WorkspaceID, runCtx.IssueID, "turn.waiting", payload,
			); err != nil {
				return err
			}
			if err := w.notifier.NotifyRunFailed(
				ctx, tx, runCtx.WorkspaceID, runCtx.IssueID, turn.Position,
			); err != nil {
				return err
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}
	w.logger.Warn("run failed", "run_id", runCtx.RunID, "code", failure.Code, "attempt", runCtx.Attempt)
	return nil
}

func (w *Worker) recoverStale(ctx context.Context) {
	stale, err := w.store.StaleRuns(ctx, w.cfg.LeaseTimeout)
	if err != nil {
		if ctx.Err() == nil {
			w.logger.Error("stale run scan failed", "error", err)
		}
		return
	}
	for index := range stale {
		runCtx := &stale[index].RunContext
		if err := w.handleFailure(ctx, runCtx, &Failure{
			Code:    "worker_lost",
			Message: "执行器停止上报进度。",
		}); err != nil && ctx.Err() == nil {
			w.logger.Error("stale run recovery failed", "run_id", runCtx.RunID, "error", err)
		}
	}
}

func outputPayload(result Result) map[string]any {
	questions := result.OpenQuestions
	if questions == nil {
		questions = []string{}
	}
	payload := map[string]any{
		"delivered":      result.Delivered,
		"summary":        result.Summary,
		"next_brief":     result.NextBrief,
		"open_questions": questions,
	}
	if !result.Contract.IsZero() {
		payload["contract"] = result.Contract
	}
	return payload
}
