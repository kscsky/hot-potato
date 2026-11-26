package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestKnowledgeModelProfilesRebuildAndIsolation(t *testing.T) {
	var mu sync.RWMutex
	failModel := ""
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/embeddings" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer workspace-secret-9f2a" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var req struct {
			Model string   `json:"model"`
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.RLock()
		failing := failModel
		mu.RUnlock()
		if req.Model == failing && !(len(req.Input) == 1 && req.Input[0] == "health") {
			http.Error(w, "temporary embedding failure", http.StatusInternalServerError)
			return
		}
		dims := 4
		if req.Model == "workspace-v2" || req.Model == "workspace-v3" {
			dims = 2
		}
		type item struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		}
		data := make([]item, 0, len(req.Input))
		for index, text := range req.Input {
			vector := make([]float32, dims)
			if strings.Contains(text, "部署") || strings.Contains(text, "上线") || text == "health" {
				vector[0] = 1
			} else {
				vector[len(vector)-1] = 1
			}
			data = append(data, item{Index: index, Embedding: vector})
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": data})
	}))
	defer provider.Close()

	env := newTestEnv(t)
	client := env.client()
	client.register("workspace-models-owner@example.com")
	workspace := client.createWorkspace("Workspace Models", "workspace-models")
	var entry knowledgeEntryDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge", map[string]any{
		"title": "部署知识", "body": "部署前必须准备回滚方案。", "published": true,
	}, client.csrf, nil, http.StatusCreated, &entry)

	input := map[string]any{
		"provider": "custom", "base_url": provider.URL, "model": "workspace-v1",
		"dims": 4, "api_key": "workspace-secret-9f2a",
	}
	var tested KnowledgeModelTestResultAlias
	client.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge/model-profiles/test",
		input, client.csrf, nil, http.StatusOK, &tested)
	if !tested.OK || tested.Dims != 4 {
		t.Fatalf("model test = %+v", tested)
	}
	var created struct {
		Profile knowledgeModelProfileDTO `json:"profile"`
		Job     reindexJobDTO            `json:"job"`
	}
	client.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge/model-profiles",
		input, client.csrf, nil, http.StatusCreated, &created)
	waitForKnowledgeJob(t, client, workspace.ID, created.Job.ID, "done")
	assertActiveKnowledgeModel(t, client, workspace.ID, "workspace-v1", 4)

	var status embeddingStatusDTO
	client.do("GET", "/api/workspaces/"+workspace.ID+"/knowledge/index-status",
		nil, "", nil, http.StatusOK, &status)
	if status.Source != "workspace" || status.Indexed != 1 || status.Pending != 0 || status.Failed != 0 {
		t.Fatalf("workspace index status = %+v", status)
	}
	var semantic knowledgeResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/knowledge?query=上线&mode=semantic",
		nil, "", nil, http.StatusOK, &semantic)
	if semantic.RetrievalMode != "semantic" || len(semantic.Entries) != 1 || semantic.Entries[0].ID != entry.ID {
		t.Fatalf("workspace semantic search = %+v", semantic)
	}

	_, envelope := client.raw("GET", "/api/workspaces/"+workspace.ID+"/knowledge/model-profiles", nil, "", nil)
	rawProfiles := string(envelope.Data)
	if strings.Contains(rawProfiles, "workspace-secret-9f2a") ||
		strings.Contains(rawProfiles, "api_key_ciphertext") || strings.Contains(rawProfiles, `"api_key":`) {
		t.Fatalf("model API exposed secret material: %s", rawProfiles)
	}
	if !strings.Contains(rawProfiles, `"api_key_hint":"9f2a"`) {
		t.Fatalf("model API omitted key hint: %s", rawProfiles)
	}

	input["model"] = "workspace-v2"
	input["dims"] = 2
	client.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge/model-profiles",
		input, client.csrf, nil, http.StatusCreated, &created)
	waitForKnowledgeJob(t, client, workspace.ID, created.Job.ID, "done")
	assertActiveKnowledgeModel(t, client, workspace.ID, "workspace-v2", 2)
	var vectorCounts []struct {
		Model string `json:"model"`
		Dims  int    `json:"dims"`
		Count int    `json:"count"`
	}
	rows, err := env.store.Pool.Query(t.Context(), `
		SELECT model, dims, count(*)::int FROM knowledge_embeddings
		WHERE workspace_id = $1::uuid GROUP BY model, dims ORDER BY model
	`, workspace.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var item struct {
			Model string `json:"model"`
			Dims  int    `json:"dims"`
			Count int    `json:"count"`
		}
		if err := rows.Scan(&item.Model, &item.Dims, &item.Count); err != nil {
			t.Fatal(err)
		}
		vectorCounts = append(vectorCounts, item)
	}
	if len(vectorCounts) != 2 || vectorCounts[0].Model != "workspace-v1" || vectorCounts[0].Dims != 4 ||
		vectorCounts[1].Model != "workspace-v2" || vectorCounts[1].Dims != 2 {
		t.Fatalf("model/dims vectors were mixed: %+v", vectorCounts)
	}

	input["model"] = "workspace-v3"
	mu.Lock()
	failModel = "workspace-v3"
	mu.Unlock()
	client.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge/model-profiles",
		input, client.csrf, nil, http.StatusCreated, &created)
	waitForKnowledgeJob(t, client, workspace.ID, created.Job.ID, "failed")
	v3ID := created.Profile.ID
	assertActiveKnowledgeModel(t, client, workspace.ID, "workspace-v2", 2)
	var activation struct {
		Job reindexJobDTO `json:"job"`
	}
	client.do("POST", "/api/workspaces/"+workspace.ID+"/knowledge/model-profiles/"+v3ID+"/activate",
		nil, client.csrf, nil, http.StatusAccepted, &activation)
	waitForKnowledgeJob(t, client, workspace.ID, activation.Job.ID, "failed")
	assertActiveKnowledgeModel(t, client, workspace.ID, "workspace-v2", 2)
	client.do("DELETE", "/api/workspaces/"+workspace.ID+"/knowledge/model-profiles/"+v3ID,
		nil, client.csrf, nil, http.StatusOK, nil)

	otherWorkspace := client.createWorkspace("Other Models", "other-models")
	client.do("GET", "/api/workspaces/"+otherWorkspace.ID+"/knowledge/index-status",
		nil, "", nil, http.StatusOK, &status)
	if status.Model != "disabled" {
		t.Fatalf("model configuration crossed workspaces: %+v", status)
	}
}

