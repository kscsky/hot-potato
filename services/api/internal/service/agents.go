package service

import (
	"context"
	"strings"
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
}

type AgentPatch struct {
	Name         *string
	Color        *string
	Initials     *string
	Instructions *string
	Enabled      *bool
}

func (a *Agents) List(ctx context.Context, workspaceID string) ([]domain.Agent, error) {
	agents, err := a.Store.ListAgents(ctx, a.Store.Pool, workspaceID)
	if err != nil {
		return nil, apperr.Internal()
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
	return agent, nil
}

func (a *Agents) Create(ctx context.Context, workspaceID, actorID string, input AgentCreateInput) (domain.Agent, error) {
	agent, fields := normalizeAgent(AgentCreateInput{
		Name:         input.Name,
		Color:        input.Color,
		Initials:     input.Initials,
		Instructions: input.Instructions,
	})
	if len(fields) > 0 {
		return domain.Agent{}, apperr.Validation(fields)
	}

	created, err := a.Store.CreateAgent(
		ctx, a.Store.Pool,
		workspaceID, agent.Name, agent.Color, agent.Initials, agent.Instructions, actorID,
	)
	if err != nil {
		if store.IsUniqueViolation(err) {
			return domain.Agent{}, apperr.Conflict("agent_name_taken", "同名智能体已经存在。")
		}
		return domain.Agent{}, apperr.Internal()
	}
	return created, nil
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

	enabled := existing.Enabled
	if patch.Enabled != nil {
		enabled = *patch.Enabled
	}

	updated, err := a.Store.UpdateAgent(
		ctx, tx, agentID,
		normalized.Name, normalized.Color, normalized.Initials, normalized.Instructions, enabled,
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
