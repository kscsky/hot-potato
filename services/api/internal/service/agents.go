package service

import (
	"context"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

// The palette uses Hot Potato color names, not raw hex values from clients.
var agentColors = map[string]struct{}{
	"potato": {},
	"ember":  {},
	"butter": {},
	"leaf":   {},
	"ink":    {},
}

type Agents struct {
	Store *store.Store
}

func NewAgents(st *store.Store) *Agents {
	return &Agents{Store: st}
}

type AgentCreateInput struct {
	Name         string
	Color        string
	Initials     string
	Instructions string
	RuntimeID    string
	OwnerUserID  string
	AdapterID    string
}

type AgentPatch struct {
	Name         *string
	Color        *string
	Initials     *string
	Instructions *string
	Enabled      *bool
	RuntimeID    *string
	OwnerUserID  *string
	AdapterID    *string
	Model        *string
	// TurnTimeoutMinutes overrides the daemon default when > 0; 0 keeps it.
	TurnTimeoutMinutes *int
	MentionEnabled     *bool
	// MaxConcurrency overrides the workspace per-agent quota when > 0; 0 keeps it.
	MaxConcurrency *int
}

var agentAdapters = map[string]struct{}{
	"claude":   {},
	"codex":    {},
	"gemini":   {},
	"deepseek": {},
	"pi":       {},
}

func normalizeAdapter(raw string) (string, bool) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if raw == "" {
		return "claude", true
	}
	if _, ok := agentAdapters[raw]; !ok {
		return "", false
	}
	return raw, true
}

