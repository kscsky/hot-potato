package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"hotpotato/api/internal/config"
)

type trustQuerySourceDTO struct {
	Source   string `json:"source"`
	Text     string `json:"text"`
	Included bool   `json:"included"`
}

type trustCandidateDTO struct {
	EntryID        string   `json:"entry_id"`
	Title          string   `json:"title"`
	SemanticScore  *float64 `json:"semantic_score"`
	KeywordScore   float64  `json:"keyword_score"`
	KeywordQuality int      `json:"keyword_quality"`
	MatchedTerms   []string `json:"matched_terms"`
	CollisionTerms []string `json:"collision_terms"`
	RRFScore       float64  `json:"rrf_score"`
	Decision       string   `json:"decision"`
	Reason         string   `json:"reason"`
}

type trustRetrievalDTO struct {
	Query         string                `json:"query"`
	Mode          string                `json:"mode"`
	EffectiveMode string                `json:"effective_mode"`
	Model         string                `json:"model"`
	Dims          int                   `json:"dims"`
	Threshold     float64               `json:"threshold"`
	Sources       []trustQuerySourceDTO `json:"sources"`
	Candidates    []trustCandidateDTO   `json:"candidates"`
}

type trustCitationsResponse struct {
	Citations []citationDTO     `json:"citations"`
	Retrieval trustRetrievalDTO `json:"retrieval"`
}

func TestKnowledgeRetrievalExplainsSourcesScoresAndFiltering(t *testing.T) {
	var mu sync.Mutex
	var inputs []string
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		inputs = append(inputs, req.Input...)
		mu.Unlock()
		type item struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		}
		data := make([]item, 0, len(req.Input))
		for index, text := range req.Input {
			vector := []float32{0, 1, 0, 0}
			switch {
			case strings.Contains(text, "云杉发布轨道"), strings.Contains(text, "云杉服务灰度发布"):
				vector = []float32{1, 0, 0, 0}
			case strings.Contains(text, "TESE"):
				vector = []float32{0.2, 0.8, 0, 0}
			}
			data = append(data, item{Index: index, Embedding: vector})
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": data})
	}))
	defer provider.Close()

	env := newTestEnvWithConfig(t, func(cfg *config.Config) {
		cfg.EmbeddingEnabled = true
		cfg.EmbeddingBaseURL = provider.URL
		cfg.EmbeddingModel = "trust-retrieval-v1"
		cfg.EmbeddingDimensions = 4
		cfg.EmbeddingTimeout = time.Second
	})
	client := env.client()
	me := client.register("retrieval-trust@example.com")
	workspace := client.createWorkspace("Retrieval Trust", "retrieval-trust-space")
	agent := client.createAgent(workspace.ID, "Retrieval Runner")

	const title = "云杉发布轨道：灰度与恢复约定"
	const body = "首批灰度发布并观察错误率，越界时恢复稳定版。"
	var relevant knowledgeTrustEntryDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge", map[string]any{
		"title": title, "body": body, "published": true,
	}, client.csrf, nil, http.StatusCreated, &relevant)
	var collision knowledgeTrustEntryDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge", map[string]any{
		"title": "TESE 环境配置排查", "body": "历史试验环境的配置记录，与本次发布无关。", "published": true,
	}, client.csrf, nil, http.StatusCreated, &collision)

	mu.Lock()
	titleEmbedded := false
	for _, input := range inputs {
		if input == title+"\n"+body {
			titleEmbedded = true
		}
	}
	mu.Unlock()
	if !titleEmbedded {
		t.Fatalf("document embedding must contain the knowledge title and chunk body; inputs = %#v", inputs)
	}

	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title:       "云杉服务灰度发布与故障恢复",
		Description: "核对灰度阈值、观察窗口、测试和回退路径",
		Turns: []createTurnRequest{
			{HolderKind: "member", HolderID: me.User.ID, Title: "准备", Brief: "整理发布上下文"},
			{HolderKind: "agent", HolderID: agent.ID, Title: "执行", Brief: "给出可执行的稳定版恢复方案"},
		},
	}, nil)
	client.pass(workspace.ID, issue.Issue.ID, issue.Turns[0].ID, passRequest{
		Summary: "发布脚本完成，尚未核对异常恢复", NextBrief: "给出可执行的稳定版恢复方案",
	})

	var runID string
	if err := env.store.Pool.QueryRow(t.Context(), `
		SELECT id::text FROM runs WHERE issue_id = $1::uuid
		ORDER BY created_at DESC, id DESC LIMIT 1
	`, issue.Issue.ID).Scan(&runID); err != nil {
		t.Fatalf("run id: %v", err)
	}
	var runCitations trustCitationsResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/runs/"+runID+"/citations",
		nil, "", nil, http.StatusOK, &runCitations)
	if len(runCitations.Citations) != 1 || runCitations.Citations[0].EntryID != relevant.ID {
		t.Fatalf("filtered run citations = %+v", runCitations.Citations)
	}
	trace := runCitations.Retrieval
	if len(trace.Sources) != 4 {
		t.Fatalf("task retrieval sources = %+v", trace.Sources)
	}
	wantSources := map[string]string{
		"issue_title":       issue.Issue.Title,
		"issue_description": "核对灰度阈值、观察窗口、测试和回退路径",
		"turn_brief":        "给出可执行的稳定版恢复方案",
		"previous_summary":  "发布脚本完成，尚未核对异常恢复",
	}
	for _, source := range trace.Sources {
		if !source.Included || source.Text != wantSources[source.Source] {
			t.Errorf("query source = %+v", source)
		}
		delete(wantSources, source.Source)
	}
	if len(wantSources) != 0 || !strings.Contains(trace.Query, issue.Issue.Description) ||
		!strings.Contains(trace.Query, "上一棒摘要") && !strings.Contains(trace.Query, "发布脚本完成") {
		t.Fatalf("missing task query context: %+v; query = %q", wantSources, trace.Query)
	}
	if trace.EffectiveMode != "hybrid" || trace.Model != "trust-retrieval-v1" ||
		trace.Dims != 4 || trace.Threshold != 0.55 {
		t.Fatalf("retrieval policy = %+v", trace)
	}
	var relevantFound, collisionFound bool
	for _, candidate := range trace.Candidates {
		switch candidate.EntryID {
		case relevant.ID:
			relevantFound = true
			if candidate.Decision != "injected" || candidate.SemanticScore == nil ||
				*candidate.SemanticScore < 0.55 || candidate.RRFScore <= 0 || candidate.RRFScore >= 0.55 {
				t.Errorf("selected candidate = %+v", candidate)
			}
		case collision.ID:
			collisionFound = true
			if candidate.Decision != "filtered" || candidate.Reason != "single_character_collision" {
				t.Errorf("collision candidate = %+v", candidate)
			}
		}
	}
	if !relevantFound || !collisionFound {
		t.Fatalf("candidate evidence incomplete: %+v", trace.Candidates)
	}

	var searched struct {
		Entries   []knowledgeEntryDTO `json:"entries"`
		Retrieval trustRetrievalDTO   `json:"retrieval"`
	}
	client.do("GET", "/api/workspaces/"+workspace.ID+"/knowledge?query="+urlQuery("云杉服务灰度发布")+"&mode=hybrid",
		nil, "", nil, http.StatusOK, &searched)
	if len(searched.Entries) != 1 || searched.Entries[0].ID != relevant.ID ||
		len(searched.Retrieval.Sources) != 1 || searched.Retrieval.Sources[0].Source != "search" {
		t.Fatalf("library search must use only its real query source: %+v", searched)
	}
}
