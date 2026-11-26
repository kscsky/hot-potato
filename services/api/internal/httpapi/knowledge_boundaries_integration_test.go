package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"hotpotato/api/internal/config"
)

func TestKnowledgeDisabledRetrievalRetainsQueryEvidence(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	me := client.register("knowledge-disabled-trace@example.com")
	workspace := client.createWorkspace("Knowledge Disabled Trace", "knowledge-disabled-trace-space")
	agent := client.createAgent(workspace.ID, "Disabled Trace Runner")

	var published knowledgeTrustEntryDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge", map[string]any{
		"title": "未配置模型时的发布", "body": "发布正文保留，索引状态应明确为未启用。", "published": true,
	}, client.csrf, nil, http.StatusCreated, &published)
	if published.IndexStatus != "disabled" {
		t.Fatalf("publication without an embedding model = %+v", published)
	}
	client.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge/"+published.ID+"/index",
		nil, client.csrf, nil, http.StatusServiceUnavailable, nil)

	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "保留关闭知识注入的查询证据", Description: "核对任务描述是否进入检索轨迹",
		Turns: []createTurnRequest{
			{HolderKind: "member", HolderID: me.User.ID, Title: "准备"},
			{HolderKind: "agent", HolderID: agent.ID, Title: "执行", Brief: "当前棒说明也必须保留"},
		},
	}, nil)
	var deposited knowledgeTrustEntryDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge/deposit", map[string]any{
		"issue_id": issue.Issue.ID, "title": "任务沉淀草稿", "body": "草稿正文保留但不建立向量索引。",
	}, client.csrf, nil, http.StatusCreated, &deposited)
	if deposited.IndexStatus != "disabled" {
		t.Fatalf("draft deposit index state = %+v", deposited)
	}
	client.do("PATCH", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID,
		map[string]any{"knowledge_disabled": true}, client.csrf, nil, http.StatusOK, nil)
	client.pass(workspace.ID, issue.Issue.ID, issue.Turns[0].ID, passRequest{
		Summary: "上一棒摘要同样需要保留", NextBrief: "当前棒说明也必须保留",
	})
	var runID string
	if err := env.store.Pool.QueryRow(t.Context(), `
		SELECT id::text FROM runs WHERE issue_id = $1::uuid
		ORDER BY created_at DESC, id DESC LIMIT 1
	`, issue.Issue.ID).Scan(&runID); err != nil {
		t.Fatalf("disabled run id: %v", err)
	}
	var response trustCitationsResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/runs/"+runID+"/citations",
		nil, "", nil, http.StatusOK, &response)
	if response.Retrieval.EffectiveMode != "disabled" ||
		!strings.Contains(response.Retrieval.Query, issue.Issue.Description) ||
		!strings.Contains(response.Retrieval.Query, "当前棒说明也必须保留") ||
		!strings.Contains(response.Retrieval.Query, "上一棒摘要同样需要保留") ||
		len(response.Retrieval.Sources) != 4 {
		t.Fatalf("disabled retrieval lost its query evidence: %+v", response.Retrieval)
	}
}

func TestKnowledgeKeywordFallbackExcludesUnindexedEntries(t *testing.T) {
	var failing atomic.Bool
	failing.Store(true)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failing.Load() {
			http.Error(w, "temporary outage", http.StatusInternalServerError)
			return
		}
		var req struct {
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		type item struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		}
		data := make([]item, 0, len(req.Input))
		for index := range req.Input {
			data = append(data, item{Index: index, Embedding: []float32{1, 0, 0, 0}})
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": data})
	}))
	defer provider.Close()

	env := newTestEnvWithConfig(t, func(cfg *config.Config) {
		cfg.EmbeddingEnabled = true
		cfg.EmbeddingBaseURL = provider.URL
		cfg.EmbeddingModel = "fallback-boundary-v1"
		cfg.EmbeddingDimensions = 4
		cfg.EmbeddingTimeout = time.Second
	})
	client := env.client()
	client.register("knowledge-fallback-boundary@example.com")
	workspace := client.createWorkspace("Knowledge Fallback", "knowledge-fallback-space")

	var failed, indexed knowledgeTrustEntryDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge", map[string]any{
		"title": "索引失败的故障恢复条目", "body": "故障恢复必须等待成功索引后才能进入任务。", "published": true,
	}, client.csrf, nil, http.StatusCreated, &failed)
	client.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge", map[string]any{
		"title": "已索引的容量规划条目", "body": "容量规划包含明确的观察窗口与扩容阈值。", "published": true,
	}, client.csrf, nil, http.StatusCreated, &indexed)
	if failed.IndexStatus != "failed" || indexed.IndexStatus != "failed" {
		t.Fatalf("failed indexing setup: failed=%+v indexed=%+v", failed, indexed)
	}
	failing.Store(false)
	client.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge/"+indexed.ID+"/index",
		nil, client.csrf, nil, http.StatusOK, &indexed)
	failing.Store(true)

	for _, test := range []struct {
		query   string
		wantID  string
		wantLen int
	}{
		{query: "故障恢复", wantLen: 0},
		{query: "容量规划", wantID: indexed.ID, wantLen: 1},
	} {
		var searched knowledgeResponse
		client.do("GET", "/api/workspaces/"+workspace.ID+"/knowledge?query="+urlQuery(test.query)+"&mode=hybrid",
			nil, "", nil, http.StatusOK, &searched)
		if len(searched.Entries) != test.wantLen ||
			test.wantID != "" && (len(searched.Entries) == 0 || searched.Entries[0].ID != test.wantID) {
			t.Errorf("degraded keyword search %q = %+v", test.query, searched.Entries)
		}
	}
}
