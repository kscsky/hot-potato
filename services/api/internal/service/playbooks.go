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
	maxPlaybookDescription = 2000
)

type Playbooks struct {
	Store  *store.Store
	Issues *Issues
}

func NewPlaybooks(st *store.Store, issues *Issues) *Playbooks {
	return &Playbooks{Store: st, Issues: issues}
}

type PlaybookStepInput struct {
	Title        string
	Brief        string
	AssigneeKind string
	AssigneeID   string
}

type PlaybookInput struct {
	Name              string
	Description       string
	SquadID           *string
	RepositoryID      *string
	KnowledgeDisabled bool
	Steps             []PlaybookStepInput
}

type DispatchInput struct {
	Title       string
	Description string
	SquadID     *string
	ProjectID   string
}

func (p *Playbooks) List(ctx context.Context, workspaceID string) ([]domain.Playbook, error) {
	playbooks, err := p.Store.ListPlaybooks(ctx, p.Store.Pool, workspaceID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return playbooks, nil
}

func (p *Playbooks) Get(ctx context.Context, workspaceID, playbookID string) (domain.Playbook, error) {
	playbook, err := p.Store.PlaybookByID(ctx, p.Store.Pool, workspaceID, playbookID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Playbook{}, apperr.NotFound("playbook_not_found", "找不到路线模板")
		}
		return domain.Playbook{}, apperr.Internal()
	}
	return playbook, nil
}

func (p *Playbooks) Create(
	ctx context.Context, workspaceID, createdBy string, input PlaybookInput,
) (domain.Playbook, error) {
	normalized, steps, err := p.validate(ctx, workspaceID, input)
	if err != nil {
		return domain.Playbook{}, err
	}
	playbook, err := p.Store.CreatePlaybook(
		ctx, p.Store.Pool, workspaceID, normalized.SquadID, normalized.RepositoryID,
		normalized.Name, normalized.Description, normalized.KnowledgeDisabled, createdBy,
	)
	if err != nil {
		return domain.Playbook{}, apperr.Cause(err)
	}
	if err := p.Store.ReplacePlaybookSteps(ctx, p.Store.Pool, playbook.ID, steps); err != nil {
		return domain.Playbook{}, apperr.Cause(err)
	}
	return p.Get(ctx, workspaceID, playbook.ID)
}

func (p *Playbooks) Update(
	ctx context.Context, workspaceID, playbookID string, input PlaybookInput,
) (domain.Playbook, error) {
	if _, err := p.Get(ctx, workspaceID, playbookID); err != nil {
		return domain.Playbook{}, err
	}
	normalized, steps, err := p.validate(ctx, workspaceID, input)
	if err != nil {
		return domain.Playbook{}, err
	}

	tx, err := p.Store.Pool.Begin(ctx)
	if err != nil {
		return domain.Playbook{}, apperr.Internal()
	}
	defer func() { _ = tx.Rollback(ctx) }()
	playbook, err := p.Store.UpdatePlaybook(
		ctx, tx, workspaceID, playbookID, normalized.SquadID, normalized.RepositoryID,
		normalized.Name, normalized.Description, normalized.KnowledgeDisabled,
	)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Playbook{}, apperr.NotFound("playbook_not_found", "找不到路线模板")
		}
		return domain.Playbook{}, apperr.Cause(err)
	}
	if err := p.Store.ReplacePlaybookSteps(ctx, tx, playbook.ID, steps); err != nil {
		return domain.Playbook{}, apperr.Cause(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Playbook{}, apperr.Internal()
	}
	return p.Get(ctx, workspaceID, playbookID)
}

func (p *Playbooks) Delete(ctx context.Context, workspaceID, playbookID string) error {
	deleted, err := p.Store.SoftDeletePlaybook(ctx, p.Store.Pool, workspaceID, playbookID)
	if err != nil {
		return apperr.Internal()
	}
	if !deleted {
		return apperr.NotFound("playbook_not_found", "找不到路线模板")
	}
	return nil
}

