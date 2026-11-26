package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

type ClarifyQuestion struct {
	ID               string   `json:"id"`
	Kind             string   `json:"kind"`
	Text             string   `json:"text"`
	Why              string   `json:"why"`
	Options          []string `json:"options"`
	AllowModelDecide bool     `json:"allow_model_decide"`
}

type ClarifyAnswer struct {
	QuestionID  string   `json:"question_id"`
	Values      []string `json:"values"`
	ModelDecide bool     `json:"model_decide"`
}

type ClarifyDecision struct {
	From string `json:"from"`
	Text string `json:"text"`
}

type ClarifyUnderstanding struct {
	Task      string            `json:"task"`
	Decisions []ClarifyDecision `json:"decisions"`
	Plan      []string          `json:"plan"`
	Risks     []string          `json:"risks"`
}

type ClarifyRound struct {
	Round     int               `json:"round"`
	Message   string            `json:"message"`
	Questions []ClarifyQuestion `json:"questions"`
	Answers   []ClarifyAnswer   `json:"answers"`
}

type ClarifySession struct {
	Status        string                `json:"status"`
	Round         int                   `json:"round"`
	MaxRounds     int                   `json:"max_rounds"`
	AgentID       string                `json:"agent_id"`
	AgentName     string                `json:"agent_name"`
	RuntimeID     string                `json:"runtime_id"`
	RuntimeName   string                `json:"runtime_name"`
	TurnID        string                `json:"turn_id"`
	InvocationID  string                `json:"invocation_id"`
	Message       string                `json:"message"`
	Questions     []ClarifyQuestion     `json:"questions"`
	History       []ClarifyRound        `json:"history"`
	Discarded     []ClarifyRound        `json:"discarded"`
	RecheckNote   string                `json:"recheck_note,omitempty"`
	Understanding *ClarifyUnderstanding `json:"understanding"`
	Assumptions   []string              `json:"assumptions"`
	Error         string                `json:"error,omitempty"`
	// 失败分类（infra/parse/exit/timeout）与子类，供 UI 区分「模型犯蠢」
	// 和「基础设施故障」；仅 status=failed 时有值。
	FailureClass   string    `json:"failure_class,omitempty"`
	FailureSubtype string    `json:"failure_subtype,omitempty"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type Clarifications struct {
	Store       *store.Store
	Issues      *Issues
	Invocations *Invocations
}

func NewClarifications(st *store.Store, issues *Issues, invocations *Invocations) *Clarifications {
	return &Clarifications{Store: st, Issues: issues, Invocations: invocations}
}

// AutoPreflightRecovered is the Execution.AutoPreflight hook: a runtime came
// back online and parked a manual issue at needs_start — start the preflight
// right away when the environment is usable.
func (c *Clarifications) AutoPreflightRecovered(ctx context.Context, workspaceID, issueID string) {
	c.MaybeAutoPreflight(ctx, workspaceID, issueID, Actor{CanManage: true, Automated: true})
}

// MaybeAutoPreflight starts the clarification session on its own when a manual
// issue parks at needs_start even though the agent already has an online
// runtime: everything needed is known, so waiting for a click adds nothing.
// Best-effort — any failure leaves the turn parked for a manual start.
func (c *Clarifications) MaybeAutoPreflight(
	ctx context.Context, workspaceID, issueID string, actor Actor,
) {
	issue, err := c.Store.IssueByID(ctx, c.Store.Pool, workspaceID, issueID)
	if err != nil || issue.AutoStart {
		return
	}
	turns, err := c.Store.TurnsForIssue(ctx, c.Store.Pool, issueID)
	if err != nil {
		return
	}
	for _, turn := range turns {
		if turn.State != "waiting" || turn.WaitingReason == nil ||
			*turn.WaitingReason != "needs_start" ||
			turn.HolderKind != "agent" || turn.HolderID == "" {
			continue
		}
		execution, err := c.Store.AgentExecution(ctx, c.Store.Pool, workspaceID, turn.HolderID)
		if err != nil || execution.RuntimeID == nil || !execution.RuntimeOnline ||
			execution.Deleted || !execution.Enabled ||
			!adapterAvailable(execution.AdapterID, execution.RuntimeAdapters) {
			return
		}
		_, _ = c.Start(ctx, workspaceID, issueID, turn.ID, *execution.RuntimeID, actor)
		return
	}
}

func (c *Clarifications) Get(
	ctx context.Context, workspaceID, issueID string,
) (*ClarifySession, error) {
	_, raw, err := c.Store.LatestTurnClarificationForIssue(
		ctx, c.Store.Pool, workspaceID, issueID,
	)
	if err != nil {
		if store.IsNotFound(err) {
			return nil, nil
		}
		return nil, apperr.Cause(err)
	}
	return decodeClarifySession(raw)
}

func (c *Clarifications) GetForTurn(
	ctx context.Context, workspaceID, issueID, turnID string,
) (*ClarifySession, error) {
	raw, err := c.Store.TurnClarification(
		ctx, c.Store.Pool, workspaceID, issueID, turnID,
	)
	if err != nil {
		if store.IsNotFound(err) {
			return nil, nil
		}
		return nil, apperr.Cause(err)
	}
	return decodeClarifySession(raw)
}

func (c *Clarifications) Start(
	ctx context.Context, workspaceID, issueID, turnID, runtimeID string, actor Actor,
) (*ClarifySession, error) {
	issue, turn, agent, runtime, err := c.validateStart(
		ctx, workspaceID, issueID, turnID, runtimeID, actor,
	)
	if err != nil {
		return nil, err
	}
	existing, err := c.GetForTurn(ctx, workspaceID, issueID, turn.ID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		switch existing.Status {
		case "checking", "questions", "confirm", "clear":
			return nil, apperr.Conflict("clarification_active", "这一棒已经在澄清中。")
		}
		if existing.InvocationID != "" {
			// 替换 failed 会话前，确保旧预检不会继续跑。
			_, _ = c.Invocations.Cancel(ctx, workspaceID, existing.InvocationID)
		}
		if existing.Status == "failed" {
			// 失败的轮次要重试，不是重来：保留历史回答，只重跑坏掉的这一轮。
			existing.Status = "checking"
			existing.Error = ""
			existing.Message = ""
			existing.Questions = []ClarifyQuestion{}
			existing.RuntimeID = runtime.ID
			existing.RuntimeName = runtime.Name
			existing.UpdatedAt = time.Now().UTC()
			if err := c.save(ctx, workspaceID, issueID, existing); err != nil {
				return nil, err
			}
			if err := c.enqueue(ctx, workspaceID, actor.UserID, issue, turn, existing); err != nil {
				existing.Status = "failed"
				existing.Error = err.Error()
				_ = c.save(ctx, workspaceID, issueID, existing)
				return nil, err
			}
			return existing, nil
		}
	}
	agentName := strings.TrimSpace(turn.HolderLabelSnapshot)
	if agentName == "" {
		agentName = agent.ID
	}
	session := &ClarifySession{
		Status: "checking", Round: 1, MaxRounds: 5,
		AgentID: agent.ID, AgentName: agentName,
		RuntimeID: runtime.ID, RuntimeName: runtime.Name,
		TurnID: turn.ID, Questions: []ClarifyQuestion{},
		History: []ClarifyRound{}, Assumptions: []string{},
		UpdatedAt: time.Now().UTC(),
	}
	if err := c.save(ctx, workspaceID, issueID, session); err != nil {
		return nil, err
	}
	if err := c.enqueue(ctx, workspaceID, actor.UserID, issue, turn, session); err != nil {
		session.Status = "failed"
		session.Error = err.Error()
		_ = c.save(ctx, workspaceID, issueID, session)
		return nil, err
	}
	return session, nil
}

func (c *Clarifications) Answers(
	ctx context.Context, workspaceID, issueID string, actor Actor, answers []ClarifyAnswer,
) (*ClarifySession, error) {
	session, issue, turn, err := c.activeSession(ctx, workspaceID, issueID)
	if err != nil {
		return nil, err
	}
	if session.Status != "questions" {
		return nil, apperr.Conflict("clarification_not_asking", "当前不在提问阶段。")
	}
	byQuestion := map[string]ClarifyAnswer{}
	for _, answer := range answers {
		byQuestion[answer.QuestionID] = answer
	}
	for _, question := range session.Questions {
		answer, ok := byQuestion[question.ID]
		if !ok || (!answer.ModelDecide && len(trimNonEmpty(answer.Values)) == 0) {
			return nil, apperr.Validation(map[string]string{
				"answers": "请回答所有问题，或选择由智能体决定。",
			})
		}
	}
	session.History = append(session.History, ClarifyRound{
		Round: session.Round, Message: session.Message,
		Questions: session.Questions, Answers: answers,
	})
	session.Round++
	session.Questions = []ClarifyQuestion{}
	session.Status = "checking"
	session.Message = ""
	session.UpdatedAt = time.Now().UTC()
	if err := c.save(ctx, workspaceID, issueID, session); err != nil {
		return nil, err
	}
	if err := c.enqueue(ctx, workspaceID, actor.UserID, issue, turn, session); err != nil {
		session.Status = "failed"
		session.Error = err.Error()
		_ = c.save(ctx, workspaceID, issueID, session)
		return nil, err
	}
	return session, nil
}

func (c *Clarifications) More(
	ctx context.Context, workspaceID, issueID string, actor Actor,
) (*ClarifySession, error) {
	session, issue, turn, err := c.activeSession(ctx, workspaceID, issueID)
	if err != nil {
		return nil, err
	}
	if session.Status != "confirm" && session.Status != "clear" {
		return nil, apperr.Conflict("clarification_not_ready", "当前不需要继续澄清。")
	}
	if session.Round >= session.MaxRounds {
		return nil, apperr.Conflict("clarification_round_limit", "已经达到最多 5 轮。")
	}
	session.Round++
	session.Status = "checking"
	session.Questions = []ClarifyQuestion{}
	session.Message = ""
	session.UpdatedAt = time.Now().UTC()
	if err := c.save(ctx, workspaceID, issueID, session); err != nil {
		return nil, err
	}
	if err := c.enqueue(ctx, workspaceID, actor.UserID, issue, turn, session); err != nil {
		session.Status = "failed"
		session.Error = err.Error()
		_ = c.save(ctx, workspaceID, issueID, session)
		return nil, err
	}
	return session, nil
}

// Recheck 作废当前轮：问题归档保留（只读、不带入下次预检上下文的方向），
// 用户的补充信息注入新一轮需求预检。适用于预检方向偏差太大的情况。
func (c *Clarifications) Recheck(
	ctx context.Context, workspaceID, issueID string, actor Actor, note string,
) (*ClarifySession, error) {
	note = strings.TrimSpace(note)
	if note == "" {
		return nil, apperr.Validation(map[string]string{
			"note": "请补充这次预检偏在哪、希望智能体重点关注什么。",
		})
	}
	note = truncateRunes(note, 2000)
	session, issue, turn, err := c.activeSession(ctx, workspaceID, issueID)
	if err != nil {
		return nil, err
	}
	if session.Status != "questions" && session.Status != "confirm" {
		return nil, apperr.Conflict("clarification_not_recheckable", "当前不在可重新预检的阶段。")
	}
	if session.Round >= session.MaxRounds {
		return nil, apperr.Conflict("clarification_round_limit", "已经达到最多 5 轮。")
	}
	// 作废当前轮：归档保留供回看，不进入下一轮的提问方向。
	archived := ClarifyRound{
		Round: session.Round, Message: session.Message,
		Questions: session.Questions, Answers: []ClarifyAnswer{},
	}
	if session.Status == "confirm" && session.Understanding != nil {
		archived.Message = strings.TrimSpace(session.Understanding.Task)
	}
	session.Discarded = append(session.Discarded, archived)
	session.Round++
	session.Status = "checking"
	session.Message = ""
	session.Questions = []ClarifyQuestion{}
	session.Understanding = nil
	session.Assumptions = []string{}
	session.RecheckNote = note
	session.UpdatedAt = time.Now().UTC()
	if err := c.save(ctx, workspaceID, issueID, session); err != nil {
		return nil, err
	}
	if session.InvocationID != "" {
		// 旧预检若还在跑（竞态），立刻取消，迟到的结果会被终态守卫丢弃。
		_, _ = c.Invocations.Cancel(ctx, workspaceID, session.InvocationID)
	}
	if err := c.enqueue(ctx, workspaceID, actor.UserID, issue, turn, session); err != nil {
		session.Status = "failed"
		session.Error = err.Error()
		_ = c.save(ctx, workspaceID, issueID, session)
		return nil, err
	}
	return session, nil
}

func (c *Clarifications) Confirm(
	ctx context.Context, workspaceID, issueID string, actor Actor,
) error {
	return c.finish(ctx, workspaceID, issueID, actor, "confirmed")
}

func (c *Clarifications) Skip(
	ctx context.Context, workspaceID, issueID string, actor Actor,
) error {
	return c.finish(ctx, workspaceID, issueID, actor, "skipped")
}

func (c *Clarifications) finish(
	ctx context.Context, workspaceID, issueID string, actor Actor, status string,
) error {
	session, err := c.Get(ctx, workspaceID, issueID)
	if err != nil {
		return err
	}
	if session == nil {
		return apperr.NotFound("clarification_not_found", "找不到这次澄清。")
	}
	if status == "confirmed" && session.Status != "confirm" && session.Status != "clear" {
		return apperr.Conflict("clarification_not_ready", "当前还没有理解确认单。")
	}
	switch session.Status {
	case "confirmed", "skipped":
		return apperr.Conflict("clarification_finished", "这次澄清已经结束。")
	}
	previous := session.Status
	session.Status = status
	session.UpdatedAt = time.Now().UTC()
	if err := c.save(ctx, workspaceID, issueID, session); err != nil {
		return err
	}
	if session.InvocationID != "" {
		// 还在跑的预检立刻取消，daemon 下一个心跳就会杀掉进程；
		// 迟到的结果上报会被终态守卫丢弃。
		_, _ = c.Invocations.Cancel(ctx, workspaceID, session.InvocationID)
	}
	if err := c.Issues.StartWithRuntime(
		ctx, workspaceID, issueID, session.TurnID, session.RuntimeID, actor,
	); err != nil {
		session.Status = previous
		session.UpdatedAt = time.Now().UTC()
		_ = c.save(ctx, workspaceID, issueID, session)
		return err
	}
	return nil
}

func (c *Clarifications) validateStart(
	ctx context.Context, workspaceID, issueID, turnID, runtimeID string, actor Actor,
) (domain.Issue, domain.Turn, store.AgentExecution, domain.Runtime, error) {
	issue, err := c.Store.IssueByID(ctx, c.Store.Pool, workspaceID, issueID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Issue{}, domain.Turn{}, store.AgentExecution{}, domain.Runtime{},
				apperr.NotFound("issue_not_found", "找不到任务")
		}
		return domain.Issue{}, domain.Turn{}, store.AgentExecution{}, domain.Runtime{},
			apperr.Cause(err)
	}
	if !actor.CanManage && issue.CreatedBy != actor.UserID {
		return domain.Issue{}, domain.Turn{}, store.AgentExecution{}, domain.Runtime{},
			apperr.Forbidden("forbidden", "只有任务创建者或管理员可以开始执行。")
	}
	turns, err := c.Store.TurnsForIssue(ctx, c.Store.Pool, issueID)
	if err != nil {
		return domain.Issue{}, domain.Turn{}, store.AgentExecution{}, domain.Runtime{},
			apperr.Cause(err)
	}
	var turn domain.Turn
	found := false
	for _, candidate := range turns {
		if candidate.ID == turnID {
			turn = candidate
			found = true
			break
		}
	}
	if !found {
		return domain.Issue{}, domain.Turn{}, store.AgentExecution{}, domain.Runtime{},
			apperr.NotFound("turn_not_found", "找不到这一棒")
	}
	if turn.State != "waiting" || turn.HolderKind != "agent" || turn.HolderID == "" {
		return domain.Issue{}, domain.Turn{}, store.AgentExecution{}, domain.Runtime{},
			apperr.Conflict("turn_not_waiting", "这一棒现在不需要预检。")
	}
	execution, err := c.Store.AgentExecution(ctx, c.Store.Pool, workspaceID, turn.HolderID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Issue{}, domain.Turn{}, store.AgentExecution{}, domain.Runtime{},
				apperr.Validation(map[string]string{"holder_id": "这个智能体当前不可用。"})
		}
		return domain.Issue{}, domain.Turn{}, store.AgentExecution{}, domain.Runtime{},
			apperr.Cause(err)
	}
	if execution.Deleted || !execution.Enabled {
		return domain.Issue{}, domain.Turn{}, store.AgentExecution{}, domain.Runtime{},
			apperr.Validation(map[string]string{"holder_id": "这个智能体已被停用或删除。"})
	}
	runtime, err := c.Store.RuntimeByID(ctx, c.Store.Pool, workspaceID, runtimeID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Issue{}, domain.Turn{}, store.AgentExecution{}, domain.Runtime{},
				apperr.Validation(map[string]string{"runtime_id": "找不到这台运行时。"})
		}
		return domain.Issue{}, domain.Turn{}, store.AgentExecution{}, domain.Runtime{},
			apperr.Cause(err)
	}
	if runtime.RevokedAt != nil || !runtime.IsOnline(time.Now()) {
		return domain.Issue{}, domain.Turn{}, store.AgentExecution{}, domain.Runtime{},
			apperr.Validation(map[string]string{"runtime_id": "这台运行时当前离线，无法开始预检。"})
	}
	if !adapterAvailable(execution.AdapterID, runtime.Adapters) {
		return domain.Issue{}, domain.Turn{}, store.AgentExecution{}, domain.Runtime{},
			apperr.Validation(map[string]string{"runtime_id": "这台运行时没有安装智能体需要的适配器。"})
	}
	agent := store.AgentExecution{
		ID: execution.ID, WorkspaceID: execution.WorkspaceID,
		RuntimeID: execution.RuntimeID, RuntimeName: execution.RuntimeName,
		Enabled: execution.Enabled, AdapterID: execution.AdapterID,
	}
	return issue, turn, agent, runtime, nil
}

func (c *Clarifications) activeSession(
	ctx context.Context, workspaceID, issueID string,
) (*ClarifySession, domain.Issue, domain.Turn, error) {
	_, raw, err := c.Store.ActiveTurnClarificationForIssue(
		ctx, c.Store.Pool, workspaceID, issueID,
	)
	if err != nil {
		if store.IsNotFound(err) {
			return nil, domain.Issue{}, domain.Turn{}, apperr.NotFound(
				"clarification_not_found", "找不到这次澄清。",
			)
		}
		return nil, domain.Issue{}, domain.Turn{}, apperr.Cause(err)
	}
	session, err := decodeClarifySession(raw)
	if err != nil {
		return nil, domain.Issue{}, domain.Turn{}, err
	}
	if session == nil {
		return nil, domain.Issue{}, domain.Turn{}, apperr.NotFound(
			"clarification_not_found", "找不到这次澄清。",
		)
	}
	issue, err := c.Store.IssueByID(ctx, c.Store.Pool, workspaceID, issueID)
	if err != nil {
		return nil, domain.Issue{}, domain.Turn{}, apperr.Cause(err)
	}
	turns, err := c.Store.TurnsForIssue(ctx, c.Store.Pool, issueID)
	if err != nil {
		return nil, domain.Issue{}, domain.Turn{}, apperr.Cause(err)
	}
	for _, turn := range turns {
		if turn.ID == session.TurnID {
			return session, issue, turn, nil
		}
	}
	return nil, domain.Issue{}, domain.Turn{}, apperr.NotFound("turn_not_found", "找不到这一棒")
}

func (c *Clarifications) enqueue(
	ctx context.Context, workspaceID, actorID string,
	issue domain.Issue, turn domain.Turn, session *ClarifySession,
) error {
	previous, err := c.Store.LatestAcceptedHandoffBeforePosition(
		ctx, c.Store.Pool, issue.ID, turn.Position,
	)
	if err != nil {
		return apperr.Cause(err)
	}
	prompt := buildClarifyInvocationPrompt(issue, turn, session, previous)
	knowledgeNote := ""
	var knowledgeRetrieval domain.KnowledgeRetrieval
	if c.Issues.Injections.Knowledge != nil {
		knowledgeNote, _, knowledgeRetrieval = c.Issues.Injections.Knowledge.RetrieveForRun(
			ctx, issue, turn, previous, knowledgeBudget,
		)
	}
	ref := fmt.Sprintf("%s:clarify:%d:%d", issue.ID, session.Round, time.Now().UnixNano())
	var createdBy *string
	if actorID != "" {
		createdBy = &actorID
	}
	invocation, err := c.Invocations.Enqueue(ctx, InvocationRequest{
		WorkspaceID: workspaceID, IssueID: issue.ID, AgentID: session.AgentID,
		Prompt: prompt, KnowledgeNote: knowledgeNote, Source: "clarify", SourceRef: ref,
		Intent: IntentClarify, RuntimeID: &session.RuntimeID, CreatedBy: createdBy,
	})
	if err != nil {
		return err
	}
	if err := c.Store.SetInvocationKnowledgeRetrieval(
		ctx, c.Store.Pool, invocation.ID, knowledgeRetrieval,
	); err != nil {
		return apperr.Cause(err)
	}
	session.InvocationID = invocation.ID
	session.UpdatedAt = time.Now().UTC()
	return c.save(ctx, workspaceID, issue.ID, session)
}

func (c *Clarifications) save(
	ctx context.Context, workspaceID, issueID string, session *ClarifySession,
) error {
	raw, err := json.Marshal(session)
	if err != nil {
		return apperr.Internal()
	}
	if err := c.Store.SetTurnClarification(
		ctx, c.Store.Pool, workspaceID, issueID, session.TurnID, raw,
	); err != nil {
		return apperr.Cause(err)
	}
	return c.Store.InsertOutboxEvent(
		ctx, c.Store.Pool, workspaceID, issueID, "clarification.updated",
		clarificationEventPayload(issueID, session),
	)
}

func clarificationEventPayload(issueID string, session *ClarifySession) map[string]any {
	return map[string]any{
		"issue_id":      issueID,
		"status":        session.Status,
		"round":         session.Round,
		"turn_id":       session.TurnID,
		"invocation_id": session.InvocationID,
	}
}

func decodeClarifySession(raw []byte) (*ClarifySession, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var session ClarifySession
	if err := json.Unmarshal(raw, &session); err != nil {
		return nil, apperr.Internal()
	}
	if session.Questions == nil {
		session.Questions = []ClarifyQuestion{}
	}
	if session.History == nil {
		session.History = []ClarifyRound{}
	}
	if session.Discarded == nil {
		session.Discarded = []ClarifyRound{}
	}
	if session.Assumptions == nil {
		session.Assumptions = []string{}
	}
	return &session, nil
}

func trimNonEmpty(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func buildClarifyInvocationPrompt(
	issue domain.Issue, turn domain.Turn, session *ClarifySession, previous *domain.Handoff,
) string {
	contextJSON, _ := json.Marshal(session)
	var builder strings.Builder
	builder.WriteString("这是 Hot Potato 的需求预检/澄清阶段。不要开始交付实现，不写仓库或运行目录文件，不推进路线。MCP 工具权限以用户配置的预检放行清单为准。\n\n")
	builder.WriteString("任务：")
	builder.WriteString(issue.Title)
	builder.WriteString("\n")
	if strings.TrimSpace(issue.Description) != "" {
		builder.WriteString("任务说明：")
		builder.WriteString(issue.Description)
		builder.WriteString("\n")
	}
	builder.WriteString(fmt.Sprintf("第 %d 棒：%s\n", turn.Position, turn.Title))
	if strings.TrimSpace(turn.Brief) != "" {
		builder.WriteString("本棒说明：")
		builder.WriteString(turn.Brief)
		builder.WriteString("\n")
	}
	if previous != nil {
		builder.WriteString("\n上一棒已验收的交付（本棒必须在此基础上继续，不要重复已完成的部分）：\n")
		builder.WriteString("摘要：")
		builder.WriteString(truncateRunes(previous.Summary, 4000))
		builder.WriteString("\n")
		if strings.TrimSpace(previous.NextBrief) != "" {
			builder.WriteString("交给本棒的说明：")
			builder.WriteString(truncateRunes(previous.NextBrief, 2000))
			builder.WriteString("\n")
		}
		if len(previous.OpenQuestions) > 0 {
			builder.WriteString("上一棒留下的未决问题：\n")
			for _, question := range previous.OpenQuestions {
				builder.WriteString("- ")
				builder.WriteString(truncateRunes(question, 500))
				builder.WriteString("\n")
			}
		}
	}
	if note := strings.TrimSpace(session.RecheckNote); note != "" {
		builder.WriteString("\n【重要】用户认为上一轮预检方向偏差太大，已将其作废归档（见会话 discarded 字段，仅供你参考哪里跑偏了，不要沿用其中的提问方向）。\n")
		builder.WriteString("用户的补充信息（以它和任务说明为准重新评估）：\n")
		builder.WriteString(truncateRunes(note, 2000))
		builder.WriteString("\n")
	}
	builder.WriteString("已有澄清状态：\n")
	builder.WriteString(truncateRunes(string(contextJSON), 12000))
	builder.WriteString("\n\n")
	builder.WriteString("输出要求与 daemon 的预检提示一致：只输出 questions 或 ready 的 JSON，不要输出其他内容。\n")
	return builder.String()
}

type clarifyPayload struct {
	Status        string                `json:"status"`
	Message       string                `json:"message"`
	Questions     []ClarifyQuestion     `json:"questions"`
	Understanding *ClarifyUnderstanding `json:"understanding"`
	Assumptions   []string              `json:"assumptions"`
}

func failClarifyResult(
	ctx context.Context, st *store.Store, tx store.DB,
	invocation domain.Invocation, message, failureClass, failureSubtype string,
) error {
	turnID, raw, err := st.TurnClarificationByInvocationForUpdate(
		ctx, tx, invocation.WorkspaceID, invocation.IssueID, invocation.ID,
	)
	if err != nil {
		if store.IsNotFound(err) {
			return nil
		}
		return apperr.Cause(err)
	}
	session, err := decodeClarifySession(raw)
	if err != nil || session == nil {
		return err
	}
	if session.Status == "confirmed" || session.Status == "skipped" {
		// 用户已经确认/跳过，迟到的失败上报不能覆盖终态。
		return nil
	}
	session.Status = "failed"
	session.Error = truncateRunes(message, 500)
	session.FailureClass = failureClass
	session.FailureSubtype = failureSubtype
	session.UpdatedAt = time.Now().UTC()
	encoded, err := json.Marshal(session)
	if err != nil {
		return apperr.Internal()
	}
	if err := st.SetTurnClarification(
		ctx, tx, invocation.WorkspaceID, invocation.IssueID, turnID, encoded,
	); err != nil {
		return apperr.Cause(err)
	}
	return st.InsertOutboxEvent(
		ctx, tx, invocation.WorkspaceID, invocation.IssueID, "clarification.updated",
		clarificationEventPayload(invocation.IssueID, session),
	)
}

// applyClarifyResult merges an agent preflight result into the issue session.
// The caller owns the transaction and finishes the invocation.
func applyClarifyResult(
	ctx context.Context, st *store.Store, tx store.DB,
	invocation domain.Invocation, raw []byte,
) error {
	var payload clarifyPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return apperr.Validation(map[string]string{"clarify": "预检结果不是合法 JSON。"})
	}
	if payload.Status != "questions" && payload.Status != "ready" {
		return apperr.Validation(map[string]string{"status": "预检状态只能是 questions 或 ready。"})
	}
	turnID, stored, err := st.TurnClarificationByInvocationForUpdate(
		ctx, tx, invocation.WorkspaceID, invocation.IssueID, invocation.ID,
	)
	if err != nil {
		if store.IsNotFound(err) {
			return apperr.Conflict("clarification_stale", "这次预检已经被新的轮次替换。")
		}
		return apperr.Cause(err)
	}
	session, err := decodeClarifySession(stored)
	if err != nil {
		return err
	}
	if session == nil {
		return apperr.Conflict("clarification_not_found", "找不到这次澄清。")
	}
	if session.Status == "confirmed" || session.Status == "skipped" {
		// 用户已经确认/跳过，迟到的预检结果直接丢弃。
		return nil
	}
	if payload.Status == "questions" && session.Round >= session.MaxRounds {
		for _, question := range payload.Questions {
			if text := strings.TrimSpace(question.Text); text != "" {
				payload.Assumptions = append(payload.Assumptions, "未澄清（已达轮次上限）："+text)
			}
		}
		payload.Questions = nil
		payload.Status = "ready"
	}
	session.Message = strings.TrimSpace(payload.Message)
	// 补充信息只服务这一次重跑，结果落地后清除，避免后续轮次误展示。
	session.RecheckNote = ""
	session.UpdatedAt = time.Now().UTC()
	if payload.Status == "questions" {
		questions := make([]ClarifyQuestion, 0, len(payload.Questions))
		for index, question := range payload.Questions {
			question.Text = strings.TrimSpace(question.Text)
			if question.Text == "" {
				continue
			}
			if question.ID == "" {
				question.ID = fmt.Sprintf("q%d", index+1)
			}
			if question.Kind == "" {
				question.Kind = "single"
			}
			if question.Kind != "single" && question.Kind != "multi" && question.Kind != "text" {
				question.Kind = "text"
			}
			if question.Options == nil {
				question.Options = []string{}
			}
			if !question.AllowModelDecide {
				question.AllowModelDecide = true
			}
			questions = append(questions, question)
		}
		if len(questions) == 0 {
			return apperr.Validation(map[string]string{"questions": "预检没有给出有效问题。"})
		}
		session.Status = "questions"
		session.Questions = questions
	} else {
		understanding := payload.Understanding
		if understanding == nil {
			task := ""
			if issue, issueErr := st.IssueByID(
				ctx, tx, invocation.WorkspaceID, invocation.IssueID,
			); issueErr == nil {
				task = issue.Title
			}
			understanding = &ClarifyUnderstanding{
				Task: task, Decisions: []ClarifyDecision{},
				Plan: []string{}, Risks: []string{},
			}
		}
		session.Status = "clear"
		if len(session.History) > 0 {
			session.Status = "confirm"
		}
		session.Understanding = understanding
		session.Assumptions = payload.Assumptions
		session.Questions = []ClarifyQuestion{}
	}
	encoded, err := json.Marshal(session)
	if err != nil {
		return apperr.Internal()
	}
	if err := st.SetTurnClarification(
		ctx, tx, invocation.WorkspaceID, invocation.IssueID, turnID, encoded,
	); err != nil {
		return apperr.Cause(err)
	}
	return st.InsertOutboxEvent(
		ctx, tx, invocation.WorkspaceID, invocation.IssueID, "clarification.updated",
		clarificationEventPayload(invocation.IssueID, session),
	)
}
