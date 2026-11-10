package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"testing"
)

func (c *apiClient) createRuntime(workspaceID, name string) createRuntimeResponse {
	c.t.Helper()
	var created createRuntimeResponse
	c.do("POST", "/api/workspaces/"+workspaceID+"/runtimes",
		map[string]any{"name": name}, c.csrf, nil, http.StatusCreated, &created)
	return created
}

func (c *apiClient) createBoundAgent(workspaceID, name, runtimeID string) agentDTO {
	c.t.Helper()
	var agent agentDTO
	c.do("POST", "/api/workspaces/"+workspaceID+"/agents",
		createAgentRequest{Name: name, RuntimeID: runtimeID},
		c.csrf, nil, http.StatusCreated, &agent)
	return agent
}

func (c *apiClient) daemonJSON(
	method, path, token string,
	body any,
	wantStatus int,
	out any,
) *ErrorBody {
	c.t.Helper()
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			c.t.Fatal(err)
		}
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequest(method, c.base+path, reader)
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNoContent {
		if wantStatus != http.StatusNoContent {
			c.t.Fatalf("%s %s status = 204, want %d", method, path, wantStatus)
		}
		return nil
	}
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	var envelope testEnvelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		c.t.Fatalf("decode %s %s (%d): %s", method, path, res.StatusCode, raw)
	}
	if res.StatusCode != wantStatus {
		c.t.Fatalf("%s %s status = %d, want %d, body = %s",
			method, path, res.StatusCode, wantStatus, raw)
	}
	if envelope.Error != nil {
		return envelope.Error
	}
	if out != nil {
		if err := json.Unmarshal(envelope.Data, out); err != nil {
			c.t.Fatalf("decode data %s %s: %v (%s)", method, path, err, envelope.Data)
		}
	}
	return nil
}

func (c *apiClient) heartbeatRuntime(token, version string) daemonHeartbeatResponse {
	c.t.Helper()
	var response daemonHeartbeatResponse
	c.daemonJSON("POST", "/api/daemon/heartbeat", token,
		map[string]any{"version": version}, http.StatusOK, &response)
	return response
}

func (c *apiClient) claimRun(token string) daemonClaimResponse {
	c.t.Helper()
	var claim daemonClaimResponse
	c.daemonJSON("GET", "/api/daemon/runs/claim?wait=2s", token, nil, http.StatusOK, &claim)
	if claim.RunID == "" {
		c.t.Fatal("daemon claim returned no run")
	}
	return claim
}

func (c *apiClient) userRuns(workspaceID, issueID string) runsResponse {
	c.t.Helper()
	var response runsResponse
	c.do("GET", "/api/workspaces/"+workspaceID+"/issues/"+issueID+"/runs",
		nil, "", nil, http.StatusOK, &response)
	return response
}