func (p *Playbooks) Dispatch(
	ctx context.Context, workspaceID string, actor Actor, playbookID string, input DispatchInput,
) (string, error) {
	playbook, err := p.Get(ctx, workspaceID, playbookID)
	if err != nil {
		return "", err
	}
	squadID := playbook.SquadID
	if input.SquadID != nil && strings.TrimSpace(*input.SquadID) != "" {
		value := strings.TrimSpace(*input.SquadID)
		squadID = &value
	}
	if squadID != nil {
		if _, err := p.Store.SquadByID(ctx, p.Store.Pool, workspaceID, *squadID); err != nil {
			if store.IsNotFound(err) {
				return "", apperr.Validation(map[string]string{"squad_id": "请选择当前工作区的小队。"})
			}
			return "", apperr.Internal()
		}
	}
	if playbook.RepositoryID != nil {
		if _, err := p.Store.RepositoryByID(
			ctx, p.Store.Pool, workspaceID, *playbook.RepositoryID,
		); err != nil {
			if store.IsNotFound(err) {
				return "", apperr.Validation(map[string]string{
					"repository_id": "模板绑定的仓库已归档，请先更新模板。",
				})
			}
			return "", apperr.Internal()
		}
	}

	turns := make([]CreateTurnInput, 0, len(playbook.Steps))
	for index, step := range playbook.Steps {
		switch step.AssigneeKind {
		case "user":
			turns = append(turns, CreateTurnInput{
				HolderKind: "member", HolderID: step.AssigneeID,
				Title: step.Title, Brief: step.Brief,
			})
		case "agent":
			turns = append(turns, CreateTurnInput{
				HolderKind: "agent", HolderID: step.AssigneeID,
				Title: step.Title, Brief: step.Brief,
			})
		case "squad_member":
			if squadID == nil {
				return "", apperr.Validation(map[string]string{
					fmt.Sprintf("steps[%d].assignee_id", index): "成员步骤需要先选择小队。",
				})
			}
			member, err := p.Store.SquadMemberForUser(ctx, p.Store.Pool, *squadID, step.AssigneeID)
			if err != nil {
				if store.IsNotFound(err) {
					return "", apperr.Validation(map[string]string{
						fmt.Sprintf("steps[%d].assignee_id", index): "这位成员不在所选小队中。",
					})
				}
				return "", apperr.Internal()
			}
			agentID := ""
			if member.AgentID != nil {
				agentID = *member.AgentID
			}
			turns = append(turns, CreateTurnInput{
				HolderKind: "agent", HolderID: agentID,
				Title: step.Title, Brief: step.Brief,
			})
		}
	}

	source := store.IssueSource{
		SquadID:         squadID,
		PlaybookID:      &playbook.ID,
		PlaybookVersion: playbook.Version,
		RepositoryID:    playbook.RepositoryID,
	}
	if projectID := strings.TrimSpace(input.ProjectID); projectID != "" {
		source.ProjectID = &projectID
	}
	return p.Issues.CreateWithSource(ctx, workspaceID, actor, CreateIssueInput{
		Title: input.Title, Description: input.Description, Turns: turns,
	}, source)
}

