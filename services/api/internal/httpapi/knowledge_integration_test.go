package httpapi

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"
)

type knowledgeEntryTestDTO struct {
	ID            string  `json:"id"`
	Title         string  `json:"title"`
	Body          string  `json:"body"`
	SourceKind    string  `json:"source_kind"`
	SourceIssueID *string `json:"source_issue_id"`
	ArchivedAt    *string `json:"archived_at"`
}

type knowledgeListTestDTO struct {
	Entries []knowledgeEntryTestDTO `json:"entries"`
}

type citationTestDTO struct {
	EntryID string `json:"entry_id"`
	Label   string `json:"label"`
	Title   string `json:"title"`
	Cited   bool   `json:"cited"`
}

type citationsTestDTO struct {
	Citations []citationTestDTO `json:"citations"`
}

func latestRunNote(t *testing.T, env *testEnv, issueID string) string {
	t.Helper()
	var note string
	if err := env.store.Pool.QueryRow(context.Background(), `
		SELECT knowledge_note FROM runs
		WHERE issue_id = $1::uuid
		ORDER BY created_at DESC, id DESC
		LIMIT 1
	`, issueID).Scan(&note); err != nil {
		t.Fatalf("latest run note: %v", err)
	}
	return note
}

func TestKnowledgeCRUDDepositAndArchive(t *testing.T) {
	env := newTestEnv(t)
	owner := env.client()
	owner.register("knowledge-owner@example.com")
	workspace := owner.createWorkspace("Knowledge Lab", "knowledge-lab")
	member := env.client()
	memberMe := member.register("knowledge-member@example.com")
	addMember(t, env, workspace.ID, memberMe.User.ID, "member")

	var entry knowledgeEntryTestDTO
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge",
		map[string]any{
			"title": "发布规范",
			"body":  "所有发布必须使用蓝色模板，并在发布前复核数据口径。",
		}, owner.csrf, nil, http.StatusCreated, &entry)
	if entry.SourceKind != "manual" || entry.Title != "发布规范" {
		t.Fatalf("created entry = %+v", entry)
	}

	var searched knowledgeListTestDTO
	owner.do("GET", "/api/workspaces/"+workspace.ID+"/knowledge?query="+url.QueryEscape("蓝色模板"),
		nil, "", nil, http.StatusOK, &searched)
	if len(searched.Entries) != 1 || searched.Entries[0].ID != entry.ID {
		t.Fatalf("search entries = %+v", searched.Entries)
	}

	duplicate := owner.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge",
		map[string]any{
			"title": "重复",
			"body":  "所有发布必须使用蓝色模板，并在发布前复核数据口径。",
		}, owner.csrf, nil, http.StatusConflict, nil)
	if duplicate == nil || duplicate.Code != "knowledge_exists" {
		t.Fatalf("duplicate = %+v", duplicate)
	}

	forbidden := member.do("PATCH", "/api/workspaces/"+workspace.ID+"/knowledge/"+entry.ID,
		map[string]any{"title": "改标题", "body": "不该成功"},
		member.csrf, nil, http.StatusForbidden, nil)
	if forbidden == nil || forbidden.Code != "forbidden" {
		t.Fatalf("member update = %+v", forbidden)
	}

	var updated knowledgeEntryTestDTO
	owner.do("PATCH", "/api/workspaces/"+workspace.ID+"/knowledge/"+entry.ID,
		map[string]any{
			"title": "发布规范 v2",
			"body":  "所有发布必须使用蓝色模板，并附上回滚步骤。",
		}, owner.csrf, nil, http.StatusOK, &updated)
	if updated.Title != "发布规范 v2" {
		t.Fatalf("updated entry = %+v", updated)
	}

	issue := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "沉淀任务",
		Turns: []createTurnRequest{{HolderKind: "member", HolderID: memberMe.User.ID, Title: "执行"}},
	}, nil)

	var deposit knowledgeEntryTestDTO
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge/deposit",
		map[string]any{
			"issue_id": issue.Issue.ID,
			"title":    "沉淀结论",
			"body":     "发布流程已经跑通。Authorization: Bearer abcdef123456",
		}, owner.csrf, nil, http.StatusCreated, &deposit)
	if deposit.SourceKind != "issue" || deposit.SourceIssueID == nil ||
		*deposit.SourceIssueID != issue.Issue.ID {
		t.Fatalf("deposit = %+v", deposit)
	}
	if strings.Contains(deposit.Body, "abcdef123456") {
		t.Fatalf("deposit leaked a secret: %s", deposit.Body)
	}
	duplicateDeposit := owner.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge/deposit",
		map[string]any{
			"issue_id": issue.Issue.ID, "title": "再沉淀", "body": deposit.Body,
		}, owner.csrf, nil, http.StatusConflict, nil)
	if duplicateDeposit == nil || duplicateDeposit.Code != "knowledge_exists" {
		t.Fatalf("duplicate deposit = %+v", duplicateDeposit)
	}

	owner.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge/"+entry.ID+"/archive",
		nil, owner.csrf, nil, http.StatusOK, nil)
	var afterArchive knowledgeListTestDTO
	owner.do("GET", "/api/workspaces/"+workspace.ID+"/knowledge?query="+url.QueryEscape("回滚步骤"),
		nil, "", nil, http.StatusOK, &afterArchive)
	if len(afterArchive.Entries) != 0 {
		t.Fatalf("archived entry still searchable: %+v", afterArchive.Entries)
	}
	var archived knowledgeEntryTestDTO
	owner.do("GET", "/api/workspaces/"+workspace.ID+"/knowledge/"+entry.ID,
		nil, "", nil, http.StatusOK, &archived)
	if archived.ArchivedAt == nil {
		t.Fatalf("archived entry = %+v", archived)
	}
}

