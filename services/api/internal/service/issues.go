package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/relay"
	"hotpotato/api/internal/store"
)

const (
	maxRouteTurns = 20
	maxTurnBrief  = 2000
	maxTurnTitle  = 120
	maxIssueTitle = 200
	maxIssueBody  = 10000
)

type Actor struct {
	UserID         string
	DisplayName    string
	CanManage      bool
	IsIssueCreator bool
	Automated      bool
}

type CreateTurnInput struct {
	HolderKind string
	HolderID   string
	Title      string
	Brief      string
}

type CreateIssueInput struct {
	Title        string
	Description  string
	ProjectID    string
	RepositoryID string
	AutoStart    bool
	Turns        []CreateTurnInput
}

type PassInput struct {
	Summary       string
	NextBrief     string
	OpenQuestions []string
}

type AssignInput struct {
	HolderKind string
	HolderID   string
}

type TurnWithHandoff struct {
	Turn    domain.Turn
	Handoff *domain.Handoff
}

type IssueDetail struct {
	Issue         domain.Issue
	Turns         []TurnWithHandoff
	LatestHandoff *domain.Handoff
	LatestRun     *domain.Run
	Activities    []domain.Activity
}

type Issues struct {
	Store            *store.Store
	MockEnabled      bool
	Notifier         *Notifications
	Injections       *Injections
	EntitlementCheck func(ctx context.Context, workspaceID string) error
}

func NewIssues(st *store.Store, mockEnabled bool) *Issues {
	return &Issues{
		Store: st, MockEnabled: mockEnabled,
		Notifier: NewNotifications(st), Injections: NewInjections(st),
	}
}

type holderLookup struct {
	Kind             relay.HolderKind
	ID               string
	Label            string
	Color            string
	Exists           bool
	Deleted          bool
	Enabled          bool
	RuntimeID        *string
	RuntimeBound     bool
	RuntimeOnline    bool
	RuntimeRevoked   bool
	AdapterID        string
	AdapterAvailable bool
}

func (h holderLookup) relayHolder() relay.Holder {
	return relay.Holder{
		Kind:             h.Kind,
		ID:               h.ID,
		Exists:           h.Exists,
		Deleted:          h.Deleted,
		Enabled:          h.Enabled,
		RuntimeBound:     h.RuntimeBound,
		RuntimeOnline:    h.RuntimeOnline,
		RuntimeRevoked:   h.RuntimeRevoked,
		AdapterID:        h.AdapterID,
		AdapterAvailable: h.AdapterAvailable,
	}
}

func (s *Issues) Create(ctx context.Context, workspaceID string, actor Actor, input CreateIssueInput) (string, error) {
	return s.CreateWithSource(ctx, workspaceID, actor, input, store.IssueSource{})
}

