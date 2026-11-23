package httpapi

import (
	"net/http"
	"testing"
)

// TestHandoffContractRelayInjection 回归守护两件事：
//  1. 任务详情接口能读出 v2 交接契约（防 LatestHandoffsForIssue 之类的
//     scan 列数与 SELECT 列数不匹配导致详情 500）；
//  2. 验收后下一棒 daemon claim 的 previous_handoff 携带契约与产出运行 id。
func TestHandoffContractRelayInjection(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("contract@example.com")
	workspace := client.createWorkspace("Contract Lab", "contract-lab")
	runtime := client.createRuntime(workspace.ID, "本机")
	agentA := client.createBoundAgent(workspace.ID, "订单助手", runtime.Runtime.ID)
	agentB := client.createBoundAgent(workspace.ID, "库存助手", runtime.Runtime.ID)

	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "契约接力",
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: agentA.ID, Title: "做订单"},
			{HolderKind: "agent", HolderID: agentB.ID, Title: "做库存"},
		},
	}, nil)
	client.heartbeatRuntime(runtime.Token, "contract-test")
	claim := client.claimRun(runtime.Token)

	client.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/complete", runtime.Token,
		map[string]any{
			"lease_id": claim.LeaseID,
			"result": map[string]any{
				"delivered":  "订单模块完成",
				"summary":    "订单模型与接口已完成",
				"next_brief": "库存基于 docs/ORDER.md 继续",
				"status":     "done",
				"confidence": "high",
				"artifacts": []map[string]any{
					{"path": "docs/ORDER.md", "kind": "doc", "description": "订单模型说明", "verified": true},
				},
				"checks": []map[string]any{
					{"name": "go test ./...", "status": "pass", "evidence": "ok 0.4s"},
				},
			},
		}, http.StatusOK, nil)

	// 详情必须能读出契约（scan 列数守卫）。
	detail := client.getIssue(workspace.ID, issue.Issue.ID)
	if detail.Turns[0].State != "review" {
		t.Fatalf("turn 1 state = %s, want review", detail.Turns[0].State)
	}
	if detail.Turns[0].Handoff == nil || detail.Turns[0].Handoff.Contract == nil {
		t.Fatalf("turn 1 handoff contract missing: %+v", detail.Turns[0].Handoff)
	}
	contract := detail.Turns[0].Handoff.Contract
	if contract.Status != "done" || contract.Confidence != "high" {
		t.Fatalf("contract status/confidence = %q/%q", contract.Status, contract.Confidence)
	}
	if len(contract.Artifacts) != 1 || contract.Artifacts[0].Path != "docs/ORDER.md" {
		t.Fatalf("contract artifacts = %+v", contract.Artifacts)
	}
	if len(contract.Checks) != 1 || contract.Checks[0].Status != "pass" {
		t.Fatalf("contract checks = %+v", contract.Checks)
	}

	// 验收后下一棒 claim 必须携带契约与上一棒运行 id。
	client.approve(workspace.ID, issue.Issue.ID, detail.Turns[0].ID)
	client.heartbeatRuntime(runtime.Token, "contract-test")
	claim2 := client.claimRun(runtime.Token)
	if claim2.RunID == claim.RunID {
		t.Fatal("second claim returned the completed run")
	}
	previous := claim2.PreviousHandoff
	if previous == nil {
		t.Fatal("turn 2 claim missing previous_handoff")
	}
	if previous.Contract == nil {
		t.Fatalf("previous handoff missing contract: %+v", previous)
	}
	if len(previous.Contract.Artifacts) != 1 ||
		previous.Contract.Artifacts[0].Path != "docs/ORDER.md" {
		t.Fatalf("relayed artifacts = %+v", previous.Contract.Artifacts)
	}
	if previous.RunID == "" {
		t.Fatal("previous handoff missing run_id (artifact injection anchor)")
	}
	if previous.NextBrief != "库存基于 docs/ORDER.md 继续" {
		t.Fatalf("relayed next_brief = %q", previous.NextBrief)
	}

	// 清理：取消第二棒的运行，避免测试间悬挂。
	client.daemonJSON("POST", "/api/daemon/runs/"+claim2.RunID+"/fail", runtime.Token,
		map[string]any{
			"lease_id": claim2.LeaseID, "error_code": "cancelled",
			"error_message": "测试收尾", "outcome": "cancelled",
		}, http.StatusOK, nil)
}

