package httpapi

import (
	"net/http"
	"testing"
)

type mcpServerTestDTO struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Transport    string   `json:"transport"`
	Command      string   `json:"command"`
	URL          string   `json:"url"`
	EnvKeys      []string `json:"env_keys"`
	HeaderKeys   []string `json:"header_keys"`
	Enabled      bool     `json:"enabled"`
	Status       string   `json:"status"`
	StatusDetail string   `json:"status_detail"`
	Tools        []string `json:"tools"`
	Agents       []struct {
		AgentID     string `json:"agent_id"`
		AgentName   string `json:"agent_name"`
		RuntimeName string `json:"runtime_name"`
		RuntimeMCP  bool   `json:"runtime_mcp"`
	} `json:"agents"`
}

type mcpServersTestResponse struct {
	Servers []mcpServerTestDTO `json:"servers"`
}

type mcpProbeJobTestDTO struct {
	ID          string `json:"id"`
	MCPServerID string `json:"mcp_server_id"`
	Status      string `json:"status"`
}

func TestMCPServerLifecycleAndProbe(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("mcp@example.com")
	workspace := client.createWorkspace("MCP Lab", "mcp-lab")

	// 创建运行时的同时自动建一个智能体并绑定。
	runtime := client.createRuntime(workspace.ID, "本机")
	agent := client.createBoundAgent(workspace.ID, "Mash", runtime.Runtime.ID)

	// 添加 stdio MCP 服务器并绑定智能体。
	var created mcpServerTestDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/mcp-servers",
		map[string]any{
			"name":      "文件系统",
			"transport": "stdio",
			"command":   "npx -y @modelcontextprotocol/server-filesystem /tmp",
			"env":       map[string]string{"API_KEY": "secret-123"},
		}, client.csrf, nil, http.StatusCreated, &created)

	client.do("PUT", "/api/workspaces/"+workspace.ID+"/mcp-servers/"+created.ID+"/agents",
		map[string]any{"agent_ids": []string{agent.ID}},
		client.csrf, nil, http.StatusOK, nil)

	// 列出来不应返回密钥内容，只返回密钥名。
	var list mcpServersTestResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/mcp-servers",
		nil, "", nil, http.StatusOK, &list)
	if len(list.Servers) != 1 {
		t.Fatalf("servers = %d, want 1", len(list.Servers))
	}
	server := list.Servers[0]
	if server.Name != "文件系统" || server.Status != "unverified" || !server.Enabled {
		t.Fatalf("unexpected server state: %+v", server)
	}
	if len(server.Agents) != 1 || server.Agents[0].AgentID != agent.ID {
		t.Fatalf("bindings = %+v", server.Agents)
	}
	if len(server.EnvKeys) != 1 || server.EnvKeys[0] != "API_KEY" {
		t.Fatalf("env_keys = %+v", server.EnvKeys)
	}

	// 触发探测任务：只有主动触发后 daemon 才会收到。
	var job mcpProbeJobTestDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/mcp-servers/"+created.ID+"/probe",
		nil, client.csrf, nil, http.StatusAccepted, &job)
	if job.Status != "pending" {
		t.Fatalf("job status = %s, want pending", job.Status)
	}

	// 运行时心跳上报 mcp 能力后，claim 应返回探测任务。
	client.daemonJSON("POST", "/api/daemon/heartbeat", runtime.Token,
		map[string]any{
			"version":      "test-mcp",
			"capabilities": map[string]bool{"mcp": true},
		}, http.StatusOK, nil)

	var claim daemonClaimResponse
	client.daemonJSON("GET", "/api/daemon/runs/claim?wait=2s", runtime.Token,
		nil, http.StatusOK, &claim)
	if claim.Mode != "mcp_probe" || claim.MCPProbe == nil {
		t.Fatalf("expected mcp_probe, got mode=%s mcp_probe=%v", claim.Mode, claim.MCPProbe)
	}
	if claim.MCPProbe.Command != "npx -y @modelcontextprotocol/server-filesystem /tmp" {
		t.Fatalf("unexpected command: %s", claim.MCPProbe.Command)
	}
	if claim.MCPProbe.Env["API_KEY"] != "secret-123" {
		t.Fatalf("env not decrypted: %+v", claim.MCPProbe.Env)
	}

	// 提交探测结果：两个可用工具。
	client.daemonJSON("POST", "/api/daemon/mcp-probes/"+claim.MCPProbe.JobID+"/result",
		runtime.Token,
		map[string]any{
			"lease_id": claim.LeaseID,
			"tools":    []string{"read_file", "list_directory"},
			"error":    "",
		}, http.StatusOK, nil)

	// 状态应变为 ok，工具落库。
	var probed mcpServersTestResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/mcp-servers",
		nil, "", nil, http.StatusOK, &probed)
	if len(probed.Servers) != 1 {
		t.Fatal("server disappeared after probe")
	}
	server = probed.Servers[0]
	if server.Status != "ok" || len(server.Tools) != 2 {
		t.Fatalf("after probe status=%s tools=%v", server.Status, server.Tools)
	}

	// owner 可以回显密钥，viewer 不可以。
	var secrets struct {
		Env     map[string]string `json:"env"`
		Headers map[string]string `json:"headers"`
	}
	client.do("GET", "/api/workspaces/"+workspace.ID+"/mcp-servers/"+server.ID+"/secrets",
		nil, "", nil, http.StatusOK, &secrets)
	if secrets.Env["API_KEY"] != "secret-123" {
		t.Fatalf("revealed env = %+v", secrets.Env)
	}

	viewer := env.client()
	viewerMe := viewer.register("mcp-viewer@example.com")
	addMember(t, env, workspace.ID, viewerMe.User.ID, "viewer")
	viewer.do("GET", "/api/workspaces/"+workspace.ID+"/mcp-servers/"+server.ID+"/secrets",
		nil, "", nil, http.StatusForbidden, nil)

	// 停用服务器。
	client.do("POST", "/api/workspaces/"+workspace.ID+"/mcp-servers/"+server.ID+"/enabled",
		map[string]any{"enabled": false},
		client.csrf, nil, http.StatusOK, nil)
	var disabled mcpServersTestResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/mcp-servers",
		nil, "", nil, http.StatusOK, &disabled)
	if disabled.Servers[0].Enabled {
		t.Fatalf("server should be disabled after toggle")
	}

	// 跨工作区 404。
	other := env.client()
	other.register("mcp-outsider@example.com")
	other.do("GET", "/api/workspaces/"+workspace.ID+"/mcp-servers",
		nil, "", nil, http.StatusNotFound, nil)
}
