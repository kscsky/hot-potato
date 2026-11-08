package httpapi

import (
	"net/http"
	"testing"
)

func TestProjectsBindDefaultRepositoryAndArchive(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	me := client.register("projects@example.com")
	workspace := client.createWorkspace("Project Lab", "project-lab")

	repository := client.createRepository(workspace.ID, map[string]any{
		"name": "hot-potato", "provider": "local",
		"remote_url": "https://example.com/hot-potato.git", "default_branch": "main",
	})

	var project projectDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/projects",
		map[string]any{"name": "发布项目", "description": "第一版"},
		client.csrf, nil, http.StatusCreated, &project)
	if project.Status != "active" || project.DefaultRepositoryID != nil {
		t.Fatalf("new project = %+v", project)
	}

	var bindings projectRepositoriesResponse
	client.do("PUT", "/api/workspaces/"+workspace.ID+"/projects/"+project.ID+"/repositories",
		map[string]any{
			"repository_ids":        []string{repository.ID},
			"default_repository_id": repository.ID,
		}, client.csrf, nil, http.StatusOK, &bindings)
	if len(bindings.Repositories) != 1 || !bindings.Repositories[0].IsDefault {
		t.Fatalf("project repositories = %+v", bindings.Repositories)
	}

	detail := client.getProject(workspace.ID, project.ID)
	if detail.DefaultRepositoryID == nil || *detail.DefaultRepositoryID != repository.ID {
		t.Fatalf("default repository = %v", detail.DefaultRepositoryID)
	}
	if detail.DefaultRepositoryName != "hot-potato" {
		t.Fatalf("default repository name = %q", detail.DefaultRepositoryName)
	}

	issue := client.createIssue(workspace.ID, createIssueRequest{
		Title: "项目任务", ProjectID: project.ID,
		Turns: []createTurnRequest{
			{HolderKind: "member", HolderID: me.User.ID, Title: "执行"},
		},
	}, nil)
	if issue.Issue.ProjectID == nil || *issue.Issue.ProjectID != project.ID {
		t.Fatalf("issue project = %v", issue.Issue.ProjectID)
	}
	if issue.Issue.RepositoryID == nil || *issue.Issue.RepositoryID != repository.ID {
		t.Fatalf("issue repository = %v, want project default", issue.Issue.RepositoryID)
	}

	counted := client.getProject(workspace.ID, project.ID)
	if counted.IssueCounts.Active != 1 || counted.IssueCounts.Done != 0 {
		t.Fatalf("issue counts = %+v", counted.IssueCounts)
	}

	var projectIssues issueListResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/projects/"+project.ID+"/issues",
		nil, "", nil, http.StatusOK, &projectIssues)
	if len(projectIssues.Issues) != 1 || projectIssues.Issues[0].ID != issue.Issue.ID {
		t.Fatalf("project issues = %+v", projectIssues.Issues)
	}

	var renamed projectDTO
	client.do("PATCH", "/api/workspaces/"+workspace.ID+"/projects/"+project.ID,
		map[string]any{"name": "发布项目 2"}, client.csrf, nil, http.StatusOK, &renamed)
	if renamed.Name != "发布项目 2" {
		t.Fatalf("renamed project = %+v", renamed)
	}

	var archived projectDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/projects/"+project.ID+"/archive",
		nil, client.csrf, nil, http.StatusOK, &archived)
	if archived.Status != "archived" || archived.ArchivedAt == nil {
		t.Fatalf("archived project = %+v", archived)
	}

	conflict := client.do("POST", "/api/workspaces/"+workspace.ID+"/issues",
		createIssueRequest{
			Title: "归档后任务", ProjectID: project.ID,
			Turns: []createTurnRequest{
				{HolderKind: "member", HolderID: me.User.ID, Title: "执行"},
			},
		}, client.csrf, nil, http.StatusConflict, nil)
	if conflict == nil || conflict.Code != "project_archived" {
		t.Fatalf("archived project create = %+v", conflict)
	}

	var listed projectsResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/projects?status=archived",
		nil, "", nil, http.StatusOK, &listed)
	if len(listed.Projects) != 1 || listed.Projects[0].ID != project.ID {
		t.Fatalf("archived project list = %+v", listed.Projects)
	}

	var projectRepos projectRepositoriesResponse
	client.do("GET", "/api/workspaces/"+workspace.ID+"/projects/"+project.ID+"/repositories",
		nil, "", nil, http.StatusOK, &projectRepos)
	if len(projectRepos.Repositories) != 1 || !projectRepos.Repositories[0].IsDefault {
		t.Fatalf("project repositories = %+v", projectRepos.Repositories)
	}

	var restored projectDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/projects/"+project.ID+"/restore",
		nil, client.csrf, nil, http.StatusOK, &restored)
	if restored.Status != "active" || restored.ArchivedAt != nil {
		t.Fatalf("restored project = %+v", restored)
	}
	client.createIssue(workspace.ID, createIssueRequest{
		Title: "恢复后任务", ProjectID: project.ID,
		Turns: []createTurnRequest{
			{HolderKind: "member", HolderID: me.User.ID, Title: "执行"},
		},
	}, nil)
}

func (c *apiClient) getProject(workspaceID, projectID string) projectDTO {
	c.t.Helper()
	var project projectDTO
	c.do("GET", "/api/workspaces/"+workspaceID+"/projects/"+projectID,
		nil, "", nil, http.StatusOK, &project)
	return project
}
