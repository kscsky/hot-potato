package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestRuntimeTokenRotationAndClaimWhitelist(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	me := client.register("rotate@example.com")
	workspace := client.createWorkspace("Rotate Lab", "rotate-lab")
	runtime := client.createRuntime(workspace.ID, "本机")
	if runtime.Runtime.TokenPrefix == "" {
		t.Fatal("runtime token prefix is empty")
	}
	if runtime.Runtime.TokenPrefix == runtime.Token {
		t.Fatal("token prefix must not be the full token")
	}
	client.heartbeatRuntime(runtime.Token, "test")

	var rotated createRuntimeResponse
	client.do("POST",
		"/api/workspaces/"+workspace.ID+"/runtimes/"+runtime.Runtime.ID+"/rotate",
		nil, client.csrf, nil, http.StatusOK, &rotated)
	if rotated.Token == "" || rotated.Token == runtime.Token {
		t.Fatalf("rotated token = %q", rotated.Token)
	}

	old := client.daemonJSON("POST", "/api/daemon/heartbeat", runtime.Token,
		map[string]any{"version": "test"}, http.StatusUnauthorized, nil)
	if old == nil || old.Code != "invalid_runtime_token" {
		t.Fatalf("old token after rotation = %+v", old)
	}
	client.heartbeatRuntime(rotated.Token, "test")

	var list runtimesResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/runtimes", nil, "", nil, http.StatusOK, &list)
	body, _ := json.Marshal(list)
	serialized := string(body)
	if strings.Contains(serialized, runtime.Token) || strings.Contains(serialized, rotated.Token) {
		t.Fatalf("runtime list leaked a token: %s", serialized)
	}
	if !strings.Contains(serialized, "token_prefix") {
		t.Fatalf("runtime list missing token_prefix: %s", serialized)
	}

	agent := client.createBoundAgent(workspace.ID, "Mash", runtime.Runtime.ID)
	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "Claim whitelist",
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: agent.ID, Title: "执行"},
		},
	}, nil)
	client.heartbeatRuntime(rotated.Token, "test2")
	var rawClaim map[string]any
	client.daemonJSON("GET", "/api/daemon/runs/claim?wait=2s", rotated.Token,
		nil, http.StatusOK, &rawClaim)
	if rawClaim["run_id"] == "" {
		t.Fatalf("empty claim: %+v", rawClaim)
	}
	for _, forbidden := range []string{"command", "args", "env", "environment", "cli_path"} {
		if _, ok := rawClaim[forbidden]; ok {
			t.Fatalf("claim leaked %q: %+v", forbidden, rawClaim)
		}
	}

	client.do("POST",
		"/api/workspaces/"+workspace.ID+"/runtimes/"+runtime.Runtime.ID+"/revoke",
		nil, client.csrf, nil, http.StatusOK, nil)
	revoked := client.daemonJSON("POST", "/api/daemon/heartbeat", rotated.Token,
		map[string]any{"version": "test"}, http.StatusUnauthorized, nil)
	if revoked == nil || revoked.Code != "invalid_runtime_token" {
		t.Fatalf("revoked token = %+v", revoked)
	}
	missing := client.do("POST",
		"/api/workspaces/"+workspace.ID+"/runtimes/"+runtime.Runtime.ID+"/rotate",
		nil, client.csrf, nil, http.StatusNotFound, nil)
	if missing == nil || missing.Code != "runtime_not_found" {
		t.Fatalf("rotate revoked runtime = %+v", missing)
	}
	_ = issue
	_ = me
}
