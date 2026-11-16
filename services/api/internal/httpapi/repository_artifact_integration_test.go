package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
)

func (c *apiClient) createRepository(workspaceID string, payload map[string]any) repositoryDTO {
	c.t.Helper()
	var repository repositoryDTO
	c.do("POST", "/api/workspaces/"+workspaceID+"/repositories",
		payload, c.csrf, nil, http.StatusCreated, &repository)
	return repository
}

func (c *apiClient) heartbeatCapabilities(token string, capabilities map[string]bool) {
	c.t.Helper()
	c.daemonJSON("POST", "/api/daemon/heartbeat", token, map[string]any{
		"version": "test-repo", "capabilities": capabilities,
	}, http.StatusOK, nil)
}

// upload sends a multipart request and returns the envelope data bytes.
func (c *apiClient) upload(
	path, csrf, bearer string,
	fields map[string]string,
	filename string,
	data []byte,
	wantStatus int,
) (testEnvelope, []byte) {
	c.t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			c.t.Fatal(err)
		}
	}
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		c.t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		c.t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		c.t.Fatal(err)
	}
	req, err := http.NewRequest("POST", c.base+path, &body)
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatalf("POST %s: %v", path, err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	if res.StatusCode != wantStatus {
		c.t.Fatalf("POST %s status = %d, want %d, body = %s", path, res.StatusCode, wantStatus, raw)
	}
	var envelope testEnvelope
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &envelope); err != nil {
			c.t.Fatalf("POST %s decode: %v (%s)", path, err, raw)
		}
	}
	return envelope, raw
}

func (c *apiClient) download(path string, wantStatus int) []byte {
	c.t.Helper()
	res, err := c.http.Get(c.base + path)
	if err != nil {
		c.t.Fatalf("GET %s: %v", path, err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	if res.StatusCode != wantStatus {
		c.t.Fatalf("GET %s status = %d, want %d, body = %s", path, res.StatusCode, wantStatus, raw)
	}
	return raw
}

func issueBranchFor(issueID string) string {
	clean := strings.ReplaceAll(issueID, "-", "")
	if len(clean) > 12 {
		clean = clean[:12]
	}
	return "hotpotato/" + clean
}

func TestRepositoryLifecycleAndIssueBinding(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	me := client.register("repo@example.com")
	workspace := client.createWorkspace("Repo Lab", "repo-lab")

	repository := client.createRepository(workspace.ID, map[string]any{
		"name": "hot-potato", "provider": "local",
		"remote_url":     "https://example.com/hot-potato.git",
		"default_branch": "main", "execution_mode": "worktree",
	})
	if repository.DefaultBranch != "main" || repository.ExecutionMode != "worktree" {
		t.Fatalf("repository defaults = %+v", repository)
	}
	if repository.ArchivedAt != nil {
		t.Fatalf("new repository must not be archived: %+v", repository)
	}

	conflict := client.do("POST", "/api/workspaces/"+workspace.ID+"/repositories",
		map[string]any{"name": "hot-potato", "provider": "local"},
		client.csrf, nil, http.StatusConflict, nil)
	if conflict == nil || conflict.Code != "repository_exists" {
		t.Fatalf("duplicate repository = %+v", conflict)
	}
	invalid := client.do("POST", "/api/workspaces/"+workspace.ID+"/repositories",
		map[string]any{"name": "bad", "provider": "svn"},
		client.csrf, nil, http.StatusBadRequest, nil)
	if invalid == nil || invalid.Fields["provider"] == "" {
		t.Fatalf("invalid provider = %+v", invalid)
	}

	var list repositoriesResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/repositories",
		nil, "", nil, http.StatusOK, &list)
	if len(list.Repositories) != 1 || list.Repositories[0].ID != repository.ID {
		t.Fatalf("repository list = %+v", list.Repositories)
	}

	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title:        "绑定仓库",
		RepositoryID: repository.ID,
		Turns:        []createTurnRequest{{HolderKind: "member", HolderID: me.User.ID, Title: "人工"}},
	}, nil)
	if issue.Issue.RepositoryID == nil || *issue.Issue.RepositoryID != repository.ID {
		t.Fatalf("issue repository = %v", issue.Issue.RepositoryID)
	}
	wantBranch := issueBranchFor(issue.Issue.ID)
	if issue.Issue.RepositoryBranch != wantBranch {
		t.Fatalf("branch = %q, want %q", issue.Issue.RepositoryBranch, wantBranch)
	}

	var patched issueDetailDTO
	client.do("PATCH", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID,
		map[string]any{"repository_id": ""}, client.csrf, nil, http.StatusOK, &patched)
	if patched.Issue.RepositoryID != nil || patched.Issue.RepositoryBranch != "" {
		t.Fatalf("unbound issue = %+v", patched.Issue)
	}

	agent := client.createAgent(workspace.ID, "Repo Agent")
	playbook := client.do("POST", "/api/workspaces/"+workspace.ID+"/playbooks",
		map[string]any{
			"name":          "仓库路线",
			"repository_id": repository.ID,
			"steps": []map[string]any{{
				"title": "起草", "assignee_kind": "agent", "assignee_id": agent.ID,
			}},
		}, client.csrf, nil, http.StatusCreated, nil)
	if playbook != nil {
		t.Fatalf("create playbook error = %+v", playbook)
	}
	var playbooks playbooksResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/playbooks",
		nil, "", nil, http.StatusOK, &playbooks)
	if len(playbooks.Playbooks) != 1 ||
		playbooks.Playbooks[0].RepositoryID == nil ||
		*playbooks.Playbooks[0].RepositoryID != repository.ID {
		t.Fatalf("playbook repository = %+v", playbooks.Playbooks)
	}

	var dispatched issueDetailDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/playbooks/"+playbooks.Playbooks[0].ID+"/dispatch",
		map[string]any{"title": "从模板派发"}, client.csrf, nil, http.StatusCreated, &dispatched)
	if dispatched.Issue.RepositoryID == nil || *dispatched.Issue.RepositoryID != repository.ID {
		t.Fatalf("dispatched repository = %v", dispatched.Issue.RepositoryID)
	}
	if dispatched.Issue.RepositoryBranch != issueBranchFor(dispatched.Issue.ID) {
		t.Fatalf("dispatched branch = %q", dispatched.Issue.RepositoryBranch)
	}

	if err := client.do("DELETE", "/api/workspaces/"+workspace.ID+"/repositories/"+repository.ID,
		nil, client.csrf, nil, http.StatusOK, nil); err != nil {
		t.Fatalf("archive repository: %+v", err)
	}
	var after repositoriesResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/repositories",
		nil, "", nil, http.StatusOK, &after)
	if len(after.Repositories) != 0 {
		t.Fatalf("archived repository still listed: %+v", after.Repositories)
	}
}

