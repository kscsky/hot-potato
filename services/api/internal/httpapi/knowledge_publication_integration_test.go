package httpapi

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestKnowledgePublicationLifecycleAndConsumers(t *testing.T) {
	env := newTestEnv(t)
	owner := env.client()
	owner.register("knowledge-lifecycle-owner@example.com")
	workspace := owner.createWorkspace("Knowledge Lifecycle", "knowledge-lifecycle")
	agent := owner.createAgent(workspace.ID, "Knowledge Runner")
	if _, err := env.store.Pool.Exec(context.Background(), `
		UPDATE workspace_quotas SET max_active_runs = 20 WHERE workspace_id = $1::uuid
	`, workspace.ID); err != nil {
		t.Fatalf("raise test run quota: %v", err)
	}

	var draft knowledgeEntryDTO
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge", map[string]any{
		"title": "蓝晶发布规范", "body": "蓝晶发布会必须先核对回滚预案。",
		"kind": "release", "published": false,
	}, owner.csrf, nil, http.StatusCreated, &draft)
	if draft.PublishedAt != nil {
		t.Fatalf("manual draft was published: %+v", draft)
	}

	draftIssue := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "蓝晶发布", Turns: []createTurnRequest{{
			HolderKind: "agent", HolderID: agent.ID, Title: "执行",
		}},
	}, nil)
	if note := latestRunNote(t, env, draftIssue.Issue.ID); note != "" {
		t.Fatalf("draft entered a formal run: %q", note)
	}
	var beforePublish knowledgeResponse
	owner.do("GET", "/api/workspaces/"+workspace.ID+"/knowledge?query="+url.QueryEscape("蓝晶")+"&mode=keyword",
		nil, "", nil, http.StatusOK, &beforePublish)
	if len(beforePublish.Entries) != 0 {
		t.Fatalf("draft is searchable: %+v", beforePublish.Entries)
	}

	owner.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge/"+draft.ID+"/publish",
		nil, owner.csrf, nil, http.StatusOK, &draft)
	var afterPublish knowledgeResponse
	owner.do("GET", "/api/workspaces/"+workspace.ID+"/knowledge?query="+url.QueryEscape("蓝晶")+"&mode=keyword",
		nil, "", nil, http.StatusOK, &afterPublish)
	if len(afterPublish.Entries) != 1 || afterPublish.Entries[0].ID != draft.ID {
		t.Fatalf("published knowledge is not searchable: %+v", afterPublish.Entries)
	}

	publishedIssue := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "蓝晶发布", Turns: []createTurnRequest{{
			HolderKind: "agent", HolderID: agent.ID, Title: "执行",
		}},
	}, nil)
	if note := latestRunNote(t, env, publishedIssue.Issue.ID); !strings.Contains(note, "蓝晶发布规范") ||
		!strings.Contains(note, "回滚预案") {
		t.Fatalf("published knowledge missing from run: %q", note)
	}
	var runID string
	if err := env.store.Pool.QueryRow(context.Background(), `
		SELECT id::text FROM runs WHERE issue_id = $1::uuid
		ORDER BY created_at DESC, id DESC LIMIT 1
	`, publishedIssue.Issue.ID).Scan(&runID); err != nil {
		t.Fatalf("run id: %v", err)
	}
	var runCitations citationsResponse
	owner.do("GET", "/api/workspaces/"+workspace.ID+"/runs/"+runID+"/citations",
		nil, "", nil, http.StatusOK, &runCitations)
	if len(runCitations.Citations) != 1 || runCitations.Citations[0].EntryID != draft.ID {
		t.Fatalf("formal run citations = %+v", runCitations.Citations)
	}
	var entryCitations struct {
		Citations []knowledgeCitationDTO `json:"citations"`
	}
	owner.do("GET", "/api/workspaces/"+workspace.ID+"/knowledge/entries/"+draft.ID+"/citations",
		nil, "", nil, http.StatusOK, &entryCitations)
	if len(entryCitations.Citations) != 1 || entryCitations.Citations[0].RunID != runID {
		t.Fatalf("entry citation backreference = %+v", entryCitations.Citations)
	}

	owner.do("PATCH", "/api/workspaces/"+workspace.ID+"/knowledge/"+draft.ID, map[string]any{
		"title": "赤霞交接规范", "body": "赤霞交接必须附验收证据。", "kind": "convention",
	}, owner.csrf, nil, http.StatusOK, nil)
	updatedIssue := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "赤霞交接", Turns: []createTurnRequest{{
			HolderKind: "agent", HolderID: agent.ID, Title: "执行",
		}},
	}, nil)
	if note := latestRunNote(t, env, updatedIssue.Issue.ID); !strings.Contains(note, "赤霞交接规范") ||
		strings.Contains(note, "蓝晶发布规范") {
		t.Fatalf("edited knowledge was not refreshed: %q", note)
	}

	owner.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge/"+draft.ID+"/archive",
		nil, owner.csrf, nil, http.StatusOK, nil)
	archivedIssue := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "赤霞交接", Turns: []createTurnRequest{{
			HolderKind: "agent", HolderID: agent.ID, Title: "执行",
		}},
	}, nil)
	if note := latestRunNote(t, env, archivedIssue.Issue.ID); note != "" {
		t.Fatalf("archived knowledge entered a run: %q", note)
	}
	owner.do("GET", "/api/workspaces/"+workspace.ID+"/knowledge/entries/"+draft.ID+"/citations",
		nil, "", nil, http.StatusOK, &entryCitations)
	if len(entryCitations.Citations) != 2 {
		t.Fatalf("archive erased historical citations: %+v", entryCitations.Citations)
	}

	owner.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge", map[string]any{
		"title": "预检蓝莓手册", "body": "预检蓝莓任务必须保留人工验收记录。",
		"kind": "convention", "published": true,
	}, owner.csrf, nil, http.StatusCreated, nil)
	runtime := owner.createRuntime(workspace.ID, "Knowledge Runtime")
	boundAgent := owner.createBoundAgent(workspace.ID, "Preflight Runner", runtime.Runtime.ID)
	owner.heartbeatRuntime(runtime.Token, "knowledge-test")
	env.issues.MockEnabled = false
	preflightIssue := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "预检蓝莓任务", Turns: []createTurnRequest{{
			HolderKind: "agent", HolderID: boundAgent.ID, Title: "执行",
		}},
	}, nil)
	clarificationURL := "/api/workspaces/" + workspace.ID + "/issues/" + preflightIssue.Issue.ID + "/clarification"
	var session clarificationResponse
	owner.do("GET", clarificationURL+"?turn_id="+preflightIssue.Turns[0].ID,
		nil, "", nil, http.StatusOK, &session)
	if session.Clarification == nil || session.Clarification.Status != "checking" {
		t.Fatalf("preflight did not start: %+v", session.Clarification)
	}
	var claim daemonClaimResponse
	owner.daemonJSON("GET", "/api/daemon/runs/claim?wait=1s", runtime.Token,
		nil, http.StatusOK, &claim)
	if claim.Intent != "clarify" || claim.InvocationID == nil ||
		!strings.Contains(claim.KnowledgeNote, "预检蓝莓手册") ||
		!strings.Contains(claim.KnowledgeNote, "人工验收记录") {
		t.Fatalf("clarify claim knowledge = %q", claim.KnowledgeNote)
	}
	var storedNote string
	if err := env.store.Pool.QueryRow(context.Background(), `
		SELECT knowledge_note FROM agent_invocations WHERE id = $1::uuid
	`, *claim.InvocationID).Scan(&storedNote); err != nil {
		t.Fatalf("stored clarify note: %v", err)
	}
	if storedNote != claim.KnowledgeNote {
		t.Fatalf("stored and claimed notes differ: %q != %q", storedNote, claim.KnowledgeNote)
	}
	owner.daemonJSON("POST", "/api/daemon/invocations/"+*claim.InvocationID+"/complete",
		runtime.Token, map[string]any{
			"lease_id": claim.LeaseID,
			"result": map[string]any{"clarify": map[string]any{
				"status": "ready", "message": "需求清楚",
				"understanding": map[string]any{"task": "预检蓝莓任务", "decisions": []string{}, "plan": []string{}, "risks": []string{}},
				"assumptions":   []string{},
			}},
		}, http.StatusOK, nil)
}

