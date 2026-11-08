package httpapi

import (
	"net/http"
	"testing"
	"time"
)

func TestSemanticMemoryReindexAndStorage(t *testing.T) {
	env := newTestEnv(t)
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
	if status.Indexed < 1 || status.Model == "" || status.Dims <= 0 {
		t.Fatalf("index status = %+v", status)
	}

	var semantic knowledgeResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/knowledge?query="+
		urlQuery("部署迁移")+"&mode=semantic", nil, "", nil, http.StatusOK, &semantic)
	if semantic.RetrievalMode != "semantic" || len(semantic.Entries) == 0 {
		t.Fatalf("semantic search = %+v", semantic)
	}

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
