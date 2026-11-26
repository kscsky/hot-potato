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

type knowledgeTrustEntryDTO struct {
	ID             string  `json:"id"`
	Title          string  `json:"title"`
	Body           string  `json:"body"`
	IndexStatus    string  `json:"index_status"`
	IndexError     string  `json:"index_error"`
	IndexModel     string  `json:"index_model"`
	IndexDims      int     `json:"index_dims"`
	IndexChunks    int     `json:"index_chunks"`
	EmbeddedChunks int     `json:"embedded_chunks"`
	PublishedAt    *string `json:"published_at"`
}

func TestKnowledgePublishRetainsBodyWhenIndexingFailsAndRetries(t *testing.T) {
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
		cfg.EmbeddingModel = "trust-v1"
		cfg.EmbeddingDimensions = 4
		cfg.EmbeddingTimeout = time.Second
	})
	client := env.client()
	client.register("knowledge-trust-publish@example.com")
	workspace := client.createWorkspace("Knowledge Trust Publish", "trust-publish-space")

	const title = "云杉发布轨道"
	const body = "错误率越界时恢复稳定版，正文必须在索引失败后保留。"
	var created knowledgeTrustEntryDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge", map[string]any{
		"title": title, "body": body, "published": true,
	}, client.csrf, nil, http.StatusCreated, &created)
	if created.PublishedAt == nil || created.Body != body || created.IndexStatus != "failed" {
		t.Fatalf("failed publication did not preserve its body and index state: %+v", created)
	}
	if created.IndexError == "" || created.IndexModel != "trust-v1" || created.IndexDims != 4 {
		t.Fatalf("failed publication omitted index evidence: %+v", created)
	}

	var fetched knowledgeTrustEntryDTO
	client.do("GET", "/api/workspaces/"+workspace.ID+"/knowledge/"+created.ID,
		nil, "", nil, http.StatusOK, &fetched)
	if fetched.Body != body || fetched.IndexStatus != "failed" {
		t.Fatalf("body did not survive a separate read: %+v", fetched)
	}

	failing.Store(false)
	var retried knowledgeTrustEntryDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge/"+created.ID+"/index",
		nil, client.csrf, nil, http.StatusOK, &retried)
	if retried.ID != created.ID || retried.Body != body || retried.IndexStatus != "indexed" ||
		retried.IndexError != "" || retried.IndexChunks != 1 || retried.EmbeddedChunks != 1 {
		t.Fatalf("single-entry retry = %+v", retried)
	}

	var searched knowledgeResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/knowledge?query="+urlQuery("恢复稳定版")+"&mode=hybrid",
		nil, "", nil, http.StatusOK, &searched)
	if len(searched.Entries) != 1 || searched.Entries[0].ID != created.ID ||
		!strings.Contains(searched.Entries[0].Body, "恢复稳定版") {
		t.Fatalf("retried entry is not searchable: %+v", searched.Entries)
	}
}
