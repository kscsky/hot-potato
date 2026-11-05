package httpapi

import (
	"net/http"
	"testing"
)

type testSquadMember struct {
	UserID      string  `json:"user_id"`
	DisplayName string  `json:"display_name"`
	AgentID     *string `json:"agent_id"`
	AgentName   string  `json:"agent_name"`
	AgentColor  string  `json:"agent_color"`
}

type testSquad struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Members []testSquadMember `json:"members"`
}

type testSquadList struct {
	Squads []testSquad `json:"squads"`
}

type testPlaybookStep struct {
	Position     int    `json:"position"`
	Title        string `json:"title"`
	Brief        string `json:"brief"`
	AssigneeKind string `json:"assignee_kind"`
	AssigneeID   string `json:"assignee_id"`
	AssigneeName string `json:"assignee_name"`
}

type testPlaybook struct {
	ID        string             `json:"id"`
	SquadID   *string            `json:"squad_id"`
	SquadName string             `json:"squad_name"`
	Name      string             `json:"name"`
	Version   int                `json:"version"`
	Steps     []testPlaybookStep `json:"steps"`
}

type testPlaybookList struct {
	Playbooks []testPlaybook `json:"playbooks"`
}

func TestViewerCanReadButNotMutate(t *testing.T) {
	env := newTestEnv(t)
	owner := env.client()
	ownerMe := owner.register("viewer-owner@example.com")
	workspace := owner.createWorkspace("Viewer Lab", "viewer-lab")

	viewer := env.client()
	viewerMe := viewer.register("viewer@example.com")
	addMember(t, env, workspace.ID, viewerMe.User.ID, "viewer")

	owner.do("POST", "/api/workspaces/"+workspace.ID+"/invitations",
		map[string]any{"email": "viewer-invite@example.com", "role": "viewer"},
		owner.csrf, nil, http.StatusCreated, nil)
	issue := owner.createIssue(workspace.ID, createIssueRequest{
		Title: "观察者可以评论",
		Turns: []createTurnRequest{{
			HolderKind: "member", HolderID: ownerMe.User.ID, Title: "处理",
		}},
	}, nil)
	viewer.do("GET", "/api/workspaces/"+workspace.ID+"/issues",
		nil, "", nil, http.StatusOK, nil)
	viewer.do("POST", "/api/workspaces/"+workspace.ID+"/issues/"+issue.Issue.ID+"/comments",
		map[string]any{"body": "观察者的上下文补充"}, viewer.csrf, nil, http.StatusCreated, nil)
	denied := viewer.do("POST", "/api/workspaces/"+workspace.ID+"/issues",
		map[string]any{"title": "观察者不能创建"}, viewer.csrf, nil, http.StatusForbidden, nil)
	if denied == nil || denied.Code != "viewer_read_only" {
		t.Fatalf("viewer create issue = %+v", denied)
	}
	denied = viewer.do("POST", "/api/workspaces/"+workspace.ID+"/squads",
		map[string]any{"name": "观察者不能创建"}, viewer.csrf, nil, http.StatusForbidden, nil)
	if denied == nil || denied.Code != "viewer_read_only" {
		t.Fatalf("viewer create squad = %+v", denied)
	}
}