func (s *Issues) CreateWithSource(
	ctx context.Context,
	workspaceID string,
	actor Actor,
	input CreateIssueInput,
	source store.IssueSource,
) (string, error) {
	title := strings.TrimSpace(input.Title)
	description := strings.TrimSpace(input.Description)

	fields := map[string]string{}
	if title == "" {
		fields["title"] = "请填写标题。"
	} else if utf8.RuneCountInString(title) > maxIssueTitle {
		fields["title"] = "标题最多 200 个字符。"
	}
	if utf8.RuneCountInString(description) > maxIssueBody {
		fields["description"] = "说明最多 10000 个字符。"
	}
	if len(input.Turns) == 0 {
		fields["turns"] = "至少添加一棒。"
	} else if len(input.Turns) > maxRouteTurns {
		fields["turns"] = "路线最多 20 棒。"
	}
	for index, turn := range input.Turns {
		kind := relay.HolderKind(turn.HolderKind)
		if !relay.ValidHolderKind(kind) {
			fields[fmt.Sprintf("turns[%d].holder_kind", index)] = "请选择成员或智能体。"
		}
		if kind == relay.HolderMember && strings.TrimSpace(turn.HolderID) == "" {
			fields[fmt.Sprintf("turns[%d].holder_id", index)] = "请为这一棒选择一位成员。"
		}
		if utf8.RuneCountInString(strings.TrimSpace(turn.Title)) > maxTurnTitle {
			fields[fmt.Sprintf("turns[%d].title", index)] = "回合标题最多 120 个字符。"
		}
		if utf8.RuneCountInString(turn.Brief) > maxTurnBrief {
			fields[fmt.Sprintf("turns[%d].brief", index)] = "本棒说明最多 2000 个字符。"
		}
	}
	if len(fields) > 0 {
		return "", apperr.Validation(fields)
	}

	tx, err := s.Store.Pool.Begin(ctx)
	if err != nil {
		return "", apperr.Internal()
	}
	defer func() { _ = tx.Rollback(ctx) }()

	repositoryID := strings.TrimSpace(input.RepositoryID)
	if projectID := strings.TrimSpace(input.ProjectID); projectID != "" {
		project, err := s.Store.ProjectByID(ctx, tx, workspaceID, projectID)
		if err != nil {
			if store.IsNotFound(err) {
				return "", apperr.Validation(map[string]string{
					"project_id": "请选择当前工作区的项目。",
				})
			}
			return "", apperr.Internal()
		}
		if project.Status != "active" {
			return "", apperr.Conflict("project_archived", "归档项目不能新建任务。")
		}
		source.ProjectID = &projectID
		if repositoryID == "" {
			defaultID, err := s.Store.ProjectDefaultRepository(ctx, tx, projectID)
			if err != nil {
				return "", apperr.Cause(err)
			}
			if defaultID != nil {
				repositoryID = *defaultID
			}
		}
	}
	if repositoryID != "" {
		if _, err := s.Store.RepositoryByID(ctx, tx, workspaceID, repositoryID); err != nil {
			if store.IsNotFound(err) {
				return "", apperr.Validation(map[string]string{
					"repository_id": "请选择当前工作区的仓库。",
				})
			}
			return "", apperr.Internal()
		}
		source.RepositoryID = &repositoryID
	}
	issue, err := s.Store.CreateIssue(
		ctx, tx, workspaceID, title, description, actor.UserID, actor.Automated || input.AutoStart, source,
	)
	if err != nil {
		return "", apperr.Cause(err)
	}
	if source.RepositoryID != nil {
		branch := repositoryBranch(issue.ID)
		if err := s.Store.SetIssueRepository(
			ctx, tx, workspaceID, issue.ID, source.RepositoryID, branch, "",
		); err != nil {
			return "", apperr.Cause(err)
		}
		issue.RepositoryID = source.RepositoryID
		issue.RepositoryBranch = branch
	}

	turns := make([]domain.Turn, 0, len(input.Turns))
	holders := make([]holderLookup, 0, len(input.Turns))
	for index, inputTurn := range input.Turns {
		holder, resolveErr := s.resolveHolderForRoute(ctx, tx, workspaceID, inputTurn.HolderKind, inputTurn.HolderID, index)
		if resolveErr != nil {
			return "", resolveErr
		}
		turnTitle := strings.TrimSpace(inputTurn.Title)
		if turnTitle == "" {
			turnTitle = fmt.Sprintf("第 %d 棒", index+1)
		}
		brief := strings.TrimSpace(inputTurn.Brief)
		turn, err := s.Store.CreateTurn(
			ctx, tx, issue.ID, index+1, turnTitle, brief,
			string(holder.Kind), holder.ID, holder.Label, holder.Color,
		)
		if err != nil {
			return "", apperr.Internal()
		}
		turns = append(turns, turn)
		holders = append(holders, holder)
	}

	createdPayload := map[string]any{
		"issue_id":    issue.ID,
		"title":       issue.Title,
		"turn_count":  len(turns),
		"actor_label": actor.DisplayName,
	}
	if issue.PlaybookID != nil {
		createdPayload["playbook_id"] = *issue.PlaybookID
		createdPayload["playbook_version"] = issue.PlaybookVersion
	}
	if issue.SquadID != nil {
		createdPayload["squad_id"] = *issue.SquadID
	}
	if err := s.Store.InsertActivity(
		ctx, tx, workspaceID, issue.ID, "member", &actor.UserID, "issue.created", createdPayload,
	); err != nil {
		return "", apperr.Internal()
	}
	if err := s.Store.InsertOutboxEvent(
		ctx, tx, workspaceID, issue.ID, "issue.created", createdPayload,
	); err != nil {
		return "", apperr.Internal()
	}

	if err := s.applyActivation(
		ctx, tx, workspaceID, issue, turns[0], holders[0], nil,
		"member", &actor.UserID, actor.DisplayName,
	); err != nil {
		return "", err
	}

	if err := tx.Commit(ctx); err != nil {
		return "", apperr.Internal()
	}
	return issue.ID, nil
}

func (s *Issues) Get(ctx context.Context, workspaceID, issueID string) (IssueDetail, error) {
	issue, err := s.Store.IssueByID(ctx, s.Store.Pool, workspaceID, issueID)
	if err != nil {
		if store.IsNotFound(err) {
			return IssueDetail{}, apperr.NotFound("issue_not_found", "找不到任务")
		}
		return IssueDetail{}, apperr.Internal()
	}

	turns, err := s.Store.TurnsForIssue(ctx, s.Store.Pool, issueID)
	if err != nil {
		return IssueDetail{}, apperr.Internal()
	}
	handoffs, err := s.Store.LatestHandoffsForIssue(ctx, s.Store.Pool, issueID)
	if err != nil {
		return IssueDetail{}, apperr.Internal()
	}
	activities, err := s.Store.ActivitiesForIssue(ctx, s.Store.Pool, issueID, 50)
	if err != nil {
		return IssueDetail{}, apperr.Internal()
	}
	latestRun, err := s.Store.LatestRunForIssue(ctx, s.Store.Pool, issueID)
	if err != nil && !store.IsNotFound(err) {
		return IssueDetail{}, apperr.Internal()
	}
	var latestRunPtr *domain.Run
	if err == nil {
		latestRunPtr = &latestRun
	}

	detail := IssueDetail{Issue: issue, LatestRun: latestRunPtr, Activities: activities}
	detail.Turns = make([]TurnWithHandoff, 0, len(turns))
	for _, turn := range turns {
		view := TurnWithHandoff{Turn: turn}
		if handoff, ok := handoffs[turn.ID]; ok {
			h := handoff
			view.Handoff = &h
			if detail.LatestHandoff == nil || h.CreatedAt.After(detail.LatestHandoff.CreatedAt) {
				latest := h
				detail.LatestHandoff = &latest
			}
		}
		detail.Turns = append(detail.Turns, view)
	}
	return detail, nil
}

