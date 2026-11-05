package service

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

const (
	maxSquadName        = 80
	maxSquadDescription = 2000
)

type Squads struct {
	Store *store.Store
}

func NewSquads(st *store.Store) *Squads {
	return &Squads{Store: st}
}

type SquadInput struct {
	Name        string
	Description string
}

type SquadMemberInput struct {
	UserID  string
	AgentID *string
}

func (s *Squads) List(ctx context.Context, workspaceID string) ([]domain.Squad, error) {
	squads, err := s.Store.ListSquads(ctx, s.Store.Pool, workspaceID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return squads, nil
}

func (s *Squads) Get(ctx context.Context, workspaceID, squadID string) (domain.Squad, error) {
	squad, err := s.Store.SquadByID(ctx, s.Store.Pool, workspaceID, squadID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Squad{}, apperr.NotFound("squad_not_found", "找不到小队")
		}
		return domain.Squad{}, apperr.Internal()
	}
	return squad, nil
}

func (s *Squads) Create(
	ctx context.Context, workspaceID, createdBy string, input SquadInput,
) (domain.Squad, error) {
	name, description, fields := normalizeSquad(input)
	if len(fields) > 0 {
		return domain.Squad{}, apperr.Validation(fields)
	}
	squad, err := s.Store.CreateSquad(
		ctx, s.Store.Pool, workspaceID, name, description, createdBy,
	)
	if err != nil {
		return domain.Squad{}, apperr.Cause(err)
	}
	return squad, nil
}

func (s *Squads) Update(
	ctx context.Context, workspaceID, squadID string, input SquadInput,
) (domain.Squad, error) {
	name, description, fields := normalizeSquad(input)
	if len(fields) > 0 {
		return domain.Squad{}, apperr.Validation(fields)
	}
	if _, err := s.Get(ctx, workspaceID, squadID); err != nil {
		return domain.Squad{}, err
	}
	squad, err := s.Store.UpdateSquad(ctx, s.Store.Pool, squadID, name, description)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Squad{}, apperr.NotFound("squad_not_found", "找不到小队")
		}
		return domain.Squad{}, apperr.Internal()
	}
	squad.Members, err = s.Store.SquadMembers(ctx, s.Store.Pool, squadID)
	if err != nil {
		return domain.Squad{}, apperr.Internal()
	}
	return squad, nil
}

func (s *Squads) Delete(ctx context.Context, workspaceID, squadID string) error {
	deleted, err := s.Store.SoftDeleteSquad(ctx, s.Store.Pool, workspaceID, squadID)
	if err != nil {
		return apperr.Internal()
	}
	if !deleted {
		return apperr.NotFound("squad_not_found", "找不到小队")
	}
	return nil
}

func (s *Squads) ReplaceMembers(
	ctx context.Context,
	workspaceID, squadID string,
	inputs []SquadMemberInput,
) (domain.Squad, error) {
	if _, err := s.Get(ctx, workspaceID, squadID); err != nil {
		return domain.Squad{}, err
	}

	members := make([]domain.SquadMember, 0, len(inputs))
	seen := map[string]bool{}
	for index, input := range inputs {
		userID := strings.TrimSpace(input.UserID)
		if userID == "" {
			return domain.Squad{}, apperr.Validation(map[string]string{
				fmt.Sprintf("members[%d].user_id", index): "请选择一位成员。",
			})
		}
		if seen[userID] {
			return domain.Squad{}, apperr.Validation(map[string]string{
				fmt.Sprintf("members[%d].user_id", index): "同一成员只能加入一次。",
			})
		}
		seen[userID] = true
		if _, err := s.Store.WorkspaceMemberByID(ctx, s.Store.Pool, workspaceID, userID); err != nil {
			if store.IsNotFound(err) {
				return domain.Squad{}, apperr.Validation(map[string]string{
					fmt.Sprintf("members[%d].user_id", index): "这位成员不在当前工作区。",
				})
			}
			return domain.Squad{}, apperr.Internal()
		}
		member := domain.SquadMember{UserID: userID, AgentID: input.AgentID}
		if input.AgentID != nil && strings.TrimSpace(*input.AgentID) != "" {
			agentID := strings.TrimSpace(*input.AgentID)
			agent, err := s.Store.AgentByID(ctx, s.Store.Pool, workspaceID, agentID)
			if err != nil {
				if store.IsNotFound(err) {
					return domain.Squad{}, apperr.Validation(map[string]string{
						fmt.Sprintf("members[%d].agent_id", index): "请选择当前工作区的智能体。",
					})
				}
				return domain.Squad{}, apperr.Internal()
			}
			if agent.OwnerUserID != userID {
				return domain.Squad{}, apperr.Validation(map[string]string{
					fmt.Sprintf("members[%d].agent_id", index): "只能借出这位成员自己的智能体。",
				})
			}
			member.AgentID = &agentID
		} else {
			member.AgentID = nil
		}
		members = append(members, member)
	}

	tx, err := s.Store.Pool.Begin(ctx)
	if err != nil {
		return domain.Squad{}, apperr.Internal()
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.Store.ReplaceSquadMembers(ctx, tx, squadID, members); err != nil {
		return domain.Squad{}, apperr.Cause(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Squad{}, apperr.Internal()
	}
	return s.Get(ctx, workspaceID, squadID)
}

func normalizeSquad(input SquadInput) (string, string, map[string]string) {
	name := strings.TrimSpace(input.Name)
	description := strings.TrimSpace(input.Description)
	fields := map[string]string{}
	if name == "" {
		fields["name"] = "请填写小队名称。"
	} else if utf8.RuneCountInString(name) > maxSquadName {
		fields["name"] = "小队名称最多 80 个字符。"
	}
	if utf8.RuneCountInString(description) > maxSquadDescription {
		fields["description"] = "小队说明最多 2000 个字符。"
	}
	return name, description, fields
}