func TestRunArtifactsAttachmentsAndCapabilities(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("artifact@example.com")
	workspace := client.createWorkspace("Artifact Lab", "artifact-lab")
	runtime := client.createRuntime(workspace.ID, "产物机器")
	agent := client.createBoundAgent(workspace.ID, "Artifact Agent", runtime.Runtime.ID)
	client.heartbeatCapabilities(runtime.Token, map[string]bool{"git": true, "worktree": true})

	repository := client.createRepository(workspace.ID, map[string]any{
		"name": "artifacts", "provider": "local", "execution_mode": "worktree",
	})
	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title:        "产物与附件",
		RepositoryID: repository.ID,
		Turns:        []createTurnRequest{{HolderKind: "agent", HolderID: agent.ID, Title: "执行"}},
	}, nil)

	claim := client.claimRun(runtime.Token)
	if claim.Repository == nil || claim.Repository.ID != repository.ID ||
		claim.Repository.Mode != "worktree" ||
		claim.Repository.Branch != issue.Issue.RepositoryBranch {
		t.Fatalf("claim repository = %+v", claim.Repository)
	}

	diff := []byte("diff --git a/a.txt b/a.txt\n" +
		"index 111..222 100644\n" +
		"--- a/a.txt\n" +
		"+++ b/a.txt\n" +
		"@@ -0,0 +1 @@\n" +
		"+hello\n")
	envelope, raw := client.upload(
		"/api/daemon/runs/"+claim.RunID+"/artifacts", "", runtime.Token,
		map[string]string{"lease_id": claim.LeaseID, "kind": "diff", "name": "issue.diff"},
		"issue.diff", diff, http.StatusCreated,
	)
	if bytes.Contains(raw, []byte("storage_key")) {
		t.Fatalf("artifact response leaked storage key: %s", raw)
	}
	var artifact artifactDTO
	if err := json.Unmarshal(envelope.Data, &artifact); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(diff)
	if artifact.SHA256 != hex.EncodeToString(sum[:]) || artifact.SizeBytes != int64(len(diff)) {
		t.Fatalf("artifact digest = %+v", artifact)
	}
	if artifact.Kind != "diff" || artifact.IssueID != issue.Issue.ID {
		t.Fatalf("artifact = %+v", artifact)
	}

	wrongLease, _ := client.upload(
		"/api/daemon/runs/"+claim.RunID+"/artifacts", "", runtime.Token,
		map[string]string{"lease_id": "00000000-0000-4000-8000-000000000000", "kind": "diff"},
		"issue.diff", diff, http.StatusConflict,
	)
	if wrongLease.Error == nil || wrongLease.Error.Code != "stale_lease" {
		t.Fatalf("wrong lease = %+v", wrongLease.Error)
	}

	oversized := bytes.Repeat([]byte("x"), 5<<20+1)
	tooBig, _ := client.upload(
		"/api/daemon/runs/"+claim.RunID+"/artifacts", "", runtime.Token,
		map[string]string{"lease_id": claim.LeaseID, "kind": "diff"},
		"huge.diff", oversized, http.StatusBadRequest,
	)
	if tooBig.Error == nil || tooBig.Error.Fields["file"] == "" {
		t.Fatalf("oversized diff = %+v", tooBig.Error)
	}

	var artifacts artifactsResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/artifacts",
		nil, "", nil, http.StatusOK, &artifacts)
	if len(artifacts.Artifacts) != 1 || artifacts.Artifacts[0].ID != artifact.ID {
		t.Fatalf("artifacts = %+v", artifacts.Artifacts)
	}
	downloaded := client.download(
		"/api/workspaces/"+workspace.ID+"/artifacts/"+artifact.ID+"/download", http.StatusOK,
	)
	if !bytes.Equal(downloaded, diff) {
		t.Fatalf("downloaded diff = %q", downloaded)
	}
	var rendered artifactDiffDTO
	client.do("GET", "/api/workspaces/"+workspace.ID+"/artifacts/"+artifact.ID+"/diff",
		nil, "", nil, http.StatusOK, &rendered)
	if rendered.Truncated || len(rendered.Lines) != 6 {
		t.Fatalf("rendered diff = %+v", rendered)
	}
	if rendered.Lines[4].Kind != "hunk" || rendered.Lines[5].Kind != "add" ||
		rendered.Lines[5].Text != "hello" ||
		rendered.Lines[5].NewLine == nil || *rendered.Lines[5].NewLine != 1 {
		t.Fatalf("rendered lines = %+v", rendered.Lines)
	}

	attachmentData := []byte("notes for reviewers\n")
	attachmentEnvelope, attachmentRaw := client.upload(
		"/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/attachments",
		client.csrf, "", nil, "notes.txt", attachmentData, http.StatusCreated,
	)
	if bytes.Contains(attachmentRaw, []byte("storage_key")) {
		t.Fatalf("attachment response leaked storage key: %s", attachmentRaw)
	}
	var attachment attachmentDTO
	if err := json.Unmarshal(attachmentEnvelope.Data, &attachment); err != nil {
		t.Fatal(err)
	}
	if attachment.Name != "notes.txt" || attachment.SizeBytes != int64(len(attachmentData)) {
		t.Fatalf("attachment = %+v", attachment)
	}

	badComment, _ := client.upload(
		"/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/attachments",
		client.csrf, "",
		map[string]string{"comment_id": "00000000-0000-4000-8000-000000000000"},
		"notes.txt", attachmentData, http.StatusBadRequest,
	)
	if badComment.Error == nil || badComment.Error.Fields["comment_id"] == "" {
		t.Fatalf("foreign comment = %+v", badComment.Error)
	}

	var attachments attachmentsResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/attachments",
		nil, "", nil, http.StatusOK, &attachments)
	if len(attachments.Attachments) != 1 {
		t.Fatalf("attachments = %+v", attachments.Attachments)
	}
	attachmentBytes := client.download(
		"/api/workspaces/"+workspace.ID+"/attachments/"+attachment.ID+"/download", http.StatusOK,
	)
	if !bytes.Equal(attachmentBytes, attachmentData) {
		t.Fatalf("downloaded attachment = %q", attachmentBytes)
	}

	other := env.client()
	other.register("other@example.com")
	otherWorkspace := other.createWorkspace("Other Lab", "other-lab")
	other.download("/api/workspaces/"+otherWorkspace.ID+"/artifacts/"+artifact.ID+"/download",
		http.StatusNotFound)
	other.download("/api/workspaces/"+otherWorkspace.ID+"/attachments/"+attachment.ID+"/download",
		http.StatusNotFound)
}