func (s *Issues) SetProject(
	ctx context.Context, workspaceID, issueID, projectID string,
) error {
	projectID = strings.TrimSpace(projectID)
	var projectPtr *string
	if projectID != "" {
		project, err := s.Store.ProjectByID(ctx, s.Store.Pool, workspaceID, projectID)
		if err != nil {
			if store.IsNotFound(err) {
				return apperr.Validation(map[string]string{
					"project_id": "请选择当前工作区的项目。",
				})
			}
			return apperr.Internal()
		}
		if project.Status != "active" {
			return apperr.Conflict("project_archived", "归档项目不能接收任务。")
		}
		projectPtr = &projectID
	}
	if _, err := s.Store.IssueByID(ctx, s.Store.Pool, workspaceID, issueID); err != nil {
		if store.IsNotFound(err) {
			return apperr.NotFound("issue_not_found", "找不到任务")
		}
		return apperr.Internal()
	}
	if err := s.Store.SetIssueProject(ctx, s.Store.Pool, issueID, projectPtr); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func (s *Issues) SetRepository(
	ctx context.Context, workspaceID, issueID, repositoryID string,
) error {
	repositoryID = strings.TrimSpace(repositoryID)
	var repoPtr *string
	branch := ""
	if repositoryID != "" {
		if _, err := s.Store.RepositoryByID(ctx, s.Store.Pool, workspaceID, repositoryID); err != nil {
			if store.IsNotFound(err) {
				return apperr.Validation(map[string]string{
					"repository_id": "请选择当前工作区的仓库。",
				})
			}
			return apperr.Internal()
		}
		repoPtr = &repositoryID
		branch = repositoryBranch(issueID)
	}
	if _, err := s.Store.IssueByID(ctx, s.Store.Pool, workspaceID, issueID); err != nil {
		if store.IsNotFound(err) {
			return apperr.NotFound("issue_not_found", "找不到任务")
		}
		return apperr.Internal()
	}
	if err := s.Store.SetIssueRepository(
		ctx, s.Store.Pool, workspaceID, issueID, repoPtr, branch, "",
	); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func (s *Issues) SetKnowledgeDisabled(
	ctx context.Context, workspaceID, issueID string, disabled bool,
) error {
	if _, err := s.Store.UpdateIssueKnowledgeDisabled(
		ctx, s.Store.Pool, workspaceID, issueID, disabled,
	); err != nil {
		if store.IsNotFound(err) {
			return apperr.NotFound("issue_not_found", "找不到任务")
		}
		return apperr.Cause(err)
	}
	return nil
}

func (s *Issues) List(
	ctx context.Context, workspaceID, projectID string,
	limit int, before *store.IssueCursor,
) ([]domain.IssueSummary, bool, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}
	rows, err := s.Store.ListIssues(ctx, s.Store.Pool, workspaceID, limit+1, before, projectID)
	if err != nil {
		return nil, false, apperr.Internal()
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	return rows, hasMore, nil
}

func (s *Issues) Pass(ctx context.Context, workspaceID, issueID, turnID string, actor Actor, input PassInput) error {
	summary := strings.TrimSpace(input.Summary)
	nextBrief := strings.TrimSpace(input.NextBrief)
	questions := make([]string, 0, len(input.OpenQuestions))
	for _, question := range input.OpenQuestions {
		if trimmed := strings.TrimSpace(question); trimmed != "" {
			questions = append(questions, trimmed)
		}
	}

	tx, err := s.Store.Pool.Begin(ctx)
	if err != nil {
		return apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	issue, turn, err := s.lockIssueAndTurn(ctx, tx, workspaceID, issueID, turnID)
	if err != nil {
		return err
	}
	actor.IsIssueCreator = issue.CreatedBy == actor.UserID
	isHolder := turn.HolderKind == string(relay.HolderMember) && turn.HolderID == actor.UserID
	if err := relay.GuardPass(relay.TurnState(turn.State), relay.Actor{
		UserID: actor.UserID, CanManage: actor.CanManage, IsIssueCreator: actor.IsIssueCreator,
	}, isHolder); err != nil {
		return mapGuardError(err)
	}

	hasNext, err := s.Store.HasLaterTurn(ctx, tx, issueID, turn.Position)
	if err != nil {
		return apperr.Cause(err)
	}
	if fields := relay.ValidateHandoff(summary, nextBrief, hasNext, questions); len(fields) > 0 {
		return apperr.Validation(fields)
	}

	handoff, err := s.Store.CreateHandoff(
		ctx, tx, turn.ID, "member", actor.UserID, summary, nextBrief, questions, nil, &actor.UserID,
	)
	if err != nil {
		return apperr.Cause(err)
	}
	if err := s.Store.CompleteTurn(ctx, tx, turn.ID, string(relay.StateDone)); err != nil {
		return apperr.Cause(err)
	}

	payload := map[string]any{
		"turn_id":     turn.ID,
		"handoff_id":  handoff.ID,
		"position":    turn.Position,
		"actor_label": actor.DisplayName,
	}
	if err := s.Store.InsertActivity(
		ctx, tx, workspaceID, issueID, "member", &actor.UserID, "turn.passed", payload,
	); err != nil {
		return apperr.Cause(err)
	}
	if err := s.Store.InsertOutboxEvent(ctx, tx, workspaceID, issueID, "turn.passed", payload); err != nil {
		return apperr.Cause(err)
	}

	var brief *string
	if hasNext && handoff.NextBrief != "" {
		brief = &handoff.NextBrief
	}
	if err := s.advance(ctx, tx, workspaceID, issue, turn, brief, "member", &actor.UserID, actor.DisplayName); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func (s *Issues) AcceptCode(ctx context.Context, workspaceID, issueID, turnID string, actor Actor) error {
	tx, err := s.Store.Pool.Begin(ctx)
	if err != nil {
		return apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	issue, turn, err := s.lockIssueAndTurn(ctx, tx, workspaceID, issueID, turnID)
	if err != nil {
		return err
	}
	actor.IsIssueCreator = issue.CreatedBy == actor.UserID
	if err := relay.GuardApprove(relay.TurnState(turn.State), relay.Actor{
		UserID: actor.UserID, CanManage: actor.CanManage, IsIssueCreator: actor.IsIssueCreator,
	}); err != nil {
		return mapGuardError(err)
	}
	if issue.RepositoryID == nil {
		return apperr.Validation(map[string]string{
			"repository_id": "这一棒没有关联代码仓库，无需代码验收。",
		})
	}

	handoff, err := s.Store.LatestHandoffForTurn(ctx, tx, turn.ID)
	if err != nil {
		if store.IsNotFound(err) {
			return apperr.Conflict("turn_state_changed", "这一棒没有可审核的交接，请刷新后重试。")
		}
		return apperr.Cause(err)
	}
	if handoff.CodeAcceptedAt != nil {
		return nil
	}
	if err := s.Store.AcceptCode(ctx, tx, handoff.ID, actor.UserID); err != nil {
		return apperr.Cause(err)
	}

	payload := map[string]any{
		"turn_id":     turn.ID,
		"handoff_id":  handoff.ID,
		"position":    turn.Position,
		"actor_label": actor.DisplayName,
	}
	if err := s.Store.InsertActivity(
		ctx, tx, workspaceID, issueID, "member", &actor.UserID, "turn.code_approved", payload,
	); err != nil {
		return apperr.Cause(err)
	}
	if err := s.Store.InsertOutboxEvent(ctx, tx, workspaceID, issueID, "turn.code_approved", payload); err != nil {
		return apperr.Cause(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func (s *Issues) Approve(ctx context.Context, workspaceID, issueID, turnID string, actor Actor) error {
	tx, err := s.Store.Pool.Begin(ctx)
	if err != nil {
		return apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	issue, turn, err := s.lockIssueAndTurn(ctx, tx, workspaceID, issueID, turnID)
	if err != nil {
		return err
	}
	actor.IsIssueCreator = issue.CreatedBy == actor.UserID
	if err := relay.GuardApprove(relay.TurnState(turn.State), relay.Actor{
		UserID: actor.UserID, CanManage: actor.CanManage, IsIssueCreator: actor.IsIssueCreator,
	}); err != nil {
		return mapGuardError(err)
	}

	handoff, err := s.Store.LatestHandoffForTurn(ctx, tx, turn.ID)
	if err != nil {
		if store.IsNotFound(err) {
			return apperr.Conflict("turn_state_changed", "这一棒没有可审核的交接，请刷新后重试。")
		}
		return apperr.Cause(err)
	}
	if err := s.Store.AcceptHandoff(ctx, tx, handoff.ID, actor.UserID); err != nil {
		return apperr.Cause(err)
	}
	if err := s.Store.CompleteTurn(ctx, tx, turn.ID, string(relay.StateDone)); err != nil {
		return apperr.Cause(err)
	}

	payload := map[string]any{
		"turn_id":     turn.ID,
		"handoff_id":  handoff.ID,
		"position":    turn.Position,
		"actor_label": actor.DisplayName,
	}
	if err := s.Store.InsertActivity(
		ctx, tx, workspaceID, issueID, "member", &actor.UserID, "turn.approved", payload,
	); err != nil {
		return apperr.Cause(err)
	}
	if err := s.Store.InsertOutboxEvent(ctx, tx, workspaceID, issueID, "turn.approved", payload); err != nil {
		return apperr.Cause(err)
	}

	var brief *string
	if handoff.NextBrief != "" {
		brief = &handoff.NextBrief
	}
	if err := s.advance(ctx, tx, workspaceID, issue, turn, brief, "member", &actor.UserID, actor.DisplayName); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

// PromoteProcessFile 把过程文件人工提升为交付物：模型/规则归类有误时的人工覆盖。
// 过程文件在运行时已由 daemon 实测（存在性/sha256），提升后沿用机器校验结果并
// 重新推导 effective_status；只允许在待审核状态操作，验收过的交接不再改动。
func (s *Issues) PromoteProcessFile(
	ctx context.Context, workspaceID, issueID, turnID string, actor Actor, filePath string,
) error {
	filePath = strings.TrimSpace(filePath)
	if filePath == "" {
		return apperr.Validation(map[string]string{"path": "请给出要提升的过程文件路径。"})
	}

	tx, err := s.Store.Pool.Begin(ctx)
	if err != nil {
		return apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	issue, turn, err := s.lockIssueAndTurn(ctx, tx, workspaceID, issueID, turnID)
	if err != nil {
		return err
	}
	actor.IsIssueCreator = issue.CreatedBy == actor.UserID
	if err := relay.GuardApprove(relay.TurnState(turn.State), relay.Actor{
		UserID: actor.UserID, CanManage: actor.CanManage, IsIssueCreator: actor.IsIssueCreator,
	}); err != nil {
		return mapGuardError(err)
	}

	handoff, err := s.Store.LatestHandoffForTurn(ctx, tx, turn.ID)
	if err != nil {
		if store.IsNotFound(err) {
			return apperr.Conflict("turn_state_changed", "这一棒没有可审核的交接，请刷新后重试。")
		}
		return apperr.Cause(err)
	}
	var contract HandoffContract
	if len(handoff.Contract) > 0 {
		if err := json.Unmarshal(handoff.Contract, &contract); err != nil {
			return apperr.Cause(err)
		}
	}
	found := -1
	for index := range contract.ProcessFiles {
		if contract.ProcessFiles[index].Path == filePath {
			found = index
			break
		}
	}
	if found < 0 {
		return apperr.NotFound("process_file_not_found", "这个过程文件不在交接里，可能已被提升或刷新后重试。")
	}
	entry := contract.ProcessFiles[found]
	entry.Reclassified = false
	contract.ProcessFiles = append(
		contract.ProcessFiles[:found], contract.ProcessFiles[found+1:]...)
	if len(contract.ProcessFiles) == 0 {
		contract.ProcessFiles = nil
	}
	contract.Artifacts = append(contract.Artifacts, entry)
	contract.DeriveEffectiveStatus()

	contractJSON, err := json.Marshal(contract)
	if err != nil {
		return apperr.Cause(err)
	}
	if err := s.Store.UpdateHandoffContract(ctx, tx, handoff.ID, contractJSON); err != nil {
		return apperr.Cause(err)
	}
	payload := map[string]any{
		"turn_id": turn.ID, "handoff_id": handoff.ID, "position": turn.Position,
		"path": filePath, "actor_label": actor.DisplayName,
	}
	if err := s.Store.InsertActivity(
		ctx, tx, workspaceID, issueID, "member", &actor.UserID, "handoff.artifact_promoted", payload,
	); err != nil {
		return apperr.Cause(err)
	}
	if err := s.Store.InsertOutboxEvent(
		ctx, tx, workspaceID, issueID, "handoff.artifact_promoted", payload,
	); err != nil {
		return apperr.Cause(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func (s *Issues) Assign(ctx context.Context, workspaceID, issueID, turnID string, actor Actor, input AssignInput) error {
	tx, err := s.Store.Pool.Begin(ctx)
	if err != nil {
		return apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	issue, turn, err := s.lockIssueAndTurn(ctx, tx, workspaceID, issueID, turnID)
	if err != nil {
		return err
	}
	actor.IsIssueCreator = issue.CreatedBy == actor.UserID
	if err := relay.GuardAssign(relay.TurnState(turn.State), relay.Actor{
		UserID: actor.UserID, CanManage: actor.CanManage, IsIssueCreator: actor.IsIssueCreator,
	}); err != nil {
		return mapGuardError(err)
	}

	holder, err := s.resolveHolderForAssignment(ctx, tx, workspaceID, input.HolderKind, input.HolderID)
	if err != nil {
		return err
	}
	if err := s.Store.CancelRunsForTurn(ctx, tx, turn.ID); err != nil {
		return apperr.Cause(err)
	}
	if err := s.Store.SetTurnPendingRetry(ctx, tx, turn.ID, nil); err != nil {
		return apperr.Cause(err)
	}

	activation := relay.Activate(holder.relayHolder(), relay.Options{MockEnabled: s.MockEnabled, ManualStart: !s.MockEnabled && !issue.AutoStart})
	reason := waitingReasonPointer(activation.Reason)
	if err := s.Store.ReassignTurn(
		ctx, tx, turn.ID, string(holder.Kind), holder.ID, holder.Label, holder.Color,
		string(activation.State), reason,
	); err != nil {
		return apperr.Cause(err)
	}
	if activation.NeedsRun {
		if err := s.Injections.EnqueueRun(
			ctx, tx, workspaceID, issueID, turn.ID, holder.ID, holder.RuntimeID, 1, 2,
		); err != nil {
			return err
		}
	}

	payload := map[string]any{
		"turn_id":      turn.ID,
		"holder_kind":  string(holder.Kind),
		"holder_id":    holder.ID,
		"holder_label": holder.Label,
		"state":        string(activation.State),
		"actor_label":  actor.DisplayName,
	}
	if activation.State == relay.StateWaiting {
		payload["reason"] = string(activation.Reason)
	}
	if err := s.Store.InsertActivity(
		ctx, tx, workspaceID, issueID, "member", &actor.UserID, "turn.reassigned", payload,
	); err != nil {
		return apperr.Cause(err)
	}
	if err := s.Store.InsertOutboxEvent(ctx, tx, workspaceID, issueID, "turn.reassigned", payload); err != nil {
		return apperr.Cause(err)
	}
	if holder.Kind == relay.HolderMember &&
		(activation.State == relay.StateReady || activation.State == relay.StateRunning) {
		if err := s.Notifier.NotifyTurnAssigned(
			ctx, tx, workspaceID, issueID, holder.ID, &actor.UserID,
		); err != nil {
			return err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func (s *Issues) StartWithRuntime(
	ctx context.Context,
	workspaceID, issueID, turnID, runtimeID string,
	actor Actor,
) error {
	runtimeID = strings.TrimSpace(runtimeID)
	if runtimeID == "" {
		return apperr.Validation(map[string]string{"runtime_id": "请选择一台运行时。"})
	}

	tx, err := s.Store.Pool.Begin(ctx)
	if err != nil {
		return apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	issue, turn, err := s.lockIssueAndTurn(ctx, tx, workspaceID, issueID, turnID)
	if err != nil {
		return err
	}
	actor.IsIssueCreator = issue.CreatedBy == actor.UserID
	if !actor.CanManage && !actor.IsIssueCreator {
		return apperr.Forbidden("forbidden", "只有任务创建者或管理员可以开始执行。")
	}
	if turn.State != string(relay.StateWaiting) ||
		turn.HolderKind != string(relay.HolderAgent) ||
		turn.HolderID == "" {
		return apperr.Conflict("turn_not_waiting", "这一棒现在不需要选择运行时。")
	}

	execution, err := s.Store.AgentExecution(ctx, tx, workspaceID, turn.HolderID)
	if err != nil {
		if store.IsNotFound(err) {
			return apperr.Validation(map[string]string{"holder_id": "这个智能体当前不可用。"})
		}
		return apperr.Cause(err)
	}
	if execution.Deleted || !execution.Enabled {
		return apperr.Validation(map[string]string{"holder_id": "这个智能体已被停用或删除。"})
	}
	runtime, err := s.Store.RuntimeByID(ctx, tx, workspaceID, runtimeID)
	if err != nil {
		if store.IsNotFound(err) {
			return apperr.Validation(map[string]string{"runtime_id": "找不到这台运行时。"})
		}
		return apperr.Cause(err)
	}
	if runtime.RevokedAt != nil || !runtime.IsOnline(time.Now()) {
		return apperr.Validation(map[string]string{"runtime_id": "这台运行时当前离线，无法开始执行。"})
	}
	if !adapterAvailable(execution.AdapterID, runtime.Adapters) {
		return apperr.Validation(map[string]string{"runtime_id": "这台运行时没有安装智能体需要的适配器。"})
	}

	if err := s.Store.CancelRunsForTurn(ctx, tx, turn.ID); err != nil {
		return apperr.Cause(err)
	}
	if err := s.Store.ReassignTurn(
		ctx, tx, turn.ID, turn.HolderKind, turn.HolderID,
		turn.HolderLabelSnapshot, turn.HolderColorSnapshot,
		string(relay.StateRunning), nil,
	); err != nil {
		return apperr.Cause(err)
	}
	pending, hasPending, err := s.Store.TurnPendingRetry(ctx, tx, turn.ID)
	if err != nil {
		return apperr.Cause(err)
	}
	if hasPending {
		if err := s.Injections.EnqueueRunWithRetry(
			ctx, tx, workspaceID, issueID, turn.ID, turn.HolderID, &runtime.ID, 1, 2, pending,
		); err != nil {
			return err
		}
		if err := s.Store.SetTurnPendingRetry(ctx, tx, turn.ID, nil); err != nil {
			return apperr.Cause(err)
		}
	} else if err := s.Injections.EnqueueRun(
		ctx, tx, workspaceID, issueID, turn.ID, turn.HolderID, &runtime.ID, 1, 2,
	); err != nil {
		return err
	}

	payload := map[string]any{
		"turn_id":      turn.ID,
		"runtime_id":   runtime.ID,
		"runtime_name": runtime.Name,
		"actor_label":  actor.DisplayName,
	}
	if err := s.Store.InsertActivity(
		ctx, tx, workspaceID, issueID, "member", &actor.UserID, "turn.started", payload,
	); err != nil {
		return apperr.Cause(err)
	}
	if err := s.Store.InsertOutboxEvent(
		ctx, tx, workspaceID, issueID, "turn.started", payload,
	); err != nil {
		return apperr.Cause(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func (s *Issues) Skip(ctx context.Context, workspaceID, issueID, turnID string, actor Actor, reason string) error {
	reason = strings.TrimSpace(reason)

	tx, err := s.Store.Pool.Begin(ctx)
	if err != nil {
		return apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	issue, turn, err := s.lockIssueAndTurn(ctx, tx, workspaceID, issueID, turnID)
	if err != nil {
		return err
	}
	actor.IsIssueCreator = issue.CreatedBy == actor.UserID
	if err := relay.GuardSkip(relay.TurnState(turn.State), relay.Actor{
		UserID: actor.UserID, CanManage: actor.CanManage, IsIssueCreator: actor.IsIssueCreator,
	}); err != nil {
		return mapGuardError(err)
	}
	if fields := relay.ValidateSkipReason(reason); len(fields) > 0 {
		return apperr.Validation(fields)
	}

	if err := s.Store.CancelRunsForTurn(ctx, tx, turn.ID); err != nil {
		return apperr.Cause(err)
	}
	if err := s.Store.CompleteTurn(ctx, tx, turn.ID, string(relay.StateSkipped)); err != nil {
		return apperr.Cause(err)
	}

	payload := map[string]any{
		"turn_id":     turn.ID,
		"position":    turn.Position,
		"reason":      reason,
		"actor_label": actor.DisplayName,
	}
	if err := s.Store.InsertActivity(
		ctx, tx, workspaceID, issueID, "member", &actor.UserID, "turn.skipped", payload,
	); err != nil {
		return apperr.Cause(err)
	}
	if err := s.Store.InsertOutboxEvent(ctx, tx, workspaceID, issueID, "turn.skipped", payload); err != nil {
		return apperr.Cause(err)
	}

	if err := s.advance(ctx, tx, workspaceID, issue, turn, nil, "member", &actor.UserID, actor.DisplayName); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func (s *Issues) lockIssueAndTurn(
	ctx context.Context,
	tx store.DB,
	workspaceID, issueID, turnID string,
) (domain.Issue, domain.Turn, error) {
	issue, err := s.Store.IssueByIDForUpdate(ctx, tx, workspaceID, issueID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Issue{}, domain.Turn{}, apperr.NotFound("issue_not_found", "找不到任务")
		}
		return domain.Issue{}, domain.Turn{}, apperr.Internal()
	}
	turn, err := s.Store.TurnByIDForUpdate(ctx, tx, issueID, turnID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Issue{}, domain.Turn{}, apperr.NotFound("turn_not_found", "找不到这一棒")
		}
		return domain.Issue{}, domain.Turn{}, apperr.Internal()
	}
	return issue, turn, nil
}

func (s *Issues) resolveHolderForRoute(
	ctx context.Context,
	db store.DB,
	workspaceID, kindRaw, holderID string,
	index int,
) (holderLookup, error) {
	kind := relay.HolderKind(kindRaw)
	holderID = strings.TrimSpace(holderID)

	if kind == relay.HolderMember {
		member, err := s.Store.WorkspaceMemberByID(ctx, db, workspaceID, holderID)
		if err != nil {
			if store.IsNotFound(err) {
				return holderLookup{}, apperr.Validation(map[string]string{
					fmt.Sprintf("turns[%d].holder_id", index): "这位成员不在当前工作区。",
				})
			}
			return holderLookup{}, apperr.Internal()
		}
		return holderLookup{
			Kind:   relay.HolderMember,
			ID:     member.UserID,
			Label:  member.DisplayName,
			Color:  "",
			Exists: true,
		}, nil
	}

	if holderID == "" {
		return holderLookup{
			Kind:  relay.HolderAgent,
			Label: "未绑定",
		}, nil
	}

	agent, err := s.Store.AgentByID(ctx, db, workspaceID, holderID)
	if err != nil {
		if store.IsNotFound(err) {
			return holderLookup{}, apperr.Validation(map[string]string{
				fmt.Sprintf("turns[%d].holder_id", index): "请选择当前工作区的智能体。",
			})
		}
		return holderLookup{}, apperr.Internal()
	}
	if !agent.Enabled {
		return holderLookup{}, apperr.Validation(map[string]string{
			fmt.Sprintf("turns[%d].holder_id", index): "请选择已启用的智能体。",
		})
	}
	execution, err := s.Store.AgentExecution(ctx, db, workspaceID, holderID)
	if err != nil {
		return holderLookup{}, apperr.Internal()
	}
	return holderLookup{
		Kind:           relay.HolderAgent,
		ID:             agent.ID,
		Label:          agent.Name,
		Color:          agent.Color,
		Exists:         true,
		Enabled:        true,
		RuntimeID:      execution.RuntimeID,
		RuntimeBound:   execution.RuntimeID != nil,
		RuntimeOnline:  execution.RuntimeOnline,
		RuntimeRevoked: execution.RuntimeRevoked,
	}, nil
}

func (s *Issues) resolveHolderForAssignment(
	ctx context.Context,
	db store.DB,
	workspaceID, kindRaw, holderID string,
) (holderLookup, error) {
	kind := relay.HolderKind(kindRaw)
	if !relay.ValidHolderKind(kind) {
		return holderLookup{}, apperr.Validation(map[string]string{
			"holder_kind": "请选择成员或智能体。",
		})
	}
	holderID = strings.TrimSpace(holderID)
	if holderID == "" {
		return holderLookup{}, apperr.Validation(map[string]string{
			"holder_id": "请选择这一棒的承接人。",
		})
	}

	if kind == relay.HolderMember {
		member, err := s.Store.WorkspaceMemberByID(ctx, db, workspaceID, holderID)
		if err != nil {
			if store.IsNotFound(err) {
				return holderLookup{}, apperr.Validation(map[string]string{
					"holder_id": "这位成员不在当前工作区。",
				})
			}
			return holderLookup{}, apperr.Internal()
		}
		return holderLookup{
			Kind: relay.HolderMember, ID: member.UserID, Label: member.DisplayName, Exists: true,
		}, nil
	}

	execution, err := s.Store.AgentExecution(ctx, db, workspaceID, holderID)
	if err != nil {
		if store.IsNotFound(err) {
			return holderLookup{}, apperr.Validation(map[string]string{
				"holder_id": "这个智能体当前不可用。",
			})
		}
		return holderLookup{}, apperr.Internal()
	}
	if execution.Deleted {
		return holderLookup{}, apperr.Validation(map[string]string{
			"holder_id": "这个智能体当前不可用。",
		})
	}
	if !execution.Enabled {
		return holderLookup{}, apperr.Validation(map[string]string{
			"holder_id": "这个智能体已被停用。",
		})
	}
	agent, err := s.Store.AgentByID(ctx, db, workspaceID, holderID)
	if err != nil {
		return holderLookup{}, apperr.Internal()
	}
	return holderLookup{
		Kind: relay.HolderAgent, ID: agent.ID, Label: agent.Name, Color: agent.Color,
		Exists: true, Enabled: true,
		RuntimeID: execution.RuntimeID, RuntimeBound: execution.RuntimeID != nil,
		RuntimeOnline: execution.RuntimeOnline, RuntimeRevoked: execution.RuntimeRevoked,
		AdapterID:        execution.AdapterID,
		AdapterAvailable: adapterAvailable(execution.AdapterID, execution.RuntimeAdapters),
	}, nil
}

func (s *Issues) holderForActivation(
	ctx context.Context,
	db store.DB,
	workspaceID string,
	turn domain.Turn,
) (holderLookup, error) {
	holder := holderLookup{
		Kind:  relay.HolderKind(turn.HolderKind),
		ID:    turn.HolderID,
		Label: turn.HolderLabelSnapshot,
		Color: turn.HolderColorSnapshot,
	}
	if turn.HolderID == "" {
		return holder, nil
	}
	if holder.Kind == relay.HolderMember {
		if _, err := s.Store.WorkspaceMemberByID(ctx, db, workspaceID, turn.HolderID); err != nil {
			if store.IsNotFound(err) {
				return holder, nil
			}
			return holderLookup{}, apperr.Internal()
		}
		holder.Exists = true
		return holder, nil
	}
	execution, err := s.Store.AgentExecution(ctx, db, workspaceID, turn.HolderID)
	if err != nil {
		if store.IsNotFound(err) {
			return holder, nil
		}
		return holderLookup{}, apperr.Internal()
	}
	holder.Exists = true
	holder.Deleted = execution.Deleted
	holder.Enabled = execution.Enabled
	holder.RuntimeID = execution.RuntimeID
	holder.RuntimeBound = execution.RuntimeID != nil
	holder.RuntimeOnline = execution.RuntimeOnline
	holder.RuntimeRevoked = execution.RuntimeRevoked
	holder.AdapterID = execution.AdapterID
	holder.AdapterAvailable = adapterAvailable(execution.AdapterID, execution.RuntimeAdapters)
	return holder, nil
}

func adapterAvailable(adapterID string, runtimeAdapters []string) bool {
	if adapterID == "" {
		return true
	}
	if len(runtimeAdapters) == 0 {
		// Old daemons did not report adapters; retain claude compatibility.
		return adapterID == "claude"
	}
	for _, candidate := range runtimeAdapters {
		if candidate == adapterID {
			return true
		}
	}
	return false
}

func (s *Issues) applyActivation(
	ctx context.Context,
	tx store.DB,
	workspaceID string,
	issue domain.Issue,
	turn domain.Turn,
	holder holderLookup,
	brief *string,
	actorKind string,
	actorID *string,
	actorLabel string,
) error {
	if holder.Kind == relay.HolderKind("agent") && s.EntitlementCheck != nil {
		if err := s.EntitlementCheck(ctx, workspaceID); err != nil {
			return err
		}
	}
	activation := relay.Activate(holder.relayHolder(), relay.Options{MockEnabled: s.MockEnabled, ManualStart: !s.MockEnabled && !issue.AutoStart})
	state := string(activation.State)
	reason := waitingReasonPointer(activation.Reason)

	if err := s.Store.ActivateTurn(ctx, tx, turn.ID, state, reason, brief); err != nil {
		return apperr.Cause(err)
	}
	if activation.NeedsRun {
		if err := s.Injections.EnqueueRun(
			ctx, tx, workspaceID, issue.ID, turn.ID, holder.ID, holder.RuntimeID, 1, 2,
		); err != nil {
			return err
		}
	}
	turn.State = state
	turn.WaitingReason = reason

	payload := map[string]any{
		"turn_id":      turn.ID,
		"position":     turn.Position,
		"state":        state,
		"holder_kind":  string(holder.Kind),
		"holder_id":    holder.ID,
		"holder_label": holder.Label,
		"actor_label":  actorLabel,
	}
	verb := "turn.started"
	if activation.State == relay.StateWaiting {
		verb = "turn.waiting"
		payload["reason"] = string(activation.Reason)
	}
	if err := s.Store.InsertActivity(ctx, tx, workspaceID, issue.ID, actorKind, actorID, verb, payload); err != nil {
		return apperr.Cause(err)
	}
	if err := s.Store.InsertOutboxEvent(ctx, tx, workspaceID, issue.ID, verb, payload); err != nil {
		return apperr.Cause(err)
	}
	if holder.Kind == relay.HolderMember &&
		(activation.State == relay.StateReady || activation.State == relay.StateRunning) {
		if err := s.Notifier.NotifyTurnAssigned(
			ctx, tx, workspaceID, issue.ID, holder.ID, actorID,
		); err != nil {
			return err
		}
	}
	return nil
}

func (s *Issues) advance(
	ctx context.Context,
	tx store.DB,
	workspaceID string,
	issue domain.Issue,
	completed domain.Turn,
	brief *string,
	actorKind string,
	actorID *string,
	actorLabel string,
) error {
	next, err := s.Store.NextPendingTurnForUpdate(ctx, tx, issue.ID, completed.Position)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			if err := s.Store.CompleteIssue(ctx, tx, issue.ID); err != nil {
				return apperr.Cause(err)
			}
			issue.Status = "done"
			payload := map[string]any{
				"issue_id":    issue.ID,
				"actor_label": actorLabel,
			}
			if err := s.Store.InsertActivity(
				ctx, tx, workspaceID, issue.ID, actorKind, actorID, "issue.completed", payload,
			); err != nil {
				return apperr.Cause(err)
			}
			return s.Store.InsertOutboxEvent(ctx, tx, workspaceID, issue.ID, "issue.completed", payload)
		}
		return apperr.Cause(err)
	}

	holder, err := s.holderForActivation(ctx, tx, workspaceID, next)
	if err != nil {
		return err
	}
	return s.applyActivation(ctx, tx, workspaceID, issue, next, holder, brief, actorKind, actorID, actorLabel)
}

func waitingReasonPointer(reason relay.WaitingReason) *string {
	if reason == "" {
		return nil
	}
	value := string(reason)
	return &value
}

func mapGuardError(err error) error {
	var guardErr *relay.GuardError
	if errors.As(err, &guardErr) {
		switch guardErr.Code {
		case "turn_state_changed":
			return apperr.Conflict(guardErr.Code, guardErr.Message)
		case "not_turn_holder", "not_reviewer":
			return apperr.Forbidden(guardErr.Code, guardErr.Message)
		default:
			return apperr.Forbidden(guardErr.Code, guardErr.Message)
		}
	}
	return apperr.Cause(err)
}