func TestDefaultRuntimeAndStartTurnWithRuntime(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("runtime-picker@example.com")
	workspace := client.createWorkspace("Runtime Picker", "runtime-picker-lab")

	first := client.createRuntime(workspace.ID, "本机")
	if !first.Runtime.IsDefault {
		t.Fatal("first runtime should become the workspace default")
	}
	second := client.createRuntime(workspace.ID, "备用机")
	if second.Runtime.IsDefault {
		t.Fatal("second runtime must not steal the default")
	}

	var updated createRuntimeResponse
	client.do("POST", "/api/workspaces/"+workspace.ID+"/runtimes/"+second.Runtime.ID+"/default",
		map[string]any{}, client.csrf, nil, http.StatusOK, &updated)
	if !updated.Runtime.IsDefault {
		t.Fatal("set-default did not mark the runtime default")
	}
	var list runtimesResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/runtimes",
		nil, "", nil, http.StatusOK, &list)
	defaults := 0
	for _, runtime := range list.Runtimes {
		if runtime.IsDefault {
			defaults++
			if runtime.ID != second.Runtime.ID {
				t.Fatalf("default runtime = %s, want %s", runtime.ID, second.Runtime.ID)
			}
		}
	}
	if defaults != 1 {
		t.Fatalf("default runtime count = %d", defaults)
	}

	client.heartbeatRuntime(first.Token, "runtime-picker")
	agent := client.createBoundAgent(workspace.ID, "Runner", second.Runtime.ID)
	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "选择运行时",
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: agent.ID, Title: "执行"},
		},
	}, nil)
	if issue.Turns[0].WaitingReason == nil || *issue.Turns[0].WaitingReason != "runtime_offline" {
		t.Fatalf("waiting reason = %v, want runtime_offline", issue.Turns[0].WaitingReason)
	}
	if issue.LatestRun != nil {
		t.Fatalf("offline runtime must not create a run: %+v", issue.LatestRun)
	}

	var started issueDetailDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+
		"/turns/"+issue.Turns[0].ID+"/start",
		map[string]any{"runtime_id": first.Runtime.ID}, client.csrf, nil, http.StatusOK, &started)
	if started.Turns[0].State != "running" {
		t.Fatalf("turn state = %q, want running", started.Turns[0].State)
	}
	runs := client.userRuns(workspace.ID, issue.Issue.ID)
	if len(runs.Runs) != 1 || runs.Runs[0].RuntimeID == nil ||
		*runs.Runs[0].RuntimeID != first.Runtime.ID || runs.Runs[0].Status != "queued" {
		t.Fatalf("runs = %+v", runs.Runs)
	}

	claim := client.claimRun(first.Token)
	if claim.RunID != runs.Runs[0].ID {
		t.Fatalf("claimed run = %s, want %s", claim.RunID, runs.Runs[0].ID)
	}
}

func TestRuntimeAdapterVisibility(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("adapter-visibility@example.com")
	workspace := client.createWorkspace("Adapter Visibility", "adapter-visibility-lab")
	runtime := client.createRuntime(workspace.ID, "Adapter Host")
	client.daemonJSON("POST", "/api/daemon/heartbeat", runtime.Token, map[string]any{
		"version":          "adapter-host",
		"capabilities":     map[string]bool{},
		"adapters":         []string{"claude", "codex"},
		"adapter_versions": map[string]string{"claude": "2.1.4", "codex": "0.153.4"},
	}, http.StatusOK, nil)

	var list runtimesResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/runtimes",
		nil, "", nil, http.StatusOK, &list)
	if len(list.Runtimes) != 1 {
		t.Fatalf("runtimes = %+v", list.Runtimes)
	}
	got := list.Runtimes[0]
	if len(got.Adapters) != 2 || got.AdapterVersions["codex"] != "0.153.4" {
		t.Fatalf("adapter metadata = %+v", got)
	}

	var updated runtimeResponse
	client.do("PUT", "/api/workspaces/"+workspace.ID+"/runtimes/"+runtime.Runtime.ID+"/adapters",
		map[string]any{"disabled_adapters": []string{"codex"}},
		client.csrf, nil, http.StatusOK, &updated)
	if len(updated.Runtime.DisabledAdapters) != 1 || updated.Runtime.DisabledAdapters[0] != "codex" {
		t.Fatalf("disabled adapters = %+v", updated.Runtime.DisabledAdapters)
	}

	client.do("PUT", "/api/workspaces/"+workspace.ID+"/runtimes/"+runtime.Runtime.ID+"/adapters",
		map[string]any{"disabled_adapters": []string{"fake"}},
		client.csrf, nil, http.StatusBadRequest, nil)
}