func TestDirectRepositoryBusyQueuesNextRun(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("busy@example.com")
	workspace := client.createWorkspace("Busy Lab", "busy-lab")
	runtime := client.createRuntime(workspace.ID, "直接模式机器")
	agent := client.createBoundAgent(workspace.ID, "Busy Agent", runtime.Runtime.ID)
	client.heartbeatCapabilities(runtime.Token, map[string]bool{"git": true})

	repository := client.createRepository(workspace.ID, map[string]any{
		"name": "direct", "provider": "local", "execution_mode": "direct",
	})
	first := client.createIssue(workspace.ID, createIssueRequest{
		Title:        "第一个直接运行",
		RepositoryID: repository.ID,
		Turns:        []createTurnRequest{{HolderKind: "agent", HolderID: agent.ID, Title: "执行"}},
	}, nil)
	second := client.createIssue(workspace.ID, createIssueRequest{
		Title:        "第二个直接运行",
		RepositoryID: repository.ID,
		Turns:        []createTurnRequest{{HolderKind: "agent", HolderID: agent.ID, Title: "执行"}},
	}, nil)

	claimFirst := client.claimRun(runtime.Token)
	if claimFirst.Issue.ID != first.Issue.ID {
		t.Fatalf("first claim issue = %s, want %s", claimFirst.Issue.ID, first.Issue.ID)
	}
	claimSecond := client.claimRun(runtime.Token)
	if claimSecond.Issue.ID != second.Issue.ID {
		t.Fatalf("second claim issue = %s, want %s", claimSecond.Issue.ID, second.Issue.ID)
	}
	client.daemonJSON("POST", "/api/daemon/runs/"+claimSecond.RunID+"/fail", runtime.Token,
		map[string]any{
			"lease_id": claimSecond.LeaseID, "error_code": "repository_busy",
			"error_message": "busy", "outcome": "failed",
		}, http.StatusOK, nil)

	detail := client.getIssue(workspace.ID, second.Issue.ID)
	if detail.Turns[0].State != "waiting" || detail.Turns[0].WaitingReason == nil ||
		*detail.Turns[0].WaitingReason != "repository_busy" {
		t.Fatalf("busy turn = %s/%v", detail.Turns[0].State, detail.Turns[0].WaitingReason)
	}

	client.daemonJSON("POST", "/api/daemon/runs/"+claimFirst.RunID+"/complete", runtime.Token,
		map[string]any{"lease_id": claimFirst.LeaseID, "result": map[string]any{"summary": "完成"}},
		http.StatusOK, nil)

	claimRetry := client.claimRun(runtime.Token)
	if claimRetry.Issue.ID != second.Issue.ID || claimRetry.RunID == claimSecond.RunID {
		t.Fatalf("retry claim = %+v", claimRetry)
	}
}