func (p *Playbooks) validate(
	ctx context.Context, workspaceID string, input PlaybookInput,
) (PlaybookInput, []domain.PlaybookStep, error) {
	name := strings.TrimSpace(input.Name)
	description := strings.TrimSpace(input.Description)
	fields := map[string]string{}
	if name == "" {
		fields["name"] = "请填写模板名称。"
	} else if utf8.RuneCountInString(name) > 80 {
		fields["name"] = "模板名称最多 80 个字符。"
	}
	if utf8.RuneCountInString(description) > maxPlaybookDescription {
		fields["description"] = "模板说明最多 2000 个字符。"
	}
	if len(input.Steps) == 0 {
		fields["steps"] = "至少添加一步。"
	} else if len(input.Steps) > maxRouteTurns {
		fields["steps"] = "模板最多 20 步。"
	}

	var squadID *string
	if input.SquadID != nil && strings.TrimSpace(*input.SquadID) != "" {
		value := strings.TrimSpace(*input.SquadID)
		exists, err := p.Store.SquadExists(ctx, p.Store.Pool, workspaceID, value)
		if err != nil {
			return PlaybookInput{}, nil, apperr.Internal()
		}
		if !exists {
			fields["squad_id"] = "请选择当前工作区的小队。"
		}
		squadID = &value
	}

	var repositoryID *string
	if input.RepositoryID != nil && strings.TrimSpace(*input.RepositoryID) != "" {
		value := strings.TrimSpace(*input.RepositoryID)
		if _, err := p.Store.RepositoryByID(ctx, p.Store.Pool, workspaceID, value); err != nil {
			if store.IsNotFound(err) {
				fields["repository_id"] = "请选择当前工作区的仓库。"
			} else {
				return PlaybookInput{}, nil, apperr.Internal()
			}
		}
		repositoryID = &value
	}

	steps := make([]domain.PlaybookStep, 0, len(input.Steps))
	for index, step := range input.Steps {
		title := strings.TrimSpace(step.Title)
		brief := strings.TrimSpace(step.Brief)
		kind := strings.TrimSpace(step.AssigneeKind)
		assigneeID := strings.TrimSpace(step.AssigneeID)
		switch {
		case title == "":
			fields[fmt.Sprintf("steps[%d].title", index)] = "请填写步骤标题。"
		case utf8.RuneCountInString(title) > maxTurnTitle:
			fields[fmt.Sprintf("steps[%d].title", index)] = "步骤标题最多 120 个字符。"
		}
		if utf8.RuneCountInString(brief) > maxTurnBrief {
			fields[fmt.Sprintf("steps[%d].brief", index)] = "步骤说明最多 2000 个字符。"
		}
		if assigneeID == "" {
			fields[fmt.Sprintf("steps[%d].assignee_id", index)] = "请选择这一步的负责人。"
			continue
		}
		switch kind {
		case "user":
			if _, err := p.Store.WorkspaceMemberByID(ctx, p.Store.Pool, workspaceID, assigneeID); err != nil {
				if store.IsNotFound(err) {
					fields[fmt.Sprintf("steps[%d].assignee_id", index)] = "这位成员不在当前工作区。"
				} else {
					return PlaybookInput{}, nil, apperr.Internal()
				}
			}
		case "agent":
			agent, err := p.Store.AgentByID(ctx, p.Store.Pool, workspaceID, assigneeID)
			if err != nil {
				if store.IsNotFound(err) {
					fields[fmt.Sprintf("steps[%d].assignee_id", index)] = "请选择当前工作区的智能体。"
				} else {
					return PlaybookInput{}, nil, apperr.Internal()
				}
			} else if !agent.Enabled {
				fields[fmt.Sprintf("steps[%d].assignee_id", index)] = "请选择已启用的智能体。"
			}
		case "squad_member":
			if squadID == nil {
				fields[fmt.Sprintf("steps[%d].assignee_id", index)] = "成员步骤需要先选择小队。"
				continue
			}
			if _, err := p.Store.SquadMemberForUser(ctx, p.Store.Pool, *squadID, assigneeID); err != nil {
				if store.IsNotFound(err) {
					fields[fmt.Sprintf("steps[%d].assignee_id", index)] = "这位成员不在所选小队中。"
				} else {
					return PlaybookInput{}, nil, apperr.Internal()
				}
			}
		default:
			fields[fmt.Sprintf("steps[%d].assignee_kind", index)] = "请选择成员或智能体。"
		}
		steps = append(steps, domain.PlaybookStep{
			Position: index + 1, Title: title, Brief: brief,
			AssigneeKind: kind, AssigneeID: assigneeID,
		})
	}
	if len(fields) > 0 {
		return PlaybookInput{}, nil, apperr.Validation(fields)
	}
	return PlaybookInput{
		Name: name, Description: description, SquadID: squadID, RepositoryID: repositoryID,
		KnowledgeDisabled: input.KnowledgeDisabled,
	}, steps, nil
}