func TestRuntimeDaemonProtocol(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	me := client.register("daemon@example.com")
	workspace := client.createWorkspace("Runtime Lab", "runtime-lab")
	runtime := client.createRuntime(workspace.ID, "本机")
	if runtime.Token == "" {
		t.Fatal("runtime token must be returned once")
	}
	agent := client.createBoundAgent(workspace.ID, "Mash", runtime.Runtime.ID)
	if agent.ExecutionMode != "runtime" || agent.RuntimeID == nil {
		t.Fatalf("agent binding = %s / %v", agent.ExecutionMode, agent.RuntimeID)
	}

	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "真实运行时路线",
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: agent.ID, Title: "执行第一棒"},
			{HolderKind: "member", HolderID: me.User.ID, Title: "人工审核"},
		},
	}, nil)
	if issue.Turns[0].State != "waiting" ||
		issue.Turns[0].WaitingReason == nil ||
		*issue.Turns[0].WaitingReason != "runtime_offline" {
		t.Fatalf("expected runtime_offline, got %s/%v", issue.Turns[0].State, issue.Turns[0].WaitingReason)
	}
	if issue.LatestRun != nil {
		t.Fatalf("offline runtime should not have a run yet: %+v", issue.LatestRun)
	}

	heartbeat := client.heartbeatRuntime(runtime.Token, "test-1")
	if heartbeat.Reactivated != 1 {
		t.Fatalf("reactivated = %d, want 1", heartbeat.Reactivated)
	}
	detail := client.getIssue(workspace.ID, issue.Issue.ID)
	if detail.Turns[0].State != "running" {
		t.Fatalf("turn state after heartbeat = %s", detail.Turns[0].State)
	}
	if detail.LatestRun == nil || detail.LatestRun.Status != "queued" {
		t.Fatalf("latest run after reactivation = %+v", detail.LatestRun)
	}

	claim := client.claimRun(runtime.Token)
	if claim.LeaseID == "" || claim.Issue.ID != issue.Issue.ID || !claim.HasNext {
		t.Fatalf("unexpected claim: %+v", claim)
	}

	secondRuntime := client.createRuntime(workspace.ID, "另一台机器")
	client.heartbeatRuntime(secondRuntime.Token, "test-2")
	client.daemonJSON("GET", "/api/daemon/runs/claim?wait=1s", secondRuntime.Token,
		nil, http.StatusNoContent, nil)

	stale := client.daemonJSON("POST",
		"/api/daemon/runs/"+claim.RunID+"/heartbeat", runtime.Token,
		map[string]any{"lease_id": "00000000-0000-4000-8000-000000000000"},
		http.StatusConflict, nil)
	if stale == nil || stale.Code != "stale_lease" {
		t.Fatalf("stale lease = %+v", stale)
	}

	eventsPayload := map[string]any{
		"lease_id": claim.LeaseID,
		"events": []map[string]any{
			{"seq": 1, "kind": "stdout", "content": "第一行日志"},
			{"seq": 2, "kind": "stderr", "content": "第二行日志"},
		},
	}
	var eventsResponse daemonEventsResponse
	client.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/events",
		runtime.Token, eventsPayload, http.StatusOK, &eventsResponse)
	if eventsResponse.Accepted != 2 {
		t.Fatalf("accepted = %d, want 2", eventsResponse.Accepted)
	}
	eventsPayload["events"] = []map[string]any{
		{"seq": 2, "kind": "stdout", "content": "重复行"},
		{"seq": 3, "kind": "status", "content": "完成"},
	}
	client.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/events",
		runtime.Token, eventsPayload, http.StatusOK, &eventsResponse)
	if eventsResponse.Accepted != 1 {
		t.Fatalf("duplicate batch accepted = %d, want 1", eventsResponse.Accepted)
	}

	var logs runEventsResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/runs/"+claim.RunID+"/events?after=0",
		nil, "", nil, http.StatusOK, &logs)
	if len(logs.Events) != 3 || logs.Events[0].Seq != 1 || logs.Events[2].Seq != 3 {
		t.Fatalf("event order = %+v", logs.Events)
	}

	complete := map[string]any{
		"lease_id": claim.LeaseID,
		"result": map[string]any{
			"delivered":         "真实 CLI 的交付",
			"summary":           "智能体填写了这一棒的摘要。",
			"next_brief":        "请人工复核后继续。",
			"open_questions":    []string{"是否需要补充图表？"},
			"input_tokens":      1200,
			"output_tokens":     300,
			"cache_read_tokens": 50,
			"cost_usd":          0.12,
			"tool_calls":        4,
		},
	}
	client.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/complete",
		runtime.Token, complete, http.StatusOK, nil)
	// repeated complete is idempotent
	client.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/complete",
		runtime.Token, complete, http.StatusOK, nil)
	var handoffs int
	if err := env.store.Pool.QueryRow(context.Background(), `
		SELECT count(*) FROM handoffs WHERE turn_id = $1::uuid
	`, issue.Turns[0].ID).Scan(&handoffs); err != nil {
		t.Fatal(err)
	}
	if handoffs != 1 {
		t.Fatalf("repeated complete produced %d handoffs, want 1", handoffs)
	}

	review := client.getIssue(workspace.ID, issue.Issue.ID)
	if review.Turns[0].State != "review" || review.Turns[0].Handoff == nil {
		t.Fatalf("expected review with handoff, got %s", review.Turns[0].State)
	}
	if review.LatestRun == nil || review.LatestRun.Status != "succeeded" {
		t.Fatalf("latest run = %+v", review.LatestRun)
	}
	runs := client.userRuns(workspace.ID, issue.Issue.ID)
	if len(runs.Runs) == 0 || runs.Runs[0].Status != "succeeded" {
		t.Fatalf("user runs = %+v", runs.Runs)
	}
	usageRun := runs.Runs[0]
	if usageRun.InputTokens != 1200 || usageRun.OutputTokens != 300 ||
		usageRun.CacheReadTokens != 50 || usageRun.CostUSD != 0.12 ||
		usageRun.ToolCalls != 4 {
		t.Fatalf("run usage = %+v", usageRun)
	}

	// Revocation is immediate for the daemon token.
	client.do("DELETE", "/api/workspaces/"+workspace.ID+"/runtimes/"+runtime.Runtime.ID,
		nil, client.csrf, nil, http.StatusOK, nil)
	revoked := client.daemonJSON("POST", "/api/daemon/heartbeat", runtime.Token,
		map[string]any{"version": "test-1"}, http.StatusUnauthorized, nil)
	if revoked == nil || revoked.Code != "invalid_runtime_token" {
		t.Fatalf("revoked heartbeat = %+v", revoked)
	}
}

