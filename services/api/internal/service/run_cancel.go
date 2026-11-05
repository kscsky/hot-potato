package service

import (
	"context"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/relay"
	"hotpotato/api/internal/store"
)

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
