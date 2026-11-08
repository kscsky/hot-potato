package service

import (
	"context"
	"encoding/json"
	"strings"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

type storedInvocationResult struct {
	Delivered     string   `json:"delivered"`
	Summary       string   `json:"summary"`
	NextBrief     string   `json:"next_brief"`
	OpenQuestions []string `json:"open_questions"`
}

func (e *Execution) PromoteInvocation(
	ctx context.Context, workspaceID, invocationID string, actor Actor,
	intent, turnID, playbookID, projectID string,
) (domain.Invocation, error) {
	intent, ok := normalizeInvocationIntent(intent)
	if !ok || intent == IntentAnswer {
		return domain.Invocation{}, apperr.Validation(map[string]string{
			"intent": "intent 只能是 promote_turn 或 create_issue。",
		})
	}
	invocation, err := e.Store.InvocationByID(
		ctx, e.Store.Pool, workspaceID, invocationID,
	)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Invocation{}, apperr.NotFound("invocation_not_found", "找不到这次调用")
		}
		return domain.Invocation{}, apperr.Cause(err)
	}
	if invocation.PromotionStatus == promotionApplied {
		return invocation, nil
	}
	switch invocation.Status {
	case "failed", "cancelled":
		return domain.Invocation{}, apperr.Conflict(
			"invocation_finished", "失败或取消的调用不能升级。",
		)
	}
	issue, err := e.Store.IssueByID(
		ctx, e.Store.Pool, workspaceID, invocation.IssueID,
	)
	if err != nil {
		return domain.Invocation{}, apperr.Cause(err)
	}
	var promotedTurn *domain.Turn
	if intent == IntentPromoteTurn {
		if strings.TrimSpace(turnID) == "" {
			turn, err := e.Invocations().PromotableTurn(
				ctx, workspaceID, invocation.IssueID,
			)
			if err != nil {
				return domain.Invocation{}, err
			}
			promotedTurn = &turn
		} else {
			turn, err := e.Invocations().ValidatePromotableTurn(
				ctx, workspaceID, invocation.IssueID, strings.TrimSpace(turnID),
			)
			if err != nil {
				return domain.Invocation{}, err
			}
			promotedTurn = &turn
		}
	}
	if !canPromoteAsActor(actor, issue, promotedTurn) {
		return domain.Invocation{}, apperr.Forbidden(
			"promotion_not_allowed", "你没有权限升级这个调用。",
		)
	}
	if intent == IntentCreateIssue {
		if strings.TrimSpace(playbookID) == "" && issue.PlaybookID != nil {
			playbookID = *issue.PlaybookID
		}
		if strings.TrimSpace(playbookID) == "" {
			return domain.Invocation{}, apperr.Validation(map[string]string{
				"playbook_id": "新建任务需要选择路线模板。",
			})
		}
		if _, err := e.Store.PlaybookByID(
			ctx, e.Store.Pool, workspaceID, strings.TrimSpace(playbookID),
		); err != nil {
			return domain.Invocation{}, apperr.Validation(map[string]string{
				"playbook_id": "请选择当前工作区的路线模板。",
			})
		}
		if strings.TrimSpace(projectID) == "" && issue.ProjectID != nil {
			projectID = *issue.ProjectID
		}
		if strings.TrimSpace(projectID) != "" {
			if _, err := e.Store.ProjectByID(
				ctx, e.Store.Pool, workspaceID, strings.TrimSpace(projectID),
			); err != nil {
				return domain.Invocation{}, apperr.Validation(map[string]string{
					"project_id": "请选择当前工作区的项目。",
				})
			}
		}
	}

	var promotedTurnID *string
	if promotedTurn != nil {
		promotedTurnID = &promotedTurn.ID
	}
	var promotionPlaybookID, promotionProjectID *string
	if intent == IntentCreateIssue {
		value := strings.TrimSpace(playbookID)
		promotionPlaybookID = &value
		project := strings.TrimSpace(projectID)
		if project != "" {
			promotionProjectID = &project
		}
	}
	promotedBy := actor.UserID
	err = e.Store.SetInvocationIntent(
		ctx, e.Store.Pool, workspaceID, invocation.ID, intent,
		promotedTurnID, &promotedBy, promotionPlaybookID, promotionProjectID,
	)
	if err != nil {
		if store.IsUniqueViolation(err) {
			return domain.Invocation{}, apperr.Conflict(
				"promotion_exists", "这个回合已经有一次待处理的升级。",
			)
		}
		return domain.Invocation{}, apperr.Cause(err)
	}
	invocation, err = e.Store.InvocationByID(ctx, e.Store.Pool, workspaceID, invocation.ID)
	if err != nil {
		return domain.Invocation{}, apperr.Cause(err)
	}
	if invocation.Status != "done" {
		return invocation, nil
	}

	switch intent {
	case IntentPromoteTurn:
		var result storedInvocationResult
		if len(invocation.Result) > 0 {
			_ = json.Unmarshal(invocation.Result, &result)
		}
		summary := strings.TrimSpace(result.Summary)
		if summary == "" {
			summary = truncateRunes(strings.TrimSpace(result.Delivered), 4000)
		}
		questions := result.OpenQuestions
		tx, err := e.Store.Pool.Begin(ctx)
		if err != nil {
			return domain.Invocation{}, apperr.Cause(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		locked, err := e.Store.InvocationByIDForUpdate(
			ctx, tx, workspaceID, invocation.ID,
		)
		if err != nil {
			return domain.Invocation{}, apperr.Cause(err)
		}
		newTurnID, applyErr := e.applyTurnPromotion(
			ctx, tx, locked, summary, result.NextBrief, questions,
		)
		if applyErr != nil {
			_ = e.Store.SetInvocationPromotion(
				ctx, tx, locked.ID, promotionRejected, applyErr.Error(),
				nil, nil, &promotedBy,
			)
			if err := tx.Commit(ctx); err != nil {
				return domain.Invocation{}, apperr.Cause(err)
			}
			return domain.Invocation{}, applyErr
		}
		if err := e.Store.SetInvocationPromotion(
			ctx, tx, locked.ID, promotionApplied, "",
			&newTurnID, nil, &promotedBy,
		); err != nil {
			return domain.Invocation{}, apperr.Cause(err)
		}
		if err := tx.Commit(ctx); err != nil {
			return domain.Invocation{}, apperr.Cause(err)
		}
	case IntentCreateIssue:
		if strings.TrimSpace(playbookID) == "" {
			return domain.Invocation{}, apperr.Validation(map[string]string{
				"playbook_id": "新建任务需要选择路线模板。",
			})
		}
		invocation.PromotedBy = &promotedBy
		e.applyCreateIssuePromotionWithConfig(
			ctx, invocation, invocation.Prompt,
			strings.TrimSpace(playbookID), strings.TrimSpace(projectID),
		)
	}
	return e.Store.InvocationByID(ctx, e.Store.Pool, workspaceID, invocation.ID)
}

func canPromoteAsActor(actor Actor, issue domain.Issue, turn *domain.Turn) bool {
	if actor.CanManage || issue.CreatedBy == actor.UserID {
		return true
	}
	return turn != nil && turn.HolderKind == "member" && turn.HolderID == actor.UserID
}

func (e *Execution) Invocations() *Invocations {
	return NewInvocations(e.Store)
}
