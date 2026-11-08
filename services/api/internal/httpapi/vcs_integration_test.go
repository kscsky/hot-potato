package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"hotpotato/api/internal/config"
	"hotpotato/api/internal/service"
)

func TestGitHubImportAndPullRequestFlow(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repositories/123":
			writeJSON(w, http.StatusOK, map[string]any{
				"id": 123, "full_name": "acme/demo",
				"clone_url":      "https://github.com/acme/demo.git",
				"default_branch": "main", "private": false,
			})
		case r.Method == http.MethodPost && r.URL.Path == "/repos/acme/demo/pulls":
			writeJSON(w, http.StatusOK, map[string]any{
				"id": 999, "number": 42,
				"html_url": "https://github.com/acme/demo/pull/42",
				"title":    "发布任务", "state": "open",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer fake.Close()

	env := newTestEnvWithConfig(t, func(cfg *config.Config) {
		cfg.GitHubClientID = "client"
		cfg.GitHubClientSecret = "secret"
		cfg.GitHubWebhookSecret = "hook-secret"
		cfg.GitHubAPIBase = fake.URL
		cfg.GitHubOAuthBase = fake.URL
	})
	client := env.client()
	me := client.register("vcs@example.com")
	workspace := client.createWorkspace("VCS Lab", "vcs-lab")

	box := service.NewSecretBox([]byte(strings.Repeat("s", 32)))
	encrypted, err := box.Encrypt("fake-token")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.store.UpsertVCSConnection(
		context.Background(), env.store.Pool, workspace.ID, "github",
		"octocat", encrypted, []string{"repo"}, me.User.ID,
	); err != nil {
		t.Fatal(err)
	}

	var repos repositoriesResponse
	client.do("POST", "/api/workspaces/"+workspace.ID+"/vcs/github/repositories/import",
		map[string]any{"external_ids": []string{"123"}},
		client.csrf, nil, http.StatusOK, &repos)
	if len(repos.Repositories) != 1 {
		t.Fatalf("imported repositories = %+v", repos.Repositories)
	}
	repository := repos.Repositories[0]

	runtime := client.createRuntime(workspace.ID, "本机")
	agent := client.createBoundAgent(workspace.ID, "Mash", runtime.Runtime.ID)
	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title:        "发布任务",
		RepositoryID: repository.ID,
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: agent.ID, Title: "执行"},
		},
	}, nil)
	client.daemonJSON("POST", "/api/daemon/heartbeat", runtime.Token, map[string]any{
		"version": "test-vcs",
		"capabilities": map[string]bool{
			"git": true, "worktree": true, "repository": true,
		},
		"adapters": []string{"claude"},
	}, http.StatusOK, nil)
	claim := client.claimRun(runtime.Token)
	client.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/complete", runtime.Token,
		map[string]any{
			"lease_id": claim.LeaseID,
			"result": map[string]any{
				"delivered":           "完成",
				"summary":             "完成发布",
				"next_brief":          "",
				"repository_branch":   "hotpotato/release",
				"repository_baseline": "base-sha",
				"repository_head":     "head-sha",
			},
		}, http.StatusOK, nil)

	var pr pullRequestDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/pull-requests",
		nil, client.csrf, nil, http.StatusCreated, &pr)
	if pr.Number != 42 || pr.URL == "" || pr.State != "open" {
		t.Fatalf("pull request = %+v", pr)
	}

	webhook, _ := json.Marshal(map[string]any{
		"action": "closed", "number": 42,
		"pull_request": map[string]any{
			"id": 999, "html_url": pr.URL, "title": "发布任务",
			"state": "closed", "merged": true,
			"head": map[string]any{"ref": "hotpotato/release"},
			"base": map[string]any{"ref": "main"},
		},
		"repository": map[string]any{"id": 123},
	})
	mac := hmac.New(sha256.New, []byte("hook-secret"))
	mac.Write(webhook)
	postSigned(t, client.base+"/api/vcs/github/webhook", map[string]string{
		"X-GitHub-Event":      "pull_request",
		"X-Hub-Signature-256": "sha256=" + hex.EncodeToString(mac.Sum(nil)),
	}, webhook, http.StatusOK, nil)

	var updated pullRequestDTO
	client.do("GET", "/api/workspaces/"+workspace.ID+"/pull-requests/"+pr.ID,
		nil, "", nil, http.StatusOK, &updated)
	if updated.State != "merged" {
		t.Fatalf("webhook pull request = %+v", updated)
	}
}