func TestKnowledgeInjectionAcrossEnqueuePaths(t *testing.T) {
	env := newTestEnv(t)
	owner := env.client()
	owner.register("inject-owner@example.com")
	workspace := owner.createWorkspace("Inject Lab", "inject-lab")
	member := env.client()
	memberMe := member.register("inject-member@example.com")
	addMember(t, env, workspace.ID, memberMe.User.ID, "member")
	agent := owner.createAgent(workspace.ID, "Memory Bot")
	runtime := owner.createRuntime(workspace.ID, "Memory Runtime")
	boundAgent := owner.createBoundAgent(workspace.ID, "Memory Daemon", runtime.Runtime.ID)
	env.startWorker(instantRunner{})

	owner.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge",
		map[string]any{
			"title": "发布规范",
			"body":  "所有发布必须使用蓝色模板。",
		}, owner.csrf, nil, http.StatusCreated, nil)

	// 1) 创建任务：首棒智能体。
	created := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "蓝色模板发布",
		Turns: []createTurnRequest{{HolderKind: "agent", HolderID: agent.ID, Title: "起草"}},
	}, nil)
	if note := latestRunNote(t, env, created.Issue.ID); !strings.Contains(note, "[M1]") ||
		!strings.Contains(note, "发布规范") {
		t.Fatalf("create note = %q", note)
	}
	if created.Issue.KnowledgeInjectedAt == nil {
		t.Fatalf("issue knowledge timestamp missing")
	}
	owner.waitForTurn(workspace.ID, created.Issue.ID, created.Turns[0].ID, "review")

	// 2) 交接后进入下一棒。
	route := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "蓝色模板交接",
		Turns: []createTurnRequest{
			{HolderKind: "member", HolderID: memberMe.User.ID, Title: "准备"},
			{HolderKind: "agent", HolderID: agent.ID, Title: "执行"},
		},
	}, nil)
	owner.pass(workspace.ID, route.Issue.ID, route.Turns[0].ID, passRequest{
		Summary: "准备完成。", NextBrief: "按蓝色模板继续。",
	})
	if note := latestRunNote(t, env, route.Issue.ID); !strings.Contains(note, "发布规范") {
		t.Fatalf("pass note = %q", note)
	}
	owner.waitForTurn(workspace.ID, route.Issue.ID, route.Turns[1].ID, "review")

	// 3) 改派：没有 Agent 的停棒改派后重新注入。
	waiting := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "蓝色模板改派",
		Turns: []createTurnRequest{{HolderKind: "agent", HolderID: "", Title: "执行"}},
	}, nil)
	owner.assign(workspace.ID, waiting.Issue.ID, waiting.Turns[0].ID, assignRequest{
		HolderKind: "agent", HolderID: agent.ID,
	})
	if note := latestRunNote(t, env, waiting.Issue.ID); !strings.Contains(note, "发布规范") {
		t.Fatalf("assign note = %q", note)
	}
	owner.waitForTurn(workspace.ID, waiting.Issue.ID, waiting.Turns[0].ID, "review")

	// 4) 关闭开关后不再注入。
	disabled := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "蓝色模板关闭",
		Turns: []createTurnRequest{
			{HolderKind: "member", HolderID: memberMe.User.ID, Title: "准备"},
			{HolderKind: "agent", HolderID: agent.ID, Title: "执行"},
		},
	}, nil)
	owner.do("PATCH", "/api/workspaces/"+workspace.ID+"/issues/"+disabled.Issue.ID,
		map[string]any{"knowledge_disabled": true}, owner.csrf, nil, http.StatusOK, nil)
	owner.pass(workspace.ID, disabled.Issue.ID, disabled.Turns[0].ID, passRequest{
		Summary: "准备完成。", NextBrief: "继续。",
	})
	if note := latestRunNote(t, env, disabled.Issue.ID); note != "" {
		t.Fatalf("disabled note = %q", note)
	}
	owner.waitForTurn(workspace.ID, disabled.Issue.ID, disabled.Turns[1].ID, "review")

	// 5) daemon 重试沿用同一份注入。
	daemonIssue := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "蓝色模板重试",
		Turns: []createTurnRequest{{HolderKind: "agent", HolderID: boundAgent.ID, Title: "执行"}},
	}, nil)
	owner.heartbeatRuntime(runtime.Token, "test")
	firstClaim := owner.claimRun(runtime.Token)
	owner.daemonJSON("POST", "/api/daemon/runs/"+firstClaim.RunID+"/fail", runtime.Token,
		map[string]any{
			"lease_id": firstClaim.LeaseID, "error_code": "runner_error",
			"error_message": "temporary", "outcome": "failed",
		}, http.StatusOK, nil)
	if _, err := env.store.Pool.Exec(context.Background(), `
		UPDATE runs SET available_at = now()
		WHERE issue_id = $1::uuid AND status = 'queued'
	`, daemonIssue.Issue.ID); err != nil {
		t.Fatalf("release retry run: %v", err)
	}
	secondClaim := owner.claimRun(runtime.Token)
	if secondClaim.RunID == firstClaim.RunID {
		t.Fatalf("expected a retry run")
	}
	if note := latestRunNote(t, env, daemonIssue.Issue.ID); !strings.Contains(note, "发布规范") {
		t.Fatalf("retry note = %q", note)
	}

	var huge strings.Builder
	for huge.Len() < 18000 {
		huge.WriteString("超长记忆段落：所有发布必须使用蓝色模板，并且保留回滚步骤。\n\n")
	}
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge",
		map[string]any{"title": "超长规范", "body": huge.String()},
		owner.csrf, nil, http.StatusCreated, nil)
	budgetIssue := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "超长规范预算",
		Turns: []createTurnRequest{{HolderKind: "agent", HolderID: agent.ID, Title: "执行"}},
	}, nil)
	note := latestRunNote(t, env, budgetIssue.Issue.ID)
	if utf8.RuneCountInString(note) > 4000 {
		t.Fatalf("note budget exceeded: %d", utf8.RuneCountInString(note))
	}
	if !strings.HasPrefix(note, "## 团队知识") {
		t.Fatalf("note header = %q", note)
	}
}