func TestRuntimeOfflineAndLeaseRecovery(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	me := client.register("lease@example.com")
	workspace := client.createWorkspace("Lease Lab", "lease-lab")
	runtime := client.createRuntime(workspace.ID, "本机")
	agent := client.createBoundAgent(workspace.ID, "Mash", runtime.Runtime.ID)

	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "租约恢复路线",
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: agent.ID, Title: "执行"},
		},
	}, nil)
	client.heartbeatRuntime(runtime.Token, "test")
	claim := client.claimRun(runtime.Token)

	if _, err := env.store.Pool.Exec(context.Background(), `
		UPDATE runs SET lease_expires_at = now() - interval '1 minute' WHERE id = $1::uuid
	`, claim.RunID); err != nil {
		t.Fatal(err)
	}
	complete := map[string]any{
		"lease_id": claim.LeaseID,
		"result":   map[string]any{"delivered": "迟到的结果", "summary": "过期的完成请求", "next_brief": ""},
	}
	expired := client.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/complete",
		runtime.Token, complete, http.StatusConflict, nil)
	if expired == nil || expired.Code != "lease_expired" {
		t.Fatalf("expired complete = %+v", expired)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	env.execution.RecoverExpiredLeases(context.Background(), logger)
	detail := client.getIssue(workspace.ID, issue.Issue.ID)
	if detail.Turns[0].State != "running" {
		t.Fatalf("turn after lease recovery = %s", detail.Turns[0].State)
	}
	if detail.LatestRun == nil || detail.LatestRun.Status != "queued" ||
		detail.LatestRun.Attempt != 2 {
		t.Fatalf("retry run = %+v", detail.LatestRun)
	}
	if _, err := env.store.Pool.Exec(context.Background(), `
		UPDATE runs SET available_at = now() WHERE turn_id = $1::uuid AND status = 'queued'
	`, issue.Turns[0].ID); err != nil {
		t.Fatal(err)
	}
	secondClaim := client.claimRun(runtime.Token)
	if secondClaim.Attempt != 2 {
		t.Fatalf("second claim attempt = %d", secondClaim.Attempt)
	}
	fail := map[string]any{
		"lease_id":      secondClaim.LeaseID,
		"error_code":    "adapter_error",
		"error_message": "CLI 失败",
	}
	client.daemonJSON("POST", "/api/daemon/runs/"+secondClaim.RunID+"/fail",
		runtime.Token, fail, http.StatusOK, nil)
	waiting := client.getIssue(workspace.ID, issue.Issue.ID)
	if waiting.Turns[0].State != "waiting" ||
		waiting.Turns[0].WaitingReason == nil ||
		*waiting.Turns[0].WaitingReason != "agent_failed" {
		t.Fatalf("expected agent_failed, got %s/%v", waiting.Turns[0].State, waiting.Turns[0].WaitingReason)
	}

	// A runtime that stops heartbeating releases its running turn.
	offlineRuntime := client.createRuntime(workspace.ID, "离线机器")
	offlineAgent := client.createBoundAgent(workspace.ID, "Fry", offlineRuntime.Runtime.ID)
	offlineIssue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "离线等待路线",
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: offlineAgent.ID, Title: "执行"},
		},
	}, nil)
	client.heartbeatRuntime(offlineRuntime.Token, "test")
	offlineClaim := client.claimRun(offlineRuntime.Token)
	if _, err := env.store.Pool.Exec(context.Background(), `
		UPDATE runtimes SET last_seen_at = now() - interval '2 minutes' WHERE id = $1::uuid
	`, offlineRuntime.Runtime.ID); err != nil {
		t.Fatal(err)
	}
	env.execution.MarkStaleRuntimesOffline(context.Background(), logger)
	offlineDetail := client.getIssue(workspace.ID, offlineIssue.Issue.ID)
	if offlineDetail.Turns[0].State != "waiting" ||
		offlineDetail.Turns[0].WaitingReason == nil ||
		*offlineDetail.Turns[0].WaitingReason != "runtime_offline" {
		t.Fatalf("expected runtime_offline, got %s/%v",
			offlineDetail.Turns[0].State, offlineDetail.Turns[0].WaitingReason)
	}
	if offlineDetail.LatestRun == nil || offlineDetail.LatestRun.Status != "cancelled" {
		t.Fatalf("offline run = %+v", offlineDetail.LatestRun)
	}
	_ = offlineClaim

	// Reconnecting reacts and claims a fresh run.
	client.heartbeatRuntime(offlineRuntime.Token, "test")
	reconnected := client.getIssue(workspace.ID, offlineIssue.Issue.ID)
	if reconnected.Turns[0].State != "running" {
		t.Fatalf("turn after reconnect = %s", reconnected.Turns[0].State)
	}
	freshClaim := client.claimRun(offlineRuntime.Token)
	client.daemonJSON("POST", "/api/daemon/runs/"+freshClaim.RunID+"/complete", offlineRuntime.Token,
		map[string]any{
			"lease_id": freshClaim.LeaseID,
			"result": map[string]any{
				"delivered": "恢复后的结果", "summary": "机器恢复后完成了任务。", "next_brief": "",
			},
		}, http.StatusOK, nil)
	done := client.getIssue(workspace.ID, offlineIssue.Issue.ID)
	if done.Turns[0].State != "review" {
		t.Fatalf("turn after reconnect complete = %s", done.Turns[0].State)
	}
	_ = me
}

