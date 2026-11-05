package service

import (
	"context"
	"errors"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/relay"
	"hotpotato/api/internal/store"
)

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
		if err := e.Injections.EnqueueRun(
			ctx, tx, turn.WorkspaceID, turn.IssueID, turn.TurnID, turn.AgentID,
			&runtimeID, maxAttempt+1, daemonMaxAttempts,
		); err != nil {
			return 0, err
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