func TestRepositoryCapabilityGate(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("gate@example.com")
	workspace := client.createWorkspace("Gate Lab", "gate-lab")
	runtime := client.createRuntime(workspace.ID, "旧版机器")
	agent := client.createBoundAgent(workspace.ID, "Gate Agent", runtime.Runtime.ID)
	repository := client.createRepository(workspace.ID, map[string]any{
		"name": "gated", "provider": "local", "execution_mode": "worktree",
	})
	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title:        "能力门禁",
		RepositoryID: repository.ID,
		Turns:        []createTurnRequest{{HolderKind: "agent", HolderID: agent.ID, Title: "执行"}},
	}, nil)

	client.heartbeatRuntime(runtime.Token, "old-daemon")
	client.daemonJSON("GET", "/api/daemon/runs/claim?wait=1s", runtime.Token,
		nil, http.StatusNoContent, nil)

	detail := client.getIssue(workspace.ID, issue.Issue.ID)
	if detail.Turns[0].State != "waiting" || detail.Turns[0].WaitingReason == nil ||
		*detail.Turns[0].WaitingReason != "repository_unsupported" {
		t.Fatalf("turn after gate = %s/%v", detail.Turns[0].State, detail.Turns[0].WaitingReason)
	}
	if detail.LatestRun == nil || detail.LatestRun.ErrorCode == nil ||
		*detail.LatestRun.ErrorCode != "repository_unsupported" {
		t.Fatalf("run after gate = %+v", detail.LatestRun)
	}

	direct := client.createRepository(workspace.ID, map[string]any{
		"name": "direct", "provider": "local", "execution_mode": "direct",
	})
	client.createIssue(workspace.ID, createIssueRequest{
		Title:        "直接模式",
		RepositoryID: direct.ID,
		Turns:        []createTurnRequest{{HolderKind: "agent", HolderID: agent.ID, Title: "执行"}},
	}, nil)
	client.heartbeatCapabilities(runtime.Token, map[string]bool{"git": true})
	claim := client.claimRun(runtime.Token)
	if claim.Repository == nil || claim.Repository.Mode != "direct" {
		t.Fatalf("direct claim = %+v", claim.Repository)
	}
}