func TestRuntimeCancellation(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("cancel@example.com")
	workspace := client.createWorkspace("Cancel Lab", "cancel-lab")
	runtime := client.createRuntime(workspace.ID, "本机")
	agent := client.createBoundAgent(workspace.ID, "Mash", runtime.Runtime.ID)
	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "取消运行",
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: agent.ID, Title: "执行"},
		},
	}, nil)
	client.heartbeatRuntime(runtime.Token, "test")
	claim := client.claimRun(runtime.Token)

	var cancelled runDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/runs/"+claim.RunID+"/cancel",
		nil, client.csrf, nil, http.StatusOK, &cancelled)
	if cancelled.Status != "running" || cancelled.CancelRequestedAt == nil {
		t.Fatalf("cancel run = %+v", cancelled)
	}

	var heartbeat daemonRunHeartbeatResponse
	client.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/heartbeat",
		runtime.Token, map[string]any{"lease_id": claim.LeaseID},
		http.StatusOK, &heartbeat)
	if !heartbeat.CancelRequested {
		t.Fatal("daemon heartbeat should observe cancel_requested")
	}

	client.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/fail",
		runtime.Token, map[string]any{
			"lease_id": claim.LeaseID, "error_code": "cancelled",
			"error_message": "用户取消了这次运行。",
		}, http.StatusOK, nil)
	detail := client.getIssue(workspace.ID, issue.Issue.ID)
	if detail.Turns[0].State != "waiting" ||
		detail.Turns[0].WaitingReason == nil ||
		*detail.Turns[0].WaitingReason != "agent_failed" {
		t.Fatalf("expected agent_failed after cancel, got %s/%v",
			detail.Turns[0].State, detail.Turns[0].WaitingReason)
	}
	secondCancel := client.do("POST", "/api/workspaces/"+workspace.ID+"/runs/"+claim.RunID+"/cancel",
		nil, client.csrf, nil, http.StatusConflict, nil)
	if secondCancel == nil || secondCancel.Code != "run_state_changed" {
		t.Fatalf("second cancel = %+v", secondCancel)
	}
}

