package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"

	"hotpotato/api/internal/domain"
)

const specPath = "../../../../packages/contracts/openapi.yaml"

func loadSpec(t *testing.T) *openapi3.T {
	t.Helper()
	loader := openapi3.NewLoader()
	doc, err := loader.LoadFromFile(specPath)
	if err != nil {
		t.Fatalf("load openapi: %v", err)
	}
	if err := doc.Validate(loader.Context); err != nil {
		t.Fatalf("validate openapi: %v", err)
	}
	return doc
}

func TestOpenAPICoversRoutes(t *testing.T) {
	doc := loadSpec(t)

	routes := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/statusz"},
		{http.MethodGet, "/api/public-config"},
		{http.MethodPost, "/api/auth/register"},
		{http.MethodPost, "/api/auth/login"},
		{http.MethodPost, "/api/auth/logout"},
		{http.MethodPost, "/api/auth/verify-email"},
		{http.MethodPost, "/api/auth/password/forgot"},
		{http.MethodPost, "/api/auth/password/reset"},
		{http.MethodPost, "/api/me/email-verification/resend"},
		{http.MethodGet, "/api/me"},
		{http.MethodPost, "/api/invitations/accept"},
		{http.MethodGet, "/api/account/export"},
		{http.MethodPost, "/api/account/delete"},
		{http.MethodGet, "/api/workspaces"},
		{http.MethodPost, "/api/workspaces"},
		{http.MethodGet, "/api/workspaces/{ws}"},
		{http.MethodGet, "/api/workspaces/{ws}/members"},
		{http.MethodGet, "/api/workspaces/{ws}/invitations"},
		{http.MethodPost, "/api/workspaces/{ws}/invitations"},
		{http.MethodDelete, "/api/workspaces/{ws}/invitations/{id}"},
		{http.MethodGet, "/api/workspaces/{ws}/agents"},
		{http.MethodPost, "/api/workspaces/{ws}/agents"},
		{http.MethodGet, "/api/workspaces/{ws}/agents/{id}"},
		{http.MethodPatch, "/api/workspaces/{ws}/agents/{id}"},
		{http.MethodDelete, "/api/workspaces/{ws}/agents/{id}"},
		{http.MethodGet, "/api/workspaces/{ws}/issues"},
		{http.MethodPost, "/api/workspaces/{ws}/issues"},
		{http.MethodGet, "/api/workspaces/{ws}/issues/{id}"},
		{http.MethodPost, "/api/workspaces/{ws}/issues/{id}/turns/{turn}/pass"},
		{http.MethodPost, "/api/workspaces/{ws}/issues/{id}/turns/{turn}/approve"},
		{http.MethodPost, "/api/workspaces/{ws}/issues/{id}/turns/{turn}/assign"},
		{http.MethodPost, "/api/workspaces/{ws}/issues/{id}/turns/{turn}/skip"},
		{http.MethodGet, "/api/workspaces/{ws}/issues/{id}/events"},
		{http.MethodGet, "/api/workspaces/{ws}/runtimes"},
		{http.MethodPost, "/api/workspaces/{ws}/runtimes"},
		{http.MethodPost, "/api/workspaces/{ws}/runtimes/{runtimeID}/rotate"},
		{http.MethodPost, "/api/workspaces/{ws}/runtimes/{runtimeID}/revoke"},
		{http.MethodDelete, "/api/workspaces/{ws}/runtimes/{runtimeID}"},
		{http.MethodGet, "/api/workspaces/{ws}/issues/{id}/runs"},
		{http.MethodGet, "/api/workspaces/{ws}/runs/{runID}/events"},
		{http.MethodPost, "/api/workspaces/{ws}/runs/{runID}/cancel"},
		{http.MethodGet, "/api/workspaces/{ws}/issues/{id}/comments"},
		{http.MethodPost, "/api/workspaces/{ws}/issues/{id}/comments"},
		{http.MethodPatch, "/api/workspaces/{ws}/issues/{id}/comments/{commentID}"},
		{http.MethodDelete, "/api/workspaces/{ws}/issues/{id}/comments/{commentID}"},
		{http.MethodGet, "/api/workspaces/{ws}/inbox"},
		{http.MethodGet, "/api/workspaces/{ws}/squads"},
		{http.MethodPost, "/api/workspaces/{ws}/squads"},
		{http.MethodGet, "/api/workspaces/{ws}/squads/{id}"},
		{http.MethodPatch, "/api/workspaces/{ws}/squads/{id}"},
		{http.MethodDelete, "/api/workspaces/{ws}/squads/{id}"},
		{http.MethodPut, "/api/workspaces/{ws}/squads/{id}/members"},
		{http.MethodGet, "/api/workspaces/{ws}/playbooks"},
		{http.MethodPost, "/api/workspaces/{ws}/playbooks"},
		{http.MethodGet, "/api/workspaces/{ws}/playbooks/{id}"},
		{http.MethodPut, "/api/workspaces/{ws}/playbooks/{id}"},
		{http.MethodDelete, "/api/workspaces/{ws}/playbooks/{id}"},
		{http.MethodPost, "/api/workspaces/{ws}/playbooks/{id}/dispatch"},
		{http.MethodGet, "/api/workspaces/{ws}/knowledge"},
		{http.MethodPost, "/api/workspaces/{ws}/knowledge"},
		{http.MethodGet, "/api/workspaces/{ws}/knowledge/{id}"},
		{http.MethodPatch, "/api/workspaces/{ws}/knowledge/{id}"},
		{http.MethodPost, "/api/workspaces/{ws}/knowledge/{id}/archive"},
		{http.MethodPost, "/api/workspaces/{ws}/knowledge/deposit"},
		{http.MethodGet, "/api/workspaces/{ws}/runs/{runID}/citations"},
		{http.MethodPatch, "/api/workspaces/{ws}/issues/{id}"},
		{http.MethodGet, "/api/workspaces/{ws}/skills"},
		{http.MethodPost, "/api/workspaces/{ws}/skills"},
		{http.MethodGet, "/api/workspaces/{ws}/skills/{id}"},
		{http.MethodPatch, "/api/workspaces/{ws}/skills/{id}"},
		{http.MethodDelete, "/api/workspaces/{ws}/skills/{id}"},
		{http.MethodGet, "/api/workspaces/{ws}/agents/{id}/skills"},
		{http.MethodPut, "/api/workspaces/{ws}/agents/{id}/skills"},
		{http.MethodGet, "/api/workspaces/{ws}/autopilots"},
		{http.MethodPost, "/api/workspaces/{ws}/autopilots"},
		{http.MethodPatch, "/api/workspaces/{ws}/autopilots/{id}"},
		{http.MethodDelete, "/api/workspaces/{ws}/autopilots/{id}"},
		{http.MethodPost, "/api/workspaces/{ws}/autopilots/{id}/run"},
		{http.MethodPost, "/api/workspaces/{ws}/autopilots/{id}/pause"},
		{http.MethodGet, "/api/workspaces/{ws}/integrations"},
		{http.MethodPost, "/api/workspaces/{ws}/integrations"},
		{http.MethodPatch, "/api/workspaces/{ws}/integrations/{id}"},
		{http.MethodDelete, "/api/workspaces/{ws}/integrations/{id}"},
		{http.MethodGet, "/api/workspaces/{ws}/issues/{id}/links"},
		{http.MethodPost, "/api/workspaces/{ws}/issues/{id}/links"},
		{http.MethodDelete, "/api/workspaces/{ws}/issues/{id}/links/{linkID}"},
		{http.MethodGet, "/api/workspaces/{ws}/repositories"},
		{http.MethodPost, "/api/workspaces/{ws}/repositories"},
		{http.MethodGet, "/api/workspaces/{ws}/repositories/{id}"},
		{http.MethodPatch, "/api/workspaces/{ws}/repositories/{id}"},
		{http.MethodDelete, "/api/workspaces/{ws}/repositories/{id}"},
		{http.MethodGet, "/api/workspaces/{ws}/repositories/{id}/status"},
		{http.MethodGet, "/api/workspaces/{ws}/issues/{id}/artifacts"},
		{http.MethodGet, "/api/workspaces/{ws}/artifacts/{artifactID}/download"},
		{http.MethodGet, "/api/workspaces/{ws}/artifacts/{artifactID}/diff"},
		{http.MethodGet, "/api/workspaces/{ws}/issues/{id}/attachments"},
		{http.MethodPost, "/api/workspaces/{ws}/issues/{id}/attachments"},
		{http.MethodGet, "/api/workspaces/{ws}/attachments/{attachmentID}/download"},
		{http.MethodPost, "/api/daemon/runs/{runID}/artifacts"},
		{http.MethodGet, "/api/me/notifications"},
		{http.MethodPost, "/api/me/notifications/{id}/read"},
		{http.MethodPost, "/api/me/notifications/read-all"},
		{http.MethodGet, "/api/me/events"},
		{http.MethodPost, "/api/daemon/heartbeat"},
		{http.MethodGet, "/api/daemon/runs/claim"},
		{http.MethodPost, "/api/daemon/runs/{runID}/heartbeat"},
		{http.MethodPost, "/api/daemon/runs/{runID}/events"},
		{http.MethodPost, "/api/daemon/runs/{runID}/complete"},
		{http.MethodPost, "/api/daemon/runs/{runID}/fail"},
		{http.MethodPost, "/api/daemon/runs/{runID}/comments"},
	}

	documented := map[string]bool{}
	for path, item := range doc.Paths.Map() {
		for method := range item.Operations() {
			documented[method+" "+path] = true
		}
	}

	for _, route := range routes {
		item := doc.Paths.Find(route.path)
		if item == nil {
			t.Errorf("openapi is missing path %s", route.path)
			continue
		}
		if item.GetOperation(route.method) == nil {
			t.Errorf("openapi is missing %s %s", route.method, route.path)
		}
		if !documented[route.method+" "+route.path] {
			t.Errorf("openapi operation not enumerated: %s %s", route.method, route.path)
		}
	}

	if len(documented) != len(routes) {
		t.Errorf("openapi documents %d operations, router exposes %d", len(documented), len(routes))
	}
}