func TestKnowledgeCitationsAndUnknownReferences(t *testing.T) {
	env := newTestEnv(t)
	owner := env.client()
	owner.register("citations-owner@example.com")
	workspace := owner.createWorkspace("Citations Lab", "citations-lab")
	runtime := owner.createRuntime(workspace.ID, "Citations Runtime")
	agent := owner.createBoundAgent(workspace.ID, "Citations Bot", runtime.Runtime.ID)

	owner.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge",
		map[string]any{"title": "引用规范", "body": "引用规范：交付必须附带回滚步骤。"},
		owner.csrf, nil, http.StatusCreated, nil)
	issue := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "引用规范任务",
		Turns: []createTurnRequest{{HolderKind: "agent", HolderID: agent.ID, Title: "执行"}},
	}, nil)
	owner.heartbeatRuntime(runtime.Token, "test")
	claim := owner.claimRun(runtime.Token)
	owner.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/complete", runtime.Token,
		map[string]any{
			"lease_id": claim.LeaseID,
			"result": map[string]any{
				"delivered": "完成", "summary": "按引用规范完成。", "next_brief": "",
				"open_questions": []string{}, "citations": []string{"M1", "M9"},
			},
		}, http.StatusOK, nil)

	var citations citationsTestDTO
	owner.do("GET", "/api/workspaces/"+workspace.ID+"/runs/"+claim.RunID+"/citations",
		nil, "", nil, http.StatusOK, &citations)
	if len(citations.Citations) != 1 || citations.Citations[0].Label != "M1" ||
		!citations.Citations[0].Cited {
		t.Fatalf("citations = %+v", citations.Citations)
	}

	detail := owner.getIssue(workspace.ID, issue.Issue.ID)
	foundUnknown := false
	for _, activity := range detail.Activities {
		if activity.Verb == "run.citation_unknown" {
			foundUnknown = true
		}
	}
	if !foundUnknown {
		t.Fatalf("unknown citation activity missing: %+v", detail.Activities)
	}
}
