package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

func TestAgentParamsPatch(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("agent-params@example.com")
	workspace := client.createWorkspace("Params Lab", "params-lab")
	agent := client.createAgent(workspace.ID, "Mash")

	if !agent.MentionEnabled || agent.Model != "" || agent.TurnTimeoutMinutes != 0 || agent.MaxConcurrency != 0 {
		t.Fatalf("default agent fields = %+v", agent)
	}

	path := "/api/workspaces/" + workspace.ID + "/agents/" + agent.ID
	var updated agentDTO
	client.do("PATCH", path, map[string]any{
		"model":                "claude-sonnet-4-5",
		"turn_timeout_minutes": 60,
		"mention_enabled":      false,
		"max_concurrency":      3,
	}, client.csrf, nil, http.StatusOK, &updated)
	if updated.Model != "claude-sonnet-4-5" || updated.TurnTimeoutMinutes != 60 || updated.MentionEnabled || updated.MaxConcurrency != 3 {
		t.Fatalf("patched agent = %+v", updated)
	}

	var fetched agentDTO
	client.do("GET", path, nil, "", nil, http.StatusOK, &fetched)
	if fetched.Model != "claude-sonnet-4-5" || fetched.TurnTimeoutMinutes != 60 || fetched.MentionEnabled || fetched.MaxConcurrency != 3 {
		t.Fatalf("fetched agent = %+v", fetched)
	}

	resp := client.do("PATCH", path, map[string]any{
		"turn_timeout_minutes": 241,
	}, client.csrf, nil, http.StatusBadRequest, nil)
	if resp.Code == "" {
		t.Fatalf("timeout 241 should fail validation")
	}

	resp = client.do("PATCH", path, map[string]any{
		"max_concurrency": 11,
	}, client.csrf, nil, http.StatusBadRequest, nil)
	if resp.Code == "" {
		t.Fatalf("max_concurrency 11 should fail validation")
	}

	resp = client.do("PATCH", path, map[string]any{
		"model": strings.Repeat("x", 121),
	}, client.csrf, nil, http.StatusBadRequest, nil)
	if resp.Code == "" {
		t.Fatalf("model >120 chars should fail validation")
	}
}

func TestAgentDefaultHolder(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("agent-default@example.com")
	workspace := client.createWorkspace("Default Lab", "default-lab")
	agent := client.createAgent(workspace.ID, "Mash")

	path := "/api/workspaces/" + workspace.ID + "/agents/" + agent.ID + "/default"
	var result struct {
		DefaultAgentID *string `json:"default_agent_id"`
	}
	client.do("POST", path, map[string]any{"default": true}, client.csrf, nil, http.StatusOK, &result)
	if result.DefaultAgentID == nil || *result.DefaultAgentID != agent.ID {
		t.Fatalf("default_agent_id = %v", result.DefaultAgentID)
	}

	var fetched workspaceDTO
	client.do("GET", "/api/workspaces/"+workspace.ID, nil, "", nil, http.StatusOK, &fetched)
	if fetched.DefaultAgentID == nil || *fetched.DefaultAgentID != agent.ID {
		t.Fatalf("workspace default_agent_id = %v", fetched.DefaultAgentID)
	}

	result.DefaultAgentID = nil
	client.do("POST", path, map[string]any{"default": false}, client.csrf, nil, http.StatusOK, &result)
	if result.DefaultAgentID != nil {
		t.Fatalf("cleared default_agent_id = %v", *result.DefaultAgentID)
	}
}

func TestAgentActivity(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("agent-activity@example.com")
	workspace := client.createWorkspace("Activity Lab", "activity-lab")
	agent := client.createAgent(workspace.ID, "Mash")

	var activity agentActivityResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/agents/"+agent.ID+"/activity",
		nil, "", nil, http.StatusOK, &activity)
	if len(activity.Runs) != 0 || activity.Succeeded != 0 || activity.Failed != 0 {
		t.Fatalf("activity = %+v", activity)
	}
}

func TestMentionDisabledAgentWarns(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	me := client.register("mention-off@example.com")
	workspace := client.createWorkspace("Mention Off Lab", "mention-off-lab")
	runtime := client.createRuntime(workspace.ID, "本机")
	agent := client.createBoundAgent(workspace.ID, "Mash", runtime.Runtime.ID)

	client.do("PATCH", "/api/workspaces/"+workspace.ID+"/agents/"+agent.ID,
		map[string]any{"mention_enabled": false}, client.csrf, nil, http.StatusOK, nil)

	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "mention 实验",
		Turns: []createTurnRequest{
			{HolderKind: "member", HolderID: me.User.ID, Title: "人工"},
		},
	}, nil)

	var comment commentDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/comments",
		map[string]any{"body": "@Mash 在吗"}, client.csrf, nil, http.StatusCreated, &comment)
	if len(comment.Invocations) != 0 {
		t.Fatalf("disabled agent should not be invoked: %+v", comment.Invocations)
	}
	if len(comment.MentionWarnings) != 1 || comment.MentionWarnings[0].Code != "mentions_disabled" {
		t.Fatalf("mention warnings = %+v", comment.MentionWarnings)
	}
}