func TestOpenAPIResponseSamples(t *testing.T) {
	doc := loadSpec(t)
	now := time.Now().UTC().Truncate(time.Second)

	validate := func(schemaName string, value any) {
		t.Helper()
		ref := doc.Components.Schemas[schemaName]
		if ref == nil || ref.Value == nil {
			t.Fatalf("missing schema %s", schemaName)
		}
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		var generic any
		if err := json.Unmarshal(raw, &generic); err != nil {
			t.Fatal(err)
		}
		if err := ref.Value.VisitJSON(generic); err != nil {
			t.Errorf("%s does not match the contract: %v", schemaName, err)
		}
	}

	validate("MeResponse", meResponse{
		User: userDTO{
			ID: "u1", Email: "a@example.com", DisplayName: "Ada",
			EmailVerified: true, CreatedAt: now,
		},
		Memberships: []membershipDTO{{
			WorkspaceID: "w1", WorkspaceName: "Spud Lab", WorkspaceSlug: "spud-lab", Role: "owner",
		}},
		CSRFToken: "token",
	})
	validate("Workspace", workspaceDTO{
		ID: "w1", Name: "Spud Lab", Slug: "spud-lab", Role: "owner", CreatedAt: now,
	})
	ownerID := "u1"
	validate("Agent", agentDTO{
		ID: "a1", Name: "Mash", Color: "potato", Initials: "M", Instructions: "",
		Enabled: true, RuntimeID: nil, RuntimeName: "", RuntimeOnline: false,
		ExecutionMode: "mock", OwnerUserID: &ownerID, UsageCount: 0,
		CreatedAt: now, UpdatedAt: now,
	})
	validate("Runtime", runtimeDTO{
		ID: "rt1", Name: "本机", Status: "online", Online: true, Version: "test",
		CreatedAt: now, AgentCount: 1, Capabilities: map[string]bool{},
	})
	agentID := "a1"
	validate("Squad", squadDTO{
		ID: "sq1", Name: "发布小队", Description: "", CreatedAt: now, UpdatedAt: now,
		Members: []squadMemberDTO{{
			UserID: "u1", DisplayName: "Ada", AgentID: &agentID,
			AgentName: "Mash", AgentColor: "potato",
		}},
	})
	squadID := "sq1"
	validate("Playbook", playbookDTO{
		ID: "pb1", SquadID: &squadID, SquadName: "发布小队",
		Name: "发布路线", Description: "", Version: 1,
		CreatedAt: now, UpdatedAt: now,
		Steps: []playbookStepDTO{{
			ID: "ps1", Position: 1, Title: "起草", Brief: "",
			AssigneeKind: "agent", AssigneeID: "a1", AssigneeName: "Mash",
		}},
	})
	validate("Repository", toRepositoryDTO(domain.Repository{
		ID: "repo1", Name: "hot-potato", Provider: "local",
		DefaultBranch: "main", ExecutionMode: "worktree", CreatedAt: now,
	}))
	validate("Run", runDTO{
		ID: "r1", IssueID: "i1", TurnID: "t1", AgentID: "a1", RuntimeID: nil,
		RuntimeName: "", Status: "queued", Attempt: 1, MaxAttempts: 2,
		SandboxKind: "none", SandboxRef: "", CreatedAt: now,
	})
	validate("Artifact", toArtifactDTO(domain.Artifact{
		ID: "art1", RunID: "r1", IssueID: "i1", Kind: "diff", Name: "issue.diff",
		MimeType: "text/x-diff", SizeBytes: 12, SHA256: "abc", CreatedAt: now,
	}))
	lineNumber := 1
	validate("ArtifactDiff", artifactDiffDTO{
		ArtifactID: "art1",
		Truncated:  false,
		Lines: []artifactDiffLineDTO{{
			Kind: "add", Text: "hello", OldLine: nil, NewLine: &lineNumber,
		}},
	})
	validate("Attachment", toAttachmentDTO(domain.Attachment{
		ID: "att1", IssueID: "i1", Name: "notes.txt", MimeType: "text/plain",
		SizeBytes: 5, SHA256: "def", CreatedAt: now,
	}))
	validate("RunEventsResponse", runEventsResponse{
		Events: []runEventDTO{{
			ID: 1, Seq: 1, Kind: "stdout", Content: "日志", Payload: map[string]any{}, CreatedAt: now,
		}},
		NextAfter: 1,
	})
	validate("ErrorBody", ErrorBody{
		Code: "validation_failed", Message: "Check the fields.", Fields: map[string]string{"email": "Required"}, RequestID: "req_1",
	})

	handoff := handoffDTO{
		ID: "h1", TurnID: "t1", AuthorKind: "agent", AuthorID: "a1",
		Summary: "Delivered.", NextBrief: "", OpenQuestions: []string{}, CreatedAt: now,
	}
	turn := turnDTO{
		ID: "t1", Position: 1, Title: "Draft", Brief: "", HolderKind: "agent", HolderID: "a1",
		HolderLabel: "Mash", HolderColor: "potato", State: "review",
		WaitingReason: nil, StartedAt: &now, CompletedAt: nil, Handoff: &handoff,
	}
	validate("IssueDetail", issueDetailDTO{
		Issue: issueDTO{
			ID: "i1", WorkspaceID: "w1", Title: "Release", Description: "",
			Status: "active", CreatedBy: "u1", CreatedAt: now, UpdatedAt: now,
		},
		Turns:         []turnDTO{turn},
		CurrentTurnID: &turn.ID,
		LatestHandoff: &handoff,
		Activities: []activityDTO{{
			ID: "act1", ActorKind: "member", ActorLabel: "Ada", Verb: "issue.created",
			Payload: map[string]any{"issue_id": "i1"}, CreatedAt: now,
		}},
	})

	validate("IssueListResponse", issueListResponse{
		Issues: []issueSummaryDTO{{
			ID: "i1", Title: "Release", Status: "done", CreatedAt: now, UpdatedAt: now,
			TurnCount: 2, DoneCount: 2, CurrentTurn: nil,
		}},
		NextCursor: nil,
	})
}
