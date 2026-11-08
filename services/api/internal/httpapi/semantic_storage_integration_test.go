package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"hotpotato/api/internal/config"
)

func TestSemanticMemoryLive(t *testing.T) {
	baseURL := strings.TrimSpace(os.Getenv("TEST_EMBEDDING_BASE_URL"))
	apiKey := strings.TrimSpace(os.Getenv("TEST_EMBEDDING_API_KEY"))
	model := strings.TrimSpace(os.Getenv("TEST_EMBEDDING_MODEL"))
	dims, _ := strconv.Atoi(os.Getenv("TEST_EMBEDDING_DIMENSIONS"))
	if baseURL == "" || apiKey == "" || model == "" || dims <= 0 {
		t.Skip("TEST_EMBEDDING_* is not set")
	}
	env := newTestEnvWithConfig(t, func(cfg *config.Config) {
		cfg.EmbeddingEnabled = true
		cfg.EmbeddingBaseURL = baseURL
		cfg.EmbeddingAPIKey = apiKey
		cfg.EmbeddingModel = model
		cfg.EmbeddingDimensions = dims
		cfg.EmbeddingBatchSize = 8
		cfg.EmbeddingTimeout = 30 * time.Second
		cfg.EmbeddingSendDimensions = strings.EqualFold(
			os.Getenv("TEST_EMBEDDING_SEND_DIMENSIONS"), "true",
		)
	})
	client := env.client()
	client.register("semantic-live@example.com")
	workspace := client.createWorkspace("Semantic Live", "semantic-live")
	var entry knowledgeEntryDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge", map[string]any{
		"title": "生产发布检查",
		"body":  "上线之前必须完成数据库迁移，确认备份可用，然后检查健康探针和回滚步骤。",
	}, client.csrf, nil, http.StatusCreated, &entry)
	var status embeddingStatusDTO
	client.do("GET", "/api/workspaces/"+workspace.ID+"/knowledge/index-status",
		nil, "", nil, http.StatusOK, &status)
	if status.Indexed < 1 || status.Model != model || status.Dims != dims {
		t.Fatalf("index status = %+v", status)
	}
	var result knowledgeResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/knowledge?query="+
		urlQuery("交付到生产环境前应该做哪些准备")+"&mode=semantic",
		nil, "", nil, http.StatusOK, &result)
	if result.RetrievalMode != "semantic" || len(result.Entries) == 0 ||
		result.Entries[0].Title != "生产发布检查" {
		t.Fatalf("semantic result = %+v", result)
	}
}

func TestSemanticMemoryReindexAndStorage(t *testing.T) {
	var failing atomic.Bool
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/embeddings" {
			http.NotFound(w, r)
			return
		}
		if failing.Load() {
			http.Error(w, "embedding unavailable", http.StatusInternalServerError)
			return
		}
		var req struct {
			Input []string `json:"input"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		type item struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		}
		data := make([]item, 0, len(req.Input))
		for index, text := range req.Input {
			vector := []float32{0, 0, 1, 0}
			switch {
			case strings.Contains(text, "部署"), strings.Contains(text, "迁移"),
				strings.Contains(text, "重启"), strings.Contains(text, "上线"),
				strings.Contains(text, "发布"):
				vector = []float32{1, 0, 0, 0}
			case strings.Contains(text, "发票"), strings.Contains(text, "报销"):
				vector = []float32{0, 1, 0, 0}
			}
			data = append(data, item{Index: index, Embedding: vector})
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": data})
	}))
	defer fake.Close()

	env := newTestEnvWithConfig(t, func(cfg *config.Config) {
		cfg.EmbeddingEnabled = true
		cfg.EmbeddingBaseURL = fake.URL
		cfg.EmbeddingModel = "fake-embedding-v1"
		cfg.EmbeddingDimensions = 4
		cfg.EmbeddingBatchSize = 2
		cfg.EmbeddingTimeout = 2 * time.Second
	})
	client := env.client()
	client.register("memory@example.com")
	workspace := client.createWorkspace("Memory Lab", "memory-lab")

	var entry knowledgeEntryDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge", map[string]any{
		"title": "部署手册",
		"body":  "部署前先运行数据库迁移，然后重启 API 服务并检查健康探针。",
	}, client.csrf, nil, http.StatusCreated, &entry)
	if entry.ID == "" {
		t.Fatalf("knowledge entry = %+v", entry)
	}

	var status embeddingStatusDTO
	client.do("GET", "/api/workspaces/"+workspace.ID+"/knowledge/index-status",
		nil, "", nil, http.StatusOK, &status)
	if status.Indexed < 1 || status.Model != "fake-embedding-v1" || status.Dims != 4 {
		t.Fatalf("index status = %+v", status)
	}

	var semantic knowledgeResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/knowledge?query="+
		urlQuery("上线要准备什么")+"&mode=semantic", nil, "", nil, http.StatusOK, &semantic)
	if semantic.RetrievalMode != "semantic" || len(semantic.Entries) == 0 ||
		semantic.Entries[0].Title != "部署手册" {
		t.Fatalf("semantic search = %+v", semantic)
	}

	var hybrid knowledgeResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/knowledge?query="+
		urlQuery("部署迁移")+"&mode=hybrid", nil, "", nil, http.StatusOK, &hybrid)
	if hybrid.RetrievalMode != "hybrid" || len(hybrid.Entries) == 0 {
		t.Fatalf("hybrid search = %+v", hybrid)
	}

	failing.Store(true)
	var degraded knowledgeResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/knowledge?query="+
		urlQuery("部署迁移")+"&mode=semantic", nil, "", nil, http.StatusOK, &degraded)
	if degraded.RetrievalMode != "keyword" || degraded.EmbeddingStatus != "degraded" {
		t.Fatalf("degraded search = %+v", degraded)
	}
	failing.Store(false)

	var reindex reindexJobDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge/reindex",
		map[string]any{"confirm": true}, client.csrf, nil, http.StatusAccepted, &reindex)
	if reindex.ID == "" {
		t.Fatalf("reindex = %+v", reindex)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		var job reindexJobDTO
		client.do("GET", "/api/workspaces/"+workspace.ID+"/knowledge/reindex/"+reindex.ID,
			nil, "", nil, http.StatusOK, &job)
		if job.Status == "done" {
			if job.Processed < 1 {
				t.Fatalf("reindex processed = %+v", job)
			}
			reindex = job
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if reindex.Status != "done" {
		t.Fatalf("reindex did not finish: %+v", reindex)
	}

	var storage storageStatusDTO
	client.do("GET", "/api/workspaces/"+workspace.ID+"/storage",
		nil, "", nil, http.StatusOK, &storage)
	if storage.Backend != "local" || !storage.Healthy {
		t.Fatalf("storage = %+v", storage)
	}
	client.do("POST", "/api/workspaces/"+workspace.ID+"/storage/verify",
		nil, client.csrf, nil, http.StatusOK, nil)
}

func urlQuery(value string) string {
	escaped := make([]byte, 0, len(value)*3)
	for _, r := range []byte(value) {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			escaped = append(escaped, r)
			continue
		}
		const hex = "0123456789ABCDEF"
		escaped = append(escaped, '%', hex[r>>4], hex[r&0x0f])
	}
	return string(escaped)
}