// TestHandoffContractPromoteProcessFile 回归守护「过程文件 → 交付物」的人工提升：
//  1. 模型把脚本误报进交付物时，服务端归一化自动降级到 process_files 并打 reclassified；
//  2. promote-artifact 把它移回 artifacts 并清除 reclassified 标记；
//  3. 已不存在的过程文件返回 404，已验收的交接返回 409。
func TestHandoffContractPromoteProcessFile(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("promote@example.com")
	workspace := client.createWorkspace("Promote Lab", "promote-lab")
	runtime := client.createRuntime(workspace.ID, "本机")
	agent := client.createBoundAgent(workspace.ID, "采集助手", runtime.Runtime.ID)

	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "交付物分级",
		Turns: []createTurnRequest{
			{HolderKind: "agent", HolderID: agent.ID, Title: "采集"},
		},
	}, nil)
	client.heartbeatRuntime(runtime.Token, "contract-test")
	claim := client.claimRun(runtime.Token)

	client.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/complete", runtime.Token,
		map[string]any{
			"lease_id": claim.LeaseID,
			"result": map[string]any{
				"delivered": "采集完成",
				"summary":   "结论见报告",
				"artifacts": []map[string]any{
					{"path": "out/report.md", "kind": "doc", "description": "最终报告", "verified": true},
					{"path": "scripts/collect.py", "kind": "script", "description": "采集脚本", "verified": true},
				},
			},
		}, http.StatusOK, nil)

	detail := client.getIssue(workspace.ID, issue.Issue.ID)
	if detail.Turns[0].State != "review" {
		t.Fatalf("turn state = %s, want review", detail.Turns[0].State)
	}
	if detail.Turns[0].Handoff == nil || detail.Turns[0].Handoff.Contract == nil {
		t.Fatalf("handoff contract missing: %+v", detail.Turns[0].Handoff)
	}
	contract := detail.Turns[0].Handoff.Contract
	if len(contract.Artifacts) != 1 || contract.Artifacts[0].Path != "out/report.md" {
		t.Fatalf("artifacts = %+v, want only out/report.md", contract.Artifacts)
	}
	if len(contract.ProcessFiles) != 1 ||
		contract.ProcessFiles[0].Path != "scripts/collect.py" ||
		!contract.ProcessFiles[0].Reclassified {
		t.Fatalf("process_files = %+v, want reclassified scripts/collect.py", contract.ProcessFiles)
	}

	turnID := detail.Turns[0].ID
	promotePath := "/api/workspaces/" + workspace.ID + "/issues/" + issue.Issue.ID +
		"/turns/" + turnID + "/promote-artifact"

	var promoted issueDetailDTO
	client.do("POST", promotePath, map[string]any{"path": "scripts/collect.py"},
		client.csrf, nil, http.StatusOK, &promoted)
	promotedContract := promoted.Turns[0].Handoff.Contract
	if len(promotedContract.ProcessFiles) != 0 {
		t.Fatalf("process_files after promote = %+v, want empty", promotedContract.ProcessFiles)
	}
	if len(promotedContract.Artifacts) != 2 {
		t.Fatalf("artifacts after promote = %+v, want 2 entries", promotedContract.Artifacts)
	}
	found := false
	for _, artifact := range promotedContract.Artifacts {
		if artifact.Path == "scripts/collect.py" {
			found = true
			if artifact.Reclassified {
				t.Fatal("promoted artifact still marked reclassified")
			}
			if !artifact.Verified {
				t.Fatal("promoted artifact lost daemon verification result")
			}
		}
	}
	if !found {
		t.Fatalf("promoted artifact missing from artifacts: %+v", promotedContract.Artifacts)
	}

	// 已提升过的路径不在过程文件里 → 404。
	client.do("POST", promotePath, map[string]any{"path": "scripts/collect.py"},
		client.csrf, nil, http.StatusNotFound, nil)

	// 验收后交接定稿 → 409。
	client.approve(workspace.ID, issue.Issue.ID, turnID)
	client.do("POST", promotePath, map[string]any{"path": "out/report.md"},
		client.csrf, nil, http.StatusConflict, nil)
}