func TestWorkdirRepositoryKind(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("workdir@example.com")
	workspace := client.createWorkspace("Workdir Lab", "workdir-lab")
	runtime := client.createRuntime(workspace.ID, "工作目录机")
	agent := client.createBoundAgent(workspace.ID, "Workdir Agent", runtime.Runtime.ID)

	// 登记工作目录：kind=workdir 时 execution_mode 强制归位 direct。
	workdir := client.createRepository(workspace.ID, map[string]any{
		"name": "notes", "provider": "local", "kind": "workdir",
		"execution_mode": "worktree",
	})
	if workdir.Kind != "workdir" || workdir.ExecutionMode != "direct" {
		t.Fatalf("workdir repository = %+v", workdir)
	}

	// 非法 kind 被拒绝。
	client.do("POST", "/api/workspaces/"+workspace.ID+"/repositories",
		map[string]any{"name": "bad", "provider": "local", "kind": "svn"},
		client.csrf, nil, http.StatusBadRequest, nil)

	// daemon 显式同步类型变更：git 降级为 workdir 时 execution_mode 顺带归位 direct。
	gitRepo := client.createRepository(workspace.ID, map[string]any{
		"name": "code", "provider": "local", "execution_mode": "worktree",
	})
	client.daemonJSON("POST", "/api/daemon/repositories/"+gitRepo.ID+"/kind", runtime.Token,
		map[string]any{"kind": "workdir"}, http.StatusOK, nil)
	var changed repositoryDTO
	client.do("GET", "/api/workspaces/"+workspace.ID+"/repositories/"+gitRepo.ID,
		nil, "", nil, http.StatusOK, &changed)
	if changed.Kind != "workdir" || changed.ExecutionMode != "direct" {
		t.Fatalf("after kind change = %+v", changed)
	}
	// 非 daemon 凭据不能改类型；daemon 也不能传非法 kind。
	client.do("POST", "/api/daemon/repositories/"+gitRepo.ID+"/kind",
		map[string]any{"kind": "git"}, client.csrf, nil, http.StatusUnauthorized, nil)
	client.daemonJSON("POST", "/api/daemon/repositories/"+gitRepo.ID+"/kind", runtime.Token,
		map[string]any{"kind": "svn"}, http.StatusBadRequest, nil)

	// 工作目录不参与 git/worktree 能力门禁：旧 daemon 无能力声明也能直接接单。
	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title:        "工作目录任务",
		RepositoryID: workdir.ID,
		Turns:        []createTurnRequest{{HolderKind: "agent", HolderID: agent.ID, Title: "执行"}},
	}, nil)
	client.heartbeatRuntime(runtime.Token, "old-daemon")
	claim := client.claimRun(runtime.Token)
	if claim.Issue.ID != issue.Issue.ID {
		t.Fatalf("workdir claim issue = %s, want %s", claim.Issue.ID, issue.Issue.ID)
	}
	if claim.Repository == nil || claim.Repository.Kind != "workdir" ||
		claim.Repository.Mode != "direct" {
		t.Fatalf("workdir claim repository = %+v", claim.Repository)
	}
}