func TestSquadMembershipAndPermissions(t *testing.T) {
	env := newTestEnv(t)
	owner := env.client()
	owner.register("squad-owner@example.com")
	workspace := owner.createWorkspace("Squad Lab", "squad-lab")

	member := env.client()
	memberMe := member.register("squad-member@example.com")
	addMember(t, env, workspace.ID, memberMe.User.ID, "member")
	agent := owner.createAgentFor(workspace.ID, "Borrowed Bot", memberMe.User.ID)

	var squad testSquad
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/squads",
		map[string]any{"name": "发布小队", "description": "负责发布"},
		owner.csrf, nil, http.StatusCreated, &squad)
	if squad.Name != "发布小队" || len(squad.Members) != 0 {
		t.Fatalf("created squad = %+v", squad)
	}

	var bound testSquad
	owner.do("PUT", "/api/workspaces/"+workspace.ID+"/squads/"+squad.ID+"/members",
		map[string]any{"members": []map[string]any{
			{"user_id": memberMe.User.ID, "agent_id": agent.ID},
		}}, owner.csrf, nil, http.StatusOK, &bound)
	if len(bound.Members) != 1 || bound.Members[0].UserID != memberMe.User.ID ||
		bound.Members[0].AgentName != "Borrowed Bot" {
		t.Fatalf("bound members = %+v", bound.Members)
	}

	var listed testSquadList
	member.do("GET", "/api/workspaces/"+workspace.ID+"/squads",
		nil, "", nil, http.StatusOK, &listed)
	if len(listed.Squads) != 1 || len(listed.Squads[0].Members) != 1 {
		t.Fatalf("member squad list = %+v", listed.Squads)
	}

	forbidden := member.do("POST", "/api/workspaces/"+workspace.ID+"/squads",
		map[string]any{"name": "Hijack"}, member.csrf, nil, http.StatusForbidden, nil)
	if forbidden == nil || forbidden.Code != "forbidden" {
		t.Fatalf("member create squad = %+v", forbidden)
	}

	other := env.client()
	other.register("squad-other@example.com")
	otherWorkspace := other.createWorkspace("Other Lab", "other-lab")
	otherAgent := other.createAgent(otherWorkspace.ID, "Foreign Bot")

	crossUser := owner.do("PUT", "/api/workspaces/"+workspace.ID+"/squads/"+squad.ID+"/members",
		map[string]any{"members": []map[string]any{
			{"user_id": otherWorkspace.ID},
		}}, owner.csrf, nil, http.StatusBadRequest, nil)
	if crossUser == nil || crossUser.Fields["members[0].user_id"] == "" {
		t.Fatalf("cross-workspace user = %+v", crossUser)
	}
	crossAgent := owner.do("PUT", "/api/workspaces/"+workspace.ID+"/squads/"+squad.ID+"/members",
		map[string]any{"members": []map[string]any{
			{"user_id": memberMe.User.ID, "agent_id": otherAgent.ID},
		}}, owner.csrf, nil, http.StatusBadRequest, nil)
	if crossAgent == nil || crossAgent.Fields["members[0].agent_id"] == "" {
		t.Fatalf("cross-workspace agent = %+v", crossAgent)
	}
	ownerAgent := owner.createAgent(workspace.ID, "Owner Only Bot")
	wrongOwner := owner.do("PUT", "/api/workspaces/"+workspace.ID+"/squads/"+squad.ID+"/members",
		map[string]any{"members": []map[string]any{
			{"user_id": memberMe.User.ID, "agent_id": ownerAgent.ID},
		}}, owner.csrf, nil, http.StatusBadRequest, nil)
	if wrongOwner == nil || wrongOwner.Fields["members[0].agent_id"] == "" {
		t.Fatalf("non-member-owned agent = %+v", wrongOwner)
	}

	owner.do("DELETE", "/api/workspaces/"+workspace.ID+"/squads/"+squad.ID,
		nil, owner.csrf, nil, http.StatusOK, nil)
	owner.do("GET", "/api/workspaces/"+workspace.ID+"/squads/"+squad.ID,
		nil, "", nil, http.StatusNotFound, nil)
}

