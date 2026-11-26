package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

func TestKnowledgeCitationMismatchRequiresHumanReview(t *testing.T) {
	env := newTestEnv(t)
	owner := env.client()
	me := owner.register("citation-review@example.com")
	workspace := owner.createWorkspace("Citation Review", "citation-review-space")
	runtime := owner.createRuntime(workspace.ID, "Citation Review Runtime")
	agent := owner.createBoundAgent(workspace.ID, "Citation Review Bot", runtime.Runtime.ID)

	for _, item := range []struct{ title, body string }{
		{"引用规范", "交付摘要必须保留引用编号，引用规范用于人工复核。"},
		{"回滚规范", "回滚规范要求异常时恢复稳定版本并保留证据。"},
	} {
		owner.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge", map[string]any{
			"title": item.title, "body": item.body, "published": true,
		}, owner.csrf, nil, http.StatusCreated, nil)
	}
	issue := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "引用规范与回滚规范任务",
		Turns: []createTurnRequest{{HolderKind: "agent", HolderID: agent.ID, Title: "执行"}},
	}, nil)
	owner.heartbeatRuntime(runtime.Token, "citation-review")
	claim := owner.claimRun(runtime.Token)
	owner.daemonJSON("POST", "/api/daemon/runs/"+claim.RunID+"/complete", runtime.Token,
		map[string]any{
			"lease_id": claim.LeaseID,
			"result": map[string]any{
				"delivered": "完成", "summary": "按 [M1] 执行，交付前再次核对[M1]。",
				"next_brief": "", "open_questions": []string{}, "citations": []string{},
			},
		}, http.StatusOK, nil)

	type reviewedCitation struct {
		EntryID         string   `json:"entry_id"`
		Label           string   `json:"label"`
		Cited           bool     `json:"cited"`
		EffectiveCited  bool     `json:"effective_cited"`
		ReviewState     string   `json:"review_state"`
		ReviewedBy      *string  `json:"reviewed_by"`
		MentionCount    int      `json:"mention_count"`
		MentionExcerpts []string `json:"mention_excerpts"`
		NeedsReview     bool     `json:"needs_review"`
	}
	type reviewResponse struct {
		Citations           []reviewedCitation `json:"citations"`
		StructuredCitations []string           `json:"structured_citations"`
	}
	path := "/api/workspaces/" + workspace.ID + "/runs/" + claim.RunID + "/citations"
	var before reviewResponse
	owner.do("GET", path, nil, "", nil, http.StatusOK, &before)
	if len(before.Citations) != 2 || len(before.StructuredCitations) != 0 {
		t.Fatalf("citation review setup = %+v", before)
	}
	var mismatch, other reviewedCitation
	for _, citation := range before.Citations {
		if citation.Label == "M1" {
			mismatch = citation
		} else {
			other = citation
		}
	}
	if mismatch.EntryID == "" || mismatch.Cited || mismatch.EffectiveCited ||
		mismatch.MentionCount != 2 || !mismatch.NeedsReview || len(mismatch.MentionExcerpts) == 0 {
		t.Fatalf("mismatch evidence = %+v", mismatch)
	}

	owner.do("PUT", path+"/"+mismatch.EntryID+"/review", map[string]any{
		"decision": "aligned", "confirmed": false,
	}, owner.csrf, nil, http.StatusBadRequest, nil)
	owner.do("PUT", path+"/"+other.EntryID+"/review", map[string]any{
		"decision": "aligned", "confirmed": true,
	}, owner.csrf, nil, http.StatusConflict, nil)

	var aligned reviewResponse
	owner.do("PUT", path+"/"+mismatch.EntryID+"/review", map[string]any{
		"decision": "aligned", "confirmed": true,
	}, owner.csrf, nil, http.StatusOK, &aligned)
	var foundAligned bool
	for _, citation := range aligned.Citations {
		if citation.EntryID == mismatch.EntryID {
			foundAligned = true
			if citation.Cited || !citation.EffectiveCited || citation.ReviewState != "aligned" ||
				citation.ReviewedBy == nil || *citation.ReviewedBy != me.User.ID || citation.NeedsReview {
				t.Fatalf("human aligned citation = %+v", citation)
			}
		}
	}
	if !foundAligned || len(aligned.StructuredCitations) != 0 {
		t.Fatalf("review rewrote the model declaration: %+v", aligned)
	}

	var contextOnly reviewResponse
	owner.do("PUT", path+"/"+other.EntryID+"/review", map[string]any{
		"decision": "context_only", "confirmed": false,
	}, owner.csrf, nil, http.StatusOK, &contextOnly)
	for _, citation := range contextOnly.Citations {
		if citation.EntryID == other.EntryID &&
			(citation.Cited || citation.EffectiveCited || citation.ReviewState != "context_only") {
			t.Fatalf("context-only citation = %+v", citation)
		}
	}
	var rawCited bool
	var rawOutput string
	if err := env.store.Pool.QueryRow(t.Context(), `
		SELECT cited, r.output::text FROM run_citations c JOIN runs r ON r.id = c.run_id
		WHERE c.run_id = $1::uuid AND c.entry_id = $2::uuid
	`, claim.RunID, mismatch.EntryID).Scan(&rawCited, &rawOutput); err != nil {
		t.Fatalf("raw citation: %v", err)
	}
	if rawCited || !strings.Contains(strings.ReplaceAll(rawOutput, " ", ""), `"citations":[]`) {
		t.Fatalf("human review mutated model data: cited=%v output=%s", rawCited, rawOutput)
	}
	_ = issue
}
