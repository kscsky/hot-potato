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
	maxSkillName        = 120
	maxSkillDescription = 1000
	maxSkillContent     = 20000
)

type Skills struct {
	Store *store.Store
}

func NewSkills(st *store.Store) *Skills {
	return &Skills{Store: st}
}

type SkillInput struct {
	Name        string
	Description string
	Content     string
}

func (s *Skills) List(ctx context.Context, workspaceID string) ([]domain.Skill, error) {
	skills, err := s.Store.ListSkills(ctx, s.Store.Pool, workspaceID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return skills, nil
}

func (s *Skills) Get(ctx context.Context, workspaceID, skillID string) (domain.Skill, error) {
	skill, err := s.Store.SkillByID(ctx, s.Store.Pool, workspaceID, skillID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Skill{}, apperr.NotFound("skill_not_found", "找不到这个技能")
		}
		return domain.Skill{}, apperr.Internal()
	}
	return skill, nil
}

func (s *Skills) Create(
	ctx context.Context, workspaceID, actorID string, input SkillInput,
) (domain.Skill, error) {
	name, description, content, fields := normalizeSkill(input)
	if len(fields) > 0 {
		return domain.Skill{}, apperr.Validation(fields)
	}
	skill, err := s.Store.CreateSkill(
		ctx, s.Store.Pool, workspaceID, name, description, content, actorID,
	)
	if err != nil {
		if store.IsUniqueViolation(err) {
			return domain.Skill{}, apperr.Conflict("skill_exists", "同名技能已经存在。")
		}
		return domain.Skill{}, apperr.Cause(err)
	}
	return skill, nil
}

func (s *Skills) Update(
	ctx context.Context, workspaceID, skillID string, input SkillInput,
) (domain.Skill, error) {
	if _, err := s.Get(ctx, workspaceID, skillID); err != nil {
		return domain.Skill{}, err
	}
	name, description, content, fields := normalizeSkill(input)
	if len(fields) > 0 {
		return domain.Skill{}, apperr.Validation(fields)
	}
	skill, err := s.Store.UpdateSkill(
		ctx, s.Store.Pool, workspaceID, skillID, name, description, content,
	)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Skill{}, apperr.NotFound("skill_not_found", "找不到这个技能")
		}
		if store.IsUniqueViolation(err) {
			return domain.Skill{}, apperr.Conflict("skill_exists", "同名技能已经存在。")
		}
		return domain.Skill{}, apperr.Cause(err)
	}
	return skill, nil
}

func (s *Skills) Archive(ctx context.Context, workspaceID, skillID string) error {
	archived, err := s.Store.ArchiveSkill(ctx, s.Store.Pool, workspaceID, skillID)
	if err != nil {
		return apperr.Internal()
	}
	if !archived {
		return apperr.NotFound("skill_not_found", "找不到这个技能")
	}
	return nil
}

func (s *Skills) Bindings(ctx context.Context, workspaceID, agentID string) ([]domain.Skill, error) {
	if _, err := s.Store.AgentByID(ctx, s.Store.Pool, workspaceID, agentID); err != nil {
		if store.IsNotFound(err) {
			return nil, apperr.NotFound("agent_not_found", "找不到智能体")
		}
		return nil, apperr.Internal()
	}
	skills, err := s.Store.AgentSkills(ctx, s.Store.Pool, workspaceID, agentID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return skills, nil
}

func (s *Skills) ReplaceBindings(
	ctx context.Context, workspaceID, agentID string, skillIDs []string,
) ([]domain.Skill, error) {
	if _, err := s.Store.AgentByID(ctx, s.Store.Pool, workspaceID, agentID); err != nil {
		if store.IsNotFound(err) {
			return nil, apperr.NotFound("agent_not_found", "找不到智能体")
		}
		return nil, apperr.Internal()
	}
	seen := map[string]bool{}
	unique := []string{}
	for index, id := range skillIDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		skill, err := s.Store.SkillByID(ctx, s.Store.Pool, workspaceID, id)
		if err != nil {
			if store.IsNotFound(err) {
				return nil, apperr.Validation(map[string]string{
					fmt.Sprintf("skill_ids[%d]", index): "这个技能不在当前工作区。",
				})
			}
			return nil, apperr.Internal()
		}
		if skill.ArchivedAt != nil {
			return nil, apperr.Validation(map[string]string{
				fmt.Sprintf("skill_ids[%d]", index): "已归档的技能不能绑定。",
			})
		}
		unique = append(unique, id)
	}
	tx, err := s.Store.Pool.Begin(ctx)
	if err != nil {
		return nil, apperr.Internal()
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.Store.ReplaceAgentSkills(ctx, tx, agentID, unique); err != nil {
		return nil, apperr.Cause(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, apperr.Internal()
	}
	return s.Bindings(ctx, workspaceID, agentID)
}

func normalizeSkill(input SkillInput) (string, string, string, map[string]string) {
	name := strings.TrimSpace(input.Name)
	description := strings.TrimSpace(input.Description)
	content := strings.TrimSpace(input.Content)
	fields := map[string]string{}
	if name == "" {
		fields["name"] = "请填写技能名称。"
	} else if utf8.RuneCountInString(name) > maxSkillName {
		fields["name"] = "技能名称最多 120 个字符。"
	}
	if utf8.RuneCountInString(description) > maxSkillDescription {
		fields["description"] = "技能说明最多 1000 个字符。"
	}
	if content == "" {
		fields["content"] = "请填写技能内容。"
	} else if utf8.RuneCountInString(content) > maxSkillContent {
		fields["content"] = "技能内容最多 20000 个字符。"
	}
	return name, description, content, fields
}

// SkillsNote renders the prompt block for an agent's attached skills.
func SkillsNote(skills []domain.Skill, budget int) (string, int) {
	if len(skills) == 0 || budget <= 0 {
		return "", 0
	}
	header := "## 可用技能\n"
	builder := strings.Builder{}
	builder.WriteString(header)
	used := utf8.RuneCountInString(header)
	for _, skill := range skills {
		prefix := fmt.Sprintf("### %s\n", truncateRunes(skill.Name, 120))
		remaining := budget - used - utf8.RuneCountInString(prefix) - 2
		if remaining < 60 {
			break
		}
		content := truncateRunes(skill.Content, remaining)
		block := prefix + content + "\n\n"
		size := utf8.RuneCountInString(block)
		if used+size > budget {
			break
		}
		builder.WriteString(block)
		used += size
	}
	if used <= utf8.RuneCountInString(header) {
		return "", 0
	}
	note := strings.TrimRight(builder.String(), "\n") + "\n"
	return note, utf8.RuneCountInString(note)
}
