package httpapi

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"
)

type skillTestDTO struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Content    string  `json:"content"`
	ArchivedAt *string `json:"archived_at"`
}

type skillsTestResponse struct {
	Skills []skillTestDTO `json:"skills"`
}

func latestRunNotes(t *testing.T, env *testEnv, issueID string) (string, string) {
	t.Helper()
	var knowledgeNote, skillsNote string
	if err := env.store.Pool.QueryRow(context.Background(), `
		SELECT knowledge_note, skills_note FROM runs
		WHERE issue_id = $1::uuid
		ORDER BY created_at DESC, id DESC
		LIMIT 1
	`, issueID).Scan(&knowledgeNote, &skillsNote); err != nil {
		t.Fatalf("latest run notes: %v", err)
	}
	return knowledgeNote, skillsNote
}

func TestSkillsBindingInjectionAndArchive(t *testing.T) {
	env := newTestEnv(t)
	owner := env.client()
	owner.register("skills-owner@example.com")
	workspace := owner.createWorkspace("Skills Lab", "skills-lab")
	member := env.client()
	memberMe := member.register("skills-member@example.com")
	addMember(t, env, workspace.ID, memberMe.User.ID, "member")
	agent := owner.createAgent(workspace.ID, "Skilled Bot")
	env.startWorker(instantRunner{})

	var skill skillTestDTO
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/skills", map[string]any{
		"name": "发布检查", "description": "发布前检查", "content": "发布前检查：必须确认蓝色模板。",
	}, owner.csrf, nil, http.StatusCreated, &skill)
	if skill.Name != "发布检查" {
		t.Fatalf("created skill = %+v", skill)
	}

	forbidden := member.do("POST", "/api/workspaces/"+workspace.ID+"/skills",
		map[string]any{"name": "no", "content": "no"}, member.csrf, nil, http.StatusForbidden, nil)
	if forbidden == nil || forbidden.Code != "forbidden" {
		t.Fatalf("member create skill = %+v", forbidden)
	}

	var bound skillsTestResponse
	owner.do("PUT", "/api/workspaces/"+workspace.ID+"/agents/"+agent.ID+"/skills",
		map[string]any{"skill_ids": []string{skill.ID}}, owner.csrf, nil, http.StatusOK, &bound)
	if len(bound.Skills) != 1 || bound.Skills[0].ID != skill.ID {
		t.Fatalf("bound skills = %+v", bound.Skills)
	}

	issue := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "使用技能",
		Turns: []createTurnRequest{{HolderKind: "agent", HolderID: agent.ID, Title: "执行"}},
	}, nil)
	_, skillsNote := latestRunNotes(t, env, issue.Issue.ID)
	if !strings.HasPrefix(skillsNote, "## 可用技能") ||
		!strings.Contains(skillsNote, "发布前检查") ||
		!strings.Contains(skillsNote, "蓝色模板") {
		t.Fatalf("skills note = %q", skillsNote)
	}
	owner.waitForTurn(workspace.ID, issue.Issue.ID, issue.Turns[0].ID, "review")

	owner.do("PATCH", "/api/workspaces/"+workspace.ID+"/skills/"+skill.ID, map[string]any{
		"name": "发布检查", "description": "更新", "content": "更新后的技能：先跑冒烟测试。",
	}, owner.csrf, nil, http.StatusOK, nil)
	second := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "使用更新技能",
		Turns: []createTurnRequest{{HolderKind: "agent", HolderID: agent.ID, Title: "执行"}},
	}, nil)
	_, updatedNote := latestRunNotes(t, env, second.Issue.ID)
	if !strings.Contains(updatedNote, "先跑冒烟测试") {
		t.Fatalf("updated skills note = %q", updatedNote)
	}
	owner.waitForTurn(workspace.ID, second.Issue.ID, second.Turns[0].ID, "review")

	owner.do("DELETE", "/api/workspaces/"+workspace.ID+"/skills/"+skill.ID,
		nil, owner.csrf, nil, http.StatusOK, nil)
	var empty skillsTestResponse
	owner.do("GET", "/api/workspaces/"+workspace.ID+"/agents/"+agent.ID+"/skills",
		nil, "", nil, http.StatusOK, &empty)
	if len(empty.Skills) != 0 {
		t.Fatalf("bindings after archive = %+v", empty.Skills)
	}
	third := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "归档后运行",
		Turns: []createTurnRequest{{HolderKind: "agent", HolderID: agent.ID, Title: "执行"}},
	}, nil)
	_, archivedNote := latestRunNotes(t, env, third.Issue.ID)
	if archivedNote != "" {
		t.Fatalf("archived skill note = %q", archivedNote)
	}
	owner.waitForTurn(workspace.ID, third.Issue.ID, third.Turns[0].ID, "review")
}

func TestSkillsSharePromptBudgetWithKnowledge(t *testing.T) {
	env := newTestEnv(t)
	owner := env.client()
	owner.register("skills-budget@example.com")
	workspace := owner.createWorkspace("Skills Budget", "skills-budget-lab")
	agent := owner.createAgent(workspace.ID, "Budget Bot")
	env.startWorker(instantRunner{})

	owner.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge", map[string]any{
		"title": "预算记忆", "body": "预算记忆：所有发布必须使用蓝色模板。",
	}, owner.csrf, nil, http.StatusCreated, nil)

	var huge strings.Builder
	for huge.Len() < 12000 {
		huge.WriteString("技能正文：检查发布清单并确认回滚步骤。\n\n")
	}
	var skill skillTestDTO
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/skills", map[string]any{
		"name": "超长技能", "content": huge.String(),
	}, owner.csrf, nil, http.StatusCreated, &skill)
	owner.do("PUT", "/api/workspaces/"+workspace.ID+"/agents/"+agent.ID+"/skills",
		map[string]any{"skill_ids": []string{skill.ID}}, owner.csrf, nil, http.StatusOK, nil)

	issue := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "预算记忆发布",
		Turns: []createTurnRequest{{HolderKind: "agent", HolderID: agent.ID, Title: "执行"}},
	}, nil)
	knowledgeNote, skillsNote := latestRunNotes(t, env, issue.Issue.ID)
	total := utf8.RuneCountInString(knowledgeNote) + utf8.RuneCountInString(skillsNote)
	if total > 4000 {
		t.Fatalf("combined prompt budget = %d", total)
	}
	if skillsNote == "" {
		t.Fatalf("skills note should use the budget first")
	}
	owner.waitForTurn(workspace.ID, issue.Issue.ID, issue.Turns[0].ID, "review")
}