type KnowledgeModelTestResultAlias struct {
	OK    bool   `json:"ok"`
	Model string `json:"model"`
	Dims  int    `json:"dims"`
	Error string `json:"error"`
}

func waitForKnowledgeJob(t *testing.T, client *apiClient, workspaceID, jobID, want string) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	var last reindexJobDTO
	for time.Now().Before(deadline) {
		client.do("GET", "/api/workspaces/"+workspaceID+"/knowledge/reindex/"+jobID,
			nil, "", nil, http.StatusOK, &last)
		if last.Status == want {
			return
		}
		if last.Status == "failed" && want != "failed" {
			t.Fatalf("reindex failed: %+v", last)
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("reindex did not reach %s: %+v", want, last)
}

func assertActiveKnowledgeModel(t *testing.T, client *apiClient, workspaceID, model string, dims int) {
	t.Helper()
	var result struct {
		Profiles []knowledgeModelProfileDTO `json:"profiles"`
	}
	client.do("GET", "/api/workspaces/"+workspaceID+"/knowledge/model-profiles",
		nil, "", nil, http.StatusOK, &result)
	for _, profile := range result.Profiles {
		if profile.Active {
			if profile.Model != model || profile.Dims != dims {
				t.Fatalf("active profile = %+v, want %s/%d", profile, model, dims)
			}
			return
		}
	}
	t.Fatalf("no active profile %s/%d: %+v", model, dims, result.Profiles)
}
