package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

func bearerRequest(
	t *testing.T, url, token string, out any, wantStatus int,
) *ErrorBody {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != wantStatus {
		t.Fatalf("GET %s status = %d, want %d, body = %s", url, res.StatusCode, wantStatus, raw)
	}
	var envelope testEnvelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatal(err)
	}
	if out != nil && envelope.Data != nil {
		if err := json.Unmarshal(envelope.Data, out); err != nil {
			t.Fatal(err)
		}
	}
	return envelope.Error
}

func postBearer(
	t *testing.T, url, token string, body any, wantStatus int,
) *ErrorBody {
	t.Helper()
	payload, _ := json.Marshal(body)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != wantStatus {
		t.Fatalf("POST %s status = %d, want %d, body = %s", url, res.StatusCode, wantStatus, raw)
	}
	var envelope testEnvelope
	_ = json.Unmarshal(raw, &envelope)
	return envelope.Error
}

func TestPersonalTokensScopesAndRevocation(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("pat@example.com")
	workspace := client.createWorkspace("PAT Lab", "pat-lab")

	var created createPersonalTokenResponse
	client.do("POST", "/api/me/tokens", map[string]any{
		"name": "只读 CLI", "scopes": []string{"workspace:read"}, "expires_in_days": 30,
	}, client.csrf, nil, http.StatusCreated, &created)
	if created.Token == "" || created.AccessToken.TokenPrefix == "" {
		t.Fatalf("token creation = %+v", created)
	}

	var list personalTokensResponse
	bearerRequest(t, client.base+"/api/me/tokens", created.Token, &list, http.StatusOK)
	if len(list.Tokens) != 1 || list.Tokens[0].Scopes[0] != "workspace:read" {
		t.Fatalf("token list = %+v", list.Tokens)
	}

	var issues issueListResponse
	bearerRequest(t, client.base+"/api/workspaces/"+workspace.ID+"/issues",
		created.Token, &issues, http.StatusOK)

	denied := postBearer(t, client.base+"/api/workspaces/"+workspace.ID+"/issues",
		created.Token, map[string]any{"title": "should fail"}, http.StatusForbidden)
	if denied == nil || denied.Code != "pat_scope_denied" {
		t.Fatalf("scope denial = %+v", denied)
	}

	client.do("DELETE", "/api/me/tokens/"+created.AccessToken.ID,
		nil, client.csrf, nil, http.StatusOK, nil)
	bearerRequest(t, client.base+"/api/workspaces/"+workspace.ID+"/issues",
		created.Token, nil, http.StatusUnauthorized)
}

func TestCLIDeviceAuthorizationAndChatInvocation(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	me := client.register("cli@example.com")
	workspace := client.createWorkspace("CLI Lab", "cli-lab")
	runtime := client.createRuntime(workspace.ID, "本机")
	agent := client.createBoundAgent(workspace.ID, "Mash", runtime.Runtime.ID)
	client.daemonJSON("POST", "/api/daemon/heartbeat", runtime.Token, map[string]any{
		"version": "test-cli", "capabilities": map[string]bool{},
		"adapters": []string{"claude"},
	}, http.StatusOK, nil)
	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "CLI 任务",
		Turns: []createTurnRequest{
			{HolderKind: "member", HolderID: me.User.ID, Title: "人工"},
		},
	}, nil)

	var device deviceAuthorizationDTO
	client.do("POST", "/api/cli/device", map[string]any{"client_name": "hp-test"},
		"", nil, http.StatusOK, &device)
	if device.UserCode == "" || device.DeviceCode == "" {
		t.Fatalf("device = %+v", device)
	}
	pending := client.do("POST", "/api/cli/token",
		map[string]any{"device_code": device.DeviceCode}, "", nil, http.StatusBadRequest, nil)
	if pending == nil || pending.Code != "authorization_pending" {
		t.Fatalf("pending = %+v", pending)
	}
	client.do("POST", "/api/cli/authorize", map[string]any{
		"user_code": device.UserCode, "workspace_id": workspace.ID,
	}, client.csrf, nil, http.StatusOK, nil)
	var token struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
	}
	client.do("POST", "/api/cli/token",
		map[string]any{"device_code": device.DeviceCode}, "", nil, http.StatusOK, &token)
	if token.AccessToken == "" || token.TokenType != "Bearer" {
		t.Fatalf("cli token = %+v", token)
	}
	bearerRequest(t, client.base+"/api/workspaces/"+workspace.ID+"/issues",
		token.AccessToken, nil, http.StatusOK)

	var session chatSessionDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/chats", map[string]any{
		"title": "状态讨论", "issue_id": issue.Issue.ID,
	}, client.csrf, nil, http.StatusCreated, &session)
	if session.IssueID == nil {
		t.Fatalf("chat session = %+v", session)
	}

	var posted createChatMessageResponse
	client.do("POST", "/api/workspaces/"+workspace.ID+"/chats/"+session.ID+"/messages",
		map[string]any{"body": "帮我看看路线", "agent_id": agent.ID},
		client.csrf, nil, http.StatusCreated, &posted)
	if posted.Invocation == nil || posted.Invocation.Status != "queued" {
		t.Fatalf("chat invocation = %+v", posted)
	}

	var claim daemonClaimResponse
	client.daemonJSON("GET", "/api/daemon/runs/claim?wait=1s", runtime.Token,
		nil, http.StatusOK, &claim)
	if claim.Mode != "invocation" || claim.InvocationID == nil {
		t.Fatalf("chat claim = %+v", claim)
	}
	client.daemonJSON("POST",
		"/api/daemon/invocations/"+*claim.InvocationID+"/complete", runtime.Token,
		map[string]any{
			"lease_id": claim.LeaseID,
			"result": map[string]any{
				"delivered": "路线当前正常。", "summary": "回复",
			},
		}, http.StatusOK, nil)

	var messages chatMessagesResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/chats/"+session.ID+"/messages",
		nil, "", nil, http.StatusOK, &messages)
	foundAgentReply := false
	for _, message := range messages.Messages {
		if message.AuthorKind == "agent" && message.Body == "路线当前正常。" {
			foundAgentReply = true
		}
	}
	if !foundAgentReply {
		t.Fatalf("chat messages = %+v", messages.Messages)
	}
}