func TestPlaybookSnapshotAndNoAgentDispatch(t *testing.T) {
	env := newTestEnv(t)
	owner := env.client()
	owner.register("playbook-owner@example.com")
	workspace := owner.createWorkspace("Playbook Lab", "playbook-lab")

	member := env.client()
	memberMe := member.register("playbook-member@example.com")
	addMember(t, env, workspace.ID, memberMe.User.ID, "member")
	agent := owner.createAgentFor(workspace.ID, "Playbook Bot", memberMe.User.ID)

	var squad testSquad
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/squads",
		map[string]any{"name": "派发小队"}, owner.csrf, nil, http.StatusCreated, &squad)
	owner.do("PUT", "/api/workspaces/"+workspace.ID+"/squads/"+squad.ID+"/members",
		map[string]any{"members": []map[string]any{{
			"user_id": memberMe.User.ID, "agent_id": agent.ID,
		}}}, owner.csrf, nil, http.StatusOK, nil)

	var playbook testPlaybook
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/playbooks", map[string]any{
		"name": "发布路线", "squad_id": squad.ID,
		"steps": []map[string]any{
			{"title": "起草", "brief": "写下初稿", "assignee_kind": "squad_member", "assignee_id": memberMe.User.ID},
			{"title": "复核", "brief": "", "assignee_kind": "agent", "assignee_id": agent.ID},
			{"title": "定稿", "brief": "", "assignee_kind": "user", "assignee_id": memberMe.User.ID},
		},
	}, owner.csrf, nil, http.StatusCreated, &playbook)
	if playbook.Version != 1 || len(playbook.Steps) != 3 || playbook.SquadName != "派发小队" {
		t.Fatalf("created playbook = %+v", playbook)
	}

	forbidden := member.do("POST", "/api/workspaces/"+workspace.ID+"/playbooks",
		map[string]any{"name": "no"}, member.csrf, nil, http.StatusForbidden, nil)
	if forbidden == nil || forbidden.Code != "forbidden" {
		t.Fatalf("member create playbook = %+v", forbidden)
	}

	var dispatched issueDetailDTO
	member.do("POST", "/api/workspaces/"+workspace.ID+"/playbooks/"+playbook.ID+"/dispatch",
		map[string]any{"title": "首期发布"}, member.csrf, nil, http.StatusCreated, &dispatched)
	if dispatched.Issue.PlaybookID == nil || *dispatched.Issue.PlaybookID != playbook.ID {
		t.Fatalf("issue playbook = %+v", dispatched.Issue)
	}
	if dispatched.Issue.PlaybookVersion != 1 || dispatched.Issue.PlaybookName != "发布路线" ||
		dispatched.Issue.SquadName != "派发小队" {
		t.Fatalf("issue source = %+v", dispatched.Issue)
	}
	if len(dispatched.Turns) != 3 {
		t.Fatalf("dispatched turns = %+v", dispatched.Turns)
	}
	if dispatched.Turns[0].HolderKind != "agent" || dispatched.Turns[0].HolderID != agent.ID {
		t.Fatalf("squad member turn holder = %+v", dispatched.Turns[0])
	}
	if dispatched.Turns[2].HolderKind != "member" || dispatched.Turns[2].HolderID != memberMe.User.ID {
		t.Fatalf("user turn holder = %+v", dispatched.Turns[2])
	}

	var updated testPlaybook
	owner.do("PUT", "/api/workspaces/"+workspace.ID+"/playbooks/"+playbook.ID, map[string]any{
		"name": "发布路线 v2", "squad_id": squad.ID,
		"steps": []map[string]any{
			{"title": "新起草", "brief": "新说明", "assignee_kind": "agent", "assignee_id": agent.ID},
		},
	}, owner.csrf, nil, http.StatusOK, &updated)
	if updated.Version != 2 || len(updated.Steps) != 1 || updated.Steps[0].Title != "新起草" {
		t.Fatalf("updated playbook = %+v", updated)
	}

	unchanged := owner.getIssue(workspace.ID, dispatched.Issue.ID)
	if unchanged.Issue.PlaybookVersion != 1 ||
		unchanged.Turns[0].Title != "起草" || unchanged.Turns[0].Brief != "写下初稿" {
		t.Fatalf("dispatched snapshot changed: %+v", unchanged)
	}

	var redispatched issueDetailDTO
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/playbooks/"+playbook.ID+"/dispatch",
		map[string]any{"title": "第二期发布"}, owner.csrf, nil, http.StatusCreated, &redispatched)
	if redispatched.Issue.PlaybookVersion != 2 || len(redispatched.Turns) != 1 ||
		redispatched.Turns[0].Title != "新起草" {
		t.Fatalf("redispatched = %+v", redispatched)
	}

	// 成员没有借用 Agent 时，派发后的回合停在 no_agent；改派后可以继续。
	var emptySquad testSquad
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/squads",
		map[string]any{"name": "空手小队"}, owner.csrf, nil, http.StatusCreated, &emptySquad)
	owner.do("PUT", "/api/workspaces/"+workspace.ID+"/squads/"+emptySquad.ID+"/members",
		map[string]any{"members": []map[string]any{{"user_id": memberMe.User.ID}}},
		owner.csrf, nil, http.StatusOK, nil)
	var emptyPlaybook testPlaybook
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/playbooks", map[string]any{
		"name": "空手路线", "squad_id": emptySquad.ID,
		"steps": []map[string]any{
			{"title": "接手", "assignee_kind": "squad_member", "assignee_id": memberMe.User.ID},
		},
	}, owner.csrf, nil, http.StatusCreated, &emptyPlaybook)

	var waiting issueDetailDTO
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/playbooks/"+emptyPlaybook.ID+"/dispatch",
		map[string]any{"title": "空手任务"}, owner.csrf, nil, http.StatusCreated, &waiting)
	if waiting.Turns[0].State != "waiting" || waiting.Turns[0].WaitingReason == nil ||
		*waiting.Turns[0].WaitingReason != "no_agent" {
		t.Fatalf("empty squad turn = %+v", waiting.Turns[0])
	}

	assigned := owner.assign(workspace.ID, waiting.Issue.ID, waiting.Turns[0].ID, assignRequest{
		HolderKind: "agent", HolderID: agent.ID,
	})
	if assigned.Turns[0].State != "running" && assigned.Turns[0].State != "ready" {
		t.Fatalf("assigned turn = %+v", assigned.Turns[0])
	}
}
