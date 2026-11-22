package httpapi

import (
	"net/http"
	"testing"
)

func TestRuntimeRepositoryMappingsLifecycle(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("repomap@example.com")
	workspace := client.createWorkspace("Repo Map Lab", "repo-map-lab")
	runtime := client.createRuntime(workspace.ID, "绑定机")

	repository := client.createRepository(workspace.ID, map[string]any{
		"name": "small-oa", "provider": "local",
		"default_branch": "main", "execution_mode": "worktree",
	})

	// 未上报映射时：状态里没有任何运行时。
	var emptyStatus repositoryStatusResponse
	client.do("GET",
		"/api/workspaces/"+workspace.ID+"/repositories/"+repository.ID+"/status",
		nil, "", nil, http.StatusOK, &emptyStatus)
	if len(emptyStatus.Runtimes) != 0 {
		t.Fatalf("runtimes before mapping = %+v, want empty", emptyStatus.Runtimes)
	}

	// daemon 通过心跳上报绑定；顺带塞一个不属于本工作区的 ID，应被忽略。
	client.daemonJSON("POST", "/api/daemon/heartbeat", runtime.Token, map[string]any{
		"version": "test-repomap", "capabilities": map[string]bool{"git": true, "worktree": true},
		"repositories": map[string]string{
			repository.ID:                          "D:\\code\\small-oa",
			"00000000-0000-0000-0000-000000000000": "/tmp/nope",
		},
	}, http.StatusOK, nil)

	var mapped repositoryStatusResponse
	client.do("GET",
		"/api/workspaces/"+workspace.ID+"/repositories/"+repository.ID+"/status",
		nil, "", nil, http.StatusOK, &mapped)
	if len(mapped.Runtimes) != 1 {
		t.Fatalf("runtimes after mapping = %+v, want 1", mapped.Runtimes)
	}
	entry := mapped.Runtimes[0]
	if entry.ID != runtime.Runtime.ID || entry.Path != "D:\\code\\small-oa" {
		t.Fatalf("mapping entry = %+v", entry)
	}
	if entry.ReportedAt == nil {
		t.Fatal("reported_at should be set")
	}

	// daemon 侧列出工作区仓库（绑定页的待绑定列表数据源）。
	var daemonRepos repositoriesResponse
	client.daemonJSON("GET", "/api/daemon/repositories", runtime.Token,
		nil, http.StatusOK, &daemonRepos)
	if len(daemonRepos.Repositories) != 1 || daemonRepos.Repositories[0].ID != repository.ID {
		t.Fatalf("daemon repositories = %+v", daemonRepos.Repositories)
	}

	// 空映射上报 = 解绑全部；状态回到无运行时。
	client.daemonJSON("POST", "/api/daemon/heartbeat", runtime.Token, map[string]any{
		"version": "test-repomap", "capabilities": map[string]bool{"git": true},
		"repositories": map[string]string{},
	}, http.StatusOK, nil)
	var cleared repositoryStatusResponse
	client.do("GET",
		"/api/workspaces/"+workspace.ID+"/repositories/"+repository.ID+"/status",
		nil, "", nil, http.StatusOK, &cleared)
	if len(cleared.Runtimes) != 0 {
		t.Fatalf("runtimes after unbind = %+v, want empty", cleared.Runtimes)
	}

	// 老 daemon 不带 repositories 字段：已有映射必须保留。
	client.daemonJSON("POST", "/api/daemon/heartbeat", runtime.Token, map[string]any{
		"version": "test-repomap", "capabilities": map[string]bool{"git": true},
		"repositories": map[string]string{repository.ID: "D:\\code\\small-oa"},
	}, http.StatusOK, nil)
	client.daemonJSON("POST", "/api/daemon/heartbeat", runtime.Token, map[string]any{
		"version": "test-repomap", "capabilities": map[string]bool{"git": true},
	}, http.StatusOK, nil)
	var kept repositoryStatusResponse
	client.do("GET",
		"/api/workspaces/"+workspace.ID+"/repositories/"+repository.ID+"/status",
		nil, "", nil, http.StatusOK, &kept)
	if len(kept.Runtimes) != 1 || kept.Runtimes[0].Path != "D:\\code\\small-oa" {
		t.Fatalf("legacy heartbeat must keep mapping, got %+v", kept.Runtimes)
	}
}