func TestDaemonRunContextIncludesLatestComments(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	me := client.register("run-context@example.com")
	workspace := client.createWorkspace("Run Context", "run-context-lab")
	runtime := client.createRuntime(workspace.ID, "Context Host")
	client.heartbeatRuntime(runtime.Token, "context-1")
	agent := client.createBoundAgent(workspace.ID, "Context Runner", runtime.Runtime.ID)
	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title:       "带评论的运行上下文",
		Description: "运行期间新增评论应出现在转换上下文里。",
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: agent.ID, Title: "执行"},
			{HolderKind: "member", HolderID: me.User.ID, Title: "审核"},
		},
	}, nil)
	claim := client.claimRun(runtime.Token)

	var comment struct {
		ID   string `json:"id"`
		Body string `json:"body"`
	}
	client.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/comments",
		map[string]any{"body": "按评论里说的，先补登录测试。"},
		client.csrf, nil, http.StatusCreated, &comment)

	var contextView daemonRunContextResponse
	client.daemonJSON("GET", "/api/daemon/runs/"+claim.RunID+"/context?lease_id="+
		claim.LeaseID, runtime.Token, nil, http.StatusOK, &contextView)
	if contextView.Issue.Title != "带评论的运行上下文" ||
		contextView.Turn.Title != "执行" {
		t.Fatalf("context = %+v", contextView)
	}
	if len(contextView.Comments) != 1 ||
		contextView.Comments[0].Body != "按评论里说的，先补登录测试。" ||
		contextView.Comments[0].Author == "" {
		t.Fatalf("comments = %+v", contextView.Comments)
	}

	errBody := client.daemonJSON("GET", "/api/daemon/runs/"+claim.RunID+
		"/context?lease_id=00000000-0000-0000-0000-000000000000",
		runtime.Token, nil, http.StatusConflict, nil)
	if errBody == nil || errBody.Code != "stale_lease" {
		t.Fatalf("wrong lease = %+v", errBody)
	}
}
