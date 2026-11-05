package httpapi

import (
	"net/http"
	"testing"
)

func TestDaemonHeartbeatRecordsSandbox(t *testing.T) {
	env := newTestEnv(t)
	owner := env.client()
	owner.register("sandbox-owner@example.com")
	workspace := owner.createWorkspace("Sandbox Lab", "sandbox-lab")
	runtime := owner.createRuntime(workspace.ID, "沙箱机器")
	agent := owner.createBoundAgent(workspace.ID, "沙箱智能体", runtime.Runtime.ID)
	owner.createIssue(workspace.ID, createIssueRequest{
		Title: "沙箱运行",
		Turns: []createTurnRequest{{HolderKind: "agent", HolderID: agent.ID, Title: "执行"}},
	}, nil)
	owner.heartbeatRuntime(runtime.Token, "test")
	claim := owner.claimRun(runtime.Token)

	owner.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/heartbeat", runtime.Token,
		map[string]any{
			"lease_id":     claim.LeaseID,
			"sandbox_kind": "container",
			"sandbox_ref":  "hotpotato/agent@sha256:abc",
		}, http.StatusOK, nil)

	var runs runsResponse
	owner.do("GET", "/api/workspaces/"+workspace.ID+"/issues/"+claim.Issue.ID+"/runs",
		nil, "", nil, http.StatusOK, &runs)
	if len(runs.Runs) != 1 || runs.Runs[0].SandboxKind != "container" ||
		runs.Runs[0].SandboxRef != "hotpotato/agent@sha256:abc" {
		t.Fatalf("run sandbox = %+v", runs.Runs)
	}
}