func TestTaskDepositAlwaysStartsAsDraft(t *testing.T) {
	env := newTestEnv(t)
	owner := env.client()
	owner.register("knowledge-deposit-draft@example.com")
	workspace := owner.createWorkspace("Deposit Draft", "deposit-draft")
	member := env.client()
	memberMe := member.register("deposit-draft-member@example.com")
	addMember(t, env, workspace.ID, memberMe.User.ID, "member")
	issue := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "任务沉淀", Turns: []createTurnRequest{{
			HolderKind: "member", HolderID: memberMe.User.ID, Title: "执行",
		}},
	}, nil)
	var deposited knowledgeEntryDTO
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge/deposit", map[string]any{
		"issue_id": issue.Issue.ID, "title": "部署经验", "body": "部署后必须检查健康探针。",
	}, owner.csrf, nil, http.StatusCreated, &deposited)
	if deposited.PublishedAt != nil {
		t.Fatalf("task deposit bypassed review: %+v", deposited)
	}
	var status embeddingStatusDTO
	owner.do("GET", "/api/workspaces/"+workspace.ID+"/knowledge/index-status",
		nil, "", nil, http.StatusOK, &status)
	if status.Indexed != 0 || status.Pending != 0 || status.Failed != 0 {
		t.Fatalf("draft entered index counts: %+v", status)
	}
}
