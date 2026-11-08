package httpapi

import (
	"net/http"
	"testing"
)

func TestAgentAdapterAvailabilityGate(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("adapter@example.com")
	workspace := client.createWorkspace("Adapter Lab", "adapter-lab")
	runtime := client.createRuntime(workspace.ID, "本机")

	var agent agentDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/agents",
		createAgentRequest{Name: "Codex Runner", RuntimeID: runtime.Runtime.ID, AdapterID: "codex"},
		client.csrf, nil, http.StatusCreated, &agent)
	if agent.AdapterID != "codex" {
		t.Fatalf("adapter_id = %q, want codex", agent.AdapterID)
	}

	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "适配器路线",
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: agent.ID, Title: "执行"},
		},
	}, nil)
	if issue.Turns[0].WaitingReason == nil || *issue.Turns[0].WaitingReason != "runtime_offline" {
		t.Fatalf("initial waiting reason = %v", issue.Turns[0].WaitingReason)
	}

	var first daemonHeartbeatResponse
	client.daemonJSON("POST", "/api/daemon/heartbeat", runtime.Token, map[string]any{
		"version": "test-adapter", "capabilities": map[string]bool{},
		"adapters": []string{"claude"},
	}, http.StatusOK, &first)
	if first.Reactivated != 0 {
		t.Fatalf("reactivated = %d, want 0 without codex", first.Reactivated)
	}
	stalled := client.getIssue(workspace.ID, issue.Issue.ID)
	if stalled.Turns[0].WaitingReason == nil || *stalled.Turns[0].WaitingReason != "adapter_unavailable" {
		t.Fatalf("waiting reason = %v, want adapter_unavailable", stalled.Turns[0].WaitingReason)
	}
	if stalled.LatestRun != nil {
		t.Fatalf("adapter-unavailable turn must not create a run: %+v", stalled.LatestRun)
	}

	var workspaceAdapters workspaceAdaptersResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/adapters",
		nil, "", nil, http.StatusOK, &workspaceAdapters)
	if len(workspaceAdapters.Adapters) != 1 || workspaceAdapters.Adapters[0].ID != "claude" {
		t.Fatalf("workspace adapters = %+v", workspaceAdapters.Adapters)
	}

	var detail runtimeDetailDTO
	client.do("GET", "/api/workspaces/"+workspace.ID+"/runtimes/"+runtime.Runtime.ID,
		nil, "", nil, http.StatusOK, &detail)
	if detail.Legacy || len(detail.AdapterStatus) != len(adapterCatalog) {
		t.Fatalf("runtime detail = %+v", detail)
	}
	var codexStatus *runtimeAdapterDTO
	for index := range detail.AdapterStatus {
		if detail.AdapterStatus[index].ID == "codex" {
			codexStatus = &detail.AdapterStatus[index]
		}
	}
	if codexStatus == nil || codexStatus.Available {
		t.Fatalf("codex status = %+v", codexStatus)
	}

	var second daemonHeartbeatResponse
	client.daemonJSON("POST", "/api/daemon/heartbeat", runtime.Token, map[string]any{
		"version": "test-adapter", "capabilities": map[string]bool{},
		"adapters": []string{"claude", "codex"},
	}, http.StatusOK, &second)
	if second.Reactivated != 1 {
		t.Fatalf("reactivated = %d, want 1 with codex", second.Reactivated)
	}
	claim := client.claimRun(runtime.Token)
	if claim.Agent.AdapterID != "codex" {
		t.Fatalf("claim adapter_id = %q, want codex", claim.Agent.AdapterID)
	}
}
