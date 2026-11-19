package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/relay"
	"hotpotato/api/internal/store"
)

func (e *Execution) Heartbeat(
	ctx context.Context, runtime domain.Runtime, version string,
	capabilities map[string]bool, adapters []string, adapterVersions map[string]string,
	sandboxKind, sandboxRef string, repositories map[string]string,
) (int, error) {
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
	if err := e.Store.SetRuntimeOnline(
		ctx, tx, runtime.ID, version, time.Now(), capabilities, adapters,
		adapterVersions, sandboxKind, sandboxRef,
	); err != nil {
		return 0, apperr.Cause(err)
	}
	if repositories != nil {
		if err := e.Store.ReplaceRuntimeRepositories(
			ctx, tx, runtime.ID, runtime.WorkspaceID, repositories,
		); err != nil {
			return 0, apperr.Cause(err)
		}
	}

	turns, err := e.Store.WaitingTurnsForRuntime(ctx, tx, runtime.ID)
	if err != nil {
		return 0, apperr.Cause(err)
	}
	reactivated := 0
	var pendingPreflight [][2]string
	for _, turn := range turns {
		if !adapterAvailable(turn.AdapterID, adapters) {
			reason := string(relay.ReasonAdapterUnavailable)
			if err := e.Store.SetWaitingTurnReason(ctx, tx, turn.TurnID, reason); err != nil {
				return 0, apperr.Cause(err)
			}
			payload := map[string]any{
				"turn_id":     turn.TurnID,
				"runtime_id":  runtime.ID,
				"reason":      reason,
				"actor_label": runtime.Name + " 缺少适配器",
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
		if !turn.AutoStart && maxAttempt == 0 &&
			e.ManualGateActive != nil && e.ManualGateActive() {
			// 人工任务还没跑过：运行时恢复后不要直接开跑，回到待开始，
			// 由预检流程接管（环境就绪时会自动发起预检）。
			reason := string(relay.ReasonNeedsStart)
			if err := e.Store.SetWaitingTurnReason(ctx, tx, turn.TurnID, reason); err != nil {
				return 0, apperr.Cause(err)
			}
			payload := map[string]any{
				"turn_id":     turn.TurnID,
				"runtime_id":  runtime.ID,
				"reason":      reason,
				"actor_label": runtime.Name + " 已上线，等待开始",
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
			pendingPreflight = append(pendingPreflight, [2]string{turn.WorkspaceID, turn.IssueID})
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
		reactivated++
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, apperr.Cause(err)
	}
	if e.AutoPreflight != nil {
		for _, pending := range pendingPreflight {
			e.AutoPreflight(ctx, pending[0], pending[1])
		}
	}
	return reactivated, nil
}

func (e *Execution) Claim(
	ctx context.Context,
	runtime domain.Runtime,
) (*store.DaemonRunContext, *domain.Handoff, error) {
	if daemonVersionTooOld(runtime.Version, e.MinDaemonVersion) {
		return nil, nil, apperr.Conflict(
			"daemon_upgrade_required",
			fmt.Sprintf(
				"daemon 版本过旧（当前 %q，最低要求 %s），请运行 scripts/deploy-dogfood.sh 升级。",
				runtime.Version, e.MinDaemonVersion,
			),
		)
	}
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
	if !adapterAvailable(runCtx.AgentAdapterID, runtime.Adapters) {
		if err := tx.Commit(ctx); err != nil {
			return nil, nil, apperr.Cause(err)
		}
		if err := e.Fail(ctx, runtime, runCtx.RunID, runCtx.LeaseID, FailInput{
			Code:    "adapter_unavailable",
			Message: "运行时没有声明这个智能体需要的适配器。",
			Outcome: "failed",
		}); err != nil {
			return nil, nil, err
		}
		return nil, nil, nil
	}
	if code, message := repositoryCapabilityFailure(runtime, runCtx); code != "" {
		if err := tx.Commit(ctx); err != nil {
			return nil, nil, apperr.Cause(err)
		}
		if err := e.Fail(ctx, runtime, runCtx.RunID, runCtx.LeaseID, FailInput{
			Code: code, Message: message, Outcome: "failed",
		}); err != nil {
			return nil, nil, err
		}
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

// daemonVersionTooOld 判断运行时上报的 daemon 版本是否低于认领运行的最低
// 要求。部署脚本给 daemon 打上 YYYYMMDD-HHMMSS-sha 版本号，字符串比较即可；
// 空版本和 "dev"（本地直接 go run）一律视为过旧。
func daemonVersionTooOld(version, min string) bool {
	min = strings.TrimSpace(min)
	if min == "" {
		return false
	}
	version = strings.TrimSpace(version)
	if version == "" || version == "dev" {
		return true
	}
	return version < min
}

// repositoryCapabilityFailure refuses a repository run on a daemon that has
// not declared the required git/worktree capability. Old daemons send no
// capabilities at all and must not silently fall back to host execution.
func repositoryCapabilityFailure(
	runtime domain.Runtime, runCtx *store.DaemonRunContext,
) (string, string) {
	if runCtx.RepositoryID == nil {
		return "", ""
	}
	if runCtx.RepositoryKind == "workdir" {
		// 工作目录直接执行，不要求 git/worktree 能力。
		return "", ""
	}
	if !runtime.Capabilities["git"] {
		return "repository_unsupported", "daemon 未声明 git 能力。"
	}
	if runCtx.RepositoryMode == "worktree" && !runtime.Capabilities["worktree"] {
		return "repository_unsupported", "daemon 未声明 worktree 能力。"
	}
	return "", ""
}

func (e *Execution) RunHeartbeat(
	ctx context.Context,
	runtime domain.Runtime,
	runID, leaseID, sandboxKind, sandboxRef string,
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
	if sandboxKind != "" {
		if sandboxKind != "none" && sandboxKind != "container" {
			return false, time.Time{}, apperr.Validation(map[string]string{
				"sandbox_kind": "sandbox_kind 只能是 none 或 container。",
			})
		}
		if err := e.Store.SetRunSandbox(ctx, e.Store.Pool, runID, sandboxKind, sandboxRef); err != nil {
			return false, time.Time{}, apperr.Cause(err)
		}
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
