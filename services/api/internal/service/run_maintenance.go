package service

import (
	"context"
	"log/slog"
	"time"

	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/relay"
	"hotpotato/api/internal/store"
)

func (e *Execution) RunMaintenance(ctx context.Context, logger *slog.Logger) {
	e.RunMaintenanceOnce(ctx, logger)
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.RunMaintenanceOnce(ctx, logger)
		}
	}
}

// RunMaintenanceOnce executes a maintenance tick only when this instance wins
// the Postgres advisory lock. Multiple API instances can run it safely.
func (e *Execution) RunMaintenanceOnce(ctx context.Context, logger *slog.Logger) bool {
	release, acquired, err := e.Store.TryAdvisoryLock(ctx, store.MaintenanceLockKey)
	if err != nil {
		logger.Warn("maintenance lock failed", "error", err)
		return false
	}
	if !acquired {
		return false
	}
	defer release()
	e.runMaintenanceTick(ctx, logger)
	return true
}

func (e *Execution) runMaintenanceTick(ctx context.Context, logger *slog.Logger) {
	e.RecoverExpiredLeases(ctx, logger)
	e.RecoverExpiredInvocations(ctx)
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
		if _, err := e.Store.FailRun(
			ctx, tx, run.ID, "worker_lost", "运行时未在租约内上报进度。",
			"infra", "运行时失联", "",
		); err != nil {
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
				if err := e.Notifier.NotifyRunFailed(
					ctx, tx, run.WorkspaceID, run.IssueID, turn.Position,
				); err != nil {
					logger.Warn("run failure notification failed", "error", err)
				}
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