func supportedAdapterMessage() string {
	ids := make([]string, 0, len(agentAdapters))
	for id := range agentAdapters {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return "adapter_id 只支持：" + strings.Join(ids, "、") + "。"
}

func (a *Agents) List(ctx context.Context, workspaceID string) ([]domain.Agent, error) {
	agents, err := a.Store.ListAgents(ctx, a.Store.Pool, workspaceID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	runtimes, err := a.Store.ListRuntimes(ctx, a.Store.Pool, workspaceID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	now := time.Now()
	byID := make(map[string]domain.Runtime, len(runtimes))
	for _, runtime := range runtimes {
		byID[runtime.ID] = runtime
	}
	for index := range agents {
		decorateAgent(&agents[index], byID, now)
	}
	return agents, nil
}

func (a *Agents) Get(ctx context.Context, workspaceID, agentID string) (domain.Agent, error) {
	agent, err := a.Store.AgentByID(ctx, a.Store.Pool, workspaceID, agentID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Agent{}, apperr.NotFound("agent_not_found", "找不到智能体")
		}
		return domain.Agent{}, apperr.Internal()
	}
	return a.decorateOne(ctx, workspaceID, agent)
}

func (a *Agents) decorateOne(ctx context.Context, workspaceID string, agent domain.Agent) (domain.Agent, error) {
	if agent.RuntimeID == nil {
		agent.ExecutionMode = "mock"
		return agent, nil
	}
	runtime, err := a.Store.RuntimeByID(ctx, a.Store.Pool, workspaceID, *agent.RuntimeID)
	if err != nil {
		if store.IsNotFound(err) {
			agent.ExecutionMode = "runtime"
			return agent, nil
		}
		return domain.Agent{}, apperr.Internal()
	}
	byID := map[string]domain.Runtime{runtime.ID: runtime}
	decorateAgent(&agent, byID, time.Now())
	return agent, nil
}

func decorateAgent(agent *domain.Agent, runtimes map[string]domain.Runtime, now time.Time) {
	if agent.RuntimeID == nil {
		agent.ExecutionMode = "mock"
		return
	}
	agent.ExecutionMode = "runtime"
	if runtime, ok := runtimes[*agent.RuntimeID]; ok {
		agent.RuntimeName = runtime.Name
		agent.RuntimeOnline = runtime.IsOnline(now)
	}
}

func (a *Agents) Create(ctx context.Context, workspaceID, actorID string, input AgentCreateInput) (domain.Agent, error) {
	agent, fields := normalizeAgent(AgentCreateInput{
		Name:         input.Name,
		Color:        input.Color,
		Initials:     input.Initials,
		Instructions: input.Instructions,
	})
	adapterID, ok := normalizeAdapter(input.AdapterID)
	if !ok {
		fields["adapter_id"] = supportedAdapterMessage()
	}
	if len(fields) > 0 {
		return domain.Agent{}, apperr.Validation(fields)
	}
	runtimeID, appErr := a.resolveRuntimeBinding(ctx, a.Store.Pool, workspaceID, input.RuntimeID)
	if appErr != nil {
		return domain.Agent{}, appErr
	}
	ownerID, appErr := a.resolveOwner(ctx, a.Store.Pool, workspaceID, input.OwnerUserID, actorID)
	if appErr != nil {
		return domain.Agent{}, appErr
	}

	created, err := a.Store.CreateAgent(
		ctx, a.Store.Pool,
		workspaceID, agent.Name, agent.Color, agent.Initials, agent.Instructions, runtimeID,
		actorID, ownerID, adapterID,
	)
	if err != nil {
		if store.IsUniqueViolation(err) {
			return domain.Agent{}, apperr.Conflict("agent_name_taken", "同名智能体已经存在。")
		}
		return domain.Agent{}, apperr.Internal()
	}
	return a.decorateOne(ctx, workspaceID, created)
}

func (a *Agents) Update(ctx context.Context, workspaceID, actorID, agentID string, patch AgentPatch) (domain.Agent, error) {
	tx, err := a.Store.Pool.Begin(ctx)
	if err != nil {
		return domain.Agent{}, apperr.Internal()
	}
	defer func() { _ = tx.Rollback(ctx) }()

	existing, err := a.Store.AgentByIDForUpdate(ctx, tx, workspaceID, agentID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Agent{}, apperr.NotFound("agent_not_found", "找不到智能体")
		}
		return domain.Agent{}, apperr.Internal()
	}

	merged := AgentCreateInput{
		Name:         existing.Name,
		Color:        existing.Color,
		Initials:     existing.Initials,
		Instructions: existing.Instructions,
	}
	if patch.Name != nil {
		merged.Name = *patch.Name
	}
	if patch.Color != nil {
		merged.Color = *patch.Color
	}
	if patch.Initials != nil {
		merged.Initials = *patch.Initials
	}
	if patch.Instructions != nil {
		merged.Instructions = *patch.Instructions
	}
	if patch.Initials == nil && patch.Name != nil {
		merged.Initials = ""
	}

	normalized, fields := normalizeAgent(merged)
	if len(fields) > 0 {
		return domain.Agent{}, apperr.Validation(fields)
	}

	runtimeRaw := ""
	if existing.RuntimeID != nil {
		runtimeRaw = *existing.RuntimeID
	}
	if patch.RuntimeID != nil {
		runtimeRaw = *patch.RuntimeID
	}
	runtimeID, appErr := a.resolveRuntimeBinding(ctx, tx, workspaceID, runtimeRaw)
	if appErr != nil {
		return domain.Agent{}, appErr
	}

	enabled := existing.Enabled
	if patch.Enabled != nil {
		enabled = *patch.Enabled
	}
	ownerID := existing.OwnerUserID
	if ownerID == "" {
		ownerID = actorID
	}
	if patch.OwnerUserID != nil {
		ownerID, appErr = a.resolveOwner(ctx, tx, workspaceID, *patch.OwnerUserID, actorID)
		if appErr != nil {
			return domain.Agent{}, appErr
		}
	}
	adapterRaw := existing.AdapterID
	if patch.AdapterID != nil {
		adapterRaw = *patch.AdapterID
	}
	adapterID, ok := normalizeAdapter(adapterRaw)
	if !ok {
		return domain.Agent{}, apperr.Validation(map[string]string{
			"adapter_id": supportedAdapterMessage(),
		})
	}

	model := existing.Model
	if patch.Model != nil {
		model = strings.TrimSpace(*patch.Model)
		if utf8.RuneCountInString(model) > 120 {
			return domain.Agent{}, apperr.Validation(map[string]string{
				"model": "模型标识最多 120 个字符。",
			})
		}
	}
	turnTimeout := existing.TurnTimeoutMinutes
	if patch.TurnTimeoutMinutes != nil {
		turnTimeout = *patch.TurnTimeoutMinutes
		if turnTimeout < 0 || turnTimeout > 240 {
			return domain.Agent{}, apperr.Validation(map[string]string{
				"turn_timeout_minutes": "单回合超时要在 0 到 240 分钟之间，0 表示跟随运行时默认。",
			})
		}
	}
	mentionEnabled := existing.MentionEnabled
	if patch.MentionEnabled != nil {
		mentionEnabled = *patch.MentionEnabled
	}
	maxConcurrency := existing.MaxConcurrency
	if patch.MaxConcurrency != nil {
		maxConcurrency = *patch.MaxConcurrency
		if maxConcurrency < 0 || maxConcurrency > 10 {
			return domain.Agent{}, apperr.Validation(map[string]string{
				"max_concurrency": "最大并发要在 0 到 10 之间，0 表示跟随工作区配额。",
			})
		}
	}

	updated, err := a.Store.UpdateAgent(
		ctx, tx, agentID,
		normalized.Name, normalized.Color, normalized.Initials, normalized.Instructions,
		enabled, runtimeID, ownerID, adapterID, model, turnTimeout, mentionEnabled, maxConcurrency,
	)
	if err != nil {
		if store.IsUniqueViolation(err) {
			return domain.Agent{}, apperr.Conflict("agent_name_taken", "同名智能体已经存在。")
		}
		return domain.Agent{}, apperr.Internal()
	}

	if existing.Enabled && !enabled {
		if err := a.stopAgentTurns(ctx, tx, workspaceID, actorID, agentID, "agent_disabled"); err != nil {
			return domain.Agent{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.Agent{}, apperr.Internal()
	}
	return updated, nil
}

func (a *Agents) Delete(ctx context.Context, workspaceID, actorID, agentID string) error {
	tx, err := a.Store.Pool.Begin(ctx)
	if err != nil {
		return apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := a.Store.AgentByIDForUpdate(ctx, tx, workspaceID, agentID); err != nil {
		if store.IsNotFound(err) {
			return apperr.NotFound("agent_not_found", "找不到智能体")
		}
		return apperr.Cause(err)
	}
	if _, err := a.Store.SoftDeleteAgent(ctx, tx, workspaceID, agentID); err != nil {
		if store.IsNotFound(err) {
			return apperr.NotFound("agent_not_found", "找不到智能体")
		}
		return apperr.Cause(err)
	}
	if err := a.stopAgentTurns(ctx, tx, workspaceID, actorID, agentID, "agent_deleted"); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func (a *Agents) resolveRuntimeBinding(
	ctx context.Context,
	db store.DB,
	workspaceID, raw string,
) (*string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	runtime, err := a.Store.RuntimeByID(ctx, db, workspaceID, raw)
	if err != nil {
		if store.IsNotFound(err) {
			return nil, apperr.Validation(map[string]string{
				"runtime_id": "选择本工作区内的运行时。",
			})
		}
		return nil, apperr.Internal()
	}
	if runtime.RevokedAt != nil {
		return nil, apperr.Validation(map[string]string{
			"runtime_id": "该运行时已撤销。",
		})
	}
	return &runtime.ID, nil
}

func (a *Agents) resolveOwner(
	ctx context.Context,
	db store.DB,
	workspaceID, raw, fallback string,
) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		raw = fallback
	}
	if raw == "" {
		return "", apperr.Validation(map[string]string{
			"owner_user_id": "请选择智能体的归属成员。",
		})
	}
	if _, err := a.Store.WorkspaceMemberByID(ctx, db, workspaceID, raw); err != nil {
		if store.IsNotFound(err) {
			return "", apperr.Validation(map[string]string{
				"owner_user_id": "归属成员必须在当前工作区。",
			})
		}
		return "", apperr.Internal()
	}
	return raw, nil
}

// AgentActivity bundles the recent runs and outcome counts for the detail
// page sidebar.
type AgentActivity struct {
	Runs      []store.AgentRunSummary
	Succeeded int
	Failed    int
}

func (a *Agents) Activity(ctx context.Context, workspaceID, agentID string) (AgentActivity, error) {
	if _, err := a.Get(ctx, workspaceID, agentID); err != nil {
		return AgentActivity{}, err
	}
	runs, err := a.Store.AgentRecentRuns(ctx, a.Store.Pool, workspaceID, agentID, 5)
	if err != nil {
		return AgentActivity{}, apperr.Cause(err)
	}
	succeeded, failed, err := a.Store.AgentRunStats(ctx, a.Store.Pool, workspaceID, agentID)
	if err != nil {
		return AgentActivity{}, apperr.Cause(err)
	}
	return AgentActivity{Runs: runs, Succeeded: succeeded, Failed: failed}, nil
}

// SetDefault pins (true) or clears (false) this agent as the workspace
// default assignee for new issues.
func (a *Agents) SetDefault(ctx context.Context, workspaceID, agentID string, pin bool) (domain.Workspace, error) {
	var target *string
	if pin {
		agent, err := a.Get(ctx, workspaceID, agentID)
		if err != nil {
			return domain.Workspace{}, err
		}
		target = &agent.ID
	} else {
		workspace, err := a.Store.WorkspaceByID(ctx, a.Store.Pool, workspaceID)
		if err != nil {
			return domain.Workspace{}, apperr.Cause(err)
		}
		if workspace.DefaultAgentID == nil || *workspace.DefaultAgentID != agentID {
			return workspace, nil
		}
	}
	workspace, err := a.Store.SetWorkspaceDefaultAgent(ctx, a.Store.Pool, workspaceID, target)
	if err != nil {
		return domain.Workspace{}, apperr.Cause(err)
	}
	return workspace, nil
}

func (a *Agents) stopAgentTurns(
	ctx context.Context,
	tx store.DB,
	workspaceID, actorID, agentID, reason string,
) error {
	turns, err := a.Store.StopTurnsForAgent(ctx, tx, agentID, reason)
	if err != nil {
		return apperr.Cause(err)
	}
	for _, turn := range turns {
		if err := a.Store.CancelRunsForTurn(ctx, tx, turn.ID); err != nil {
			return apperr.Cause(err)
		}
		payload := map[string]any{
			"turn_id":  turn.ID,
			"agent_id": agentID,
			"reason":   reason,
		}
		if err := a.Store.InsertActivity(
			ctx, tx, workspaceID, turn.IssueID, "member", &actorID, "turn.waiting", payload,
		); err != nil {
			return apperr.Cause(err)
		}
		if err := a.Store.InsertOutboxEvent(
			ctx, tx, workspaceID, turn.IssueID, "turn.waiting", payload,
		); err != nil {
			return apperr.Cause(err)
		}
	}
	return nil
}

func normalizeAgent(input AgentCreateInput) (AgentCreateInput, map[string]string) {
	fields := map[string]string{}

	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" {
		fields["name"] = "请填写名称。"
	} else if utf8.RuneCountInString(input.Name) > 80 {
		fields["name"] = "名称最多 80 个字符。"
	}

	input.Color = strings.TrimSpace(strings.ToLower(input.Color))
	if input.Color == "" {
		input.Color = "potato"
	} else if _, ok := agentColors[input.Color]; !ok {
		fields["color"] = "请选择 Hot Potato 调色板中的颜色。"
	}

	input.Initials = strings.TrimSpace(input.Initials)
	if input.Initials == "" {
		input.Initials = deriveInitials(input.Name)
	} else if utf8.RuneCountInString(input.Initials) > 4 {
		fields["initials"] = "缩写最多 4 个字符。"
	}

	input.Instructions = strings.TrimSpace(input.Instructions)
	if utf8.RuneCountInString(input.Instructions) > 4000 {
		fields["instructions"] = "职责说明最多 4000 个字符。"
	}

	return input, fields
}

func deriveInitials(name string) string {
	var initials []rune
	for _, field := range strings.Fields(name) {
		r, _ := utf8.DecodeRuneInString(field)
		initials = append(initials, unicode.ToUpper(r))
		if len(initials) == 2 {
			break
		}
	}
	if len(initials) == 0 {
		return "?"
	}
	return string(initials)
}
