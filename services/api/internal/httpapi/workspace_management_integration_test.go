package httpapi

import (
	"net/http"
	"testing"
)

func TestWorkspaceUpdatesMemberRolesAndDeletion(t *testing.T) {
	env := newTestEnv(t)
	owner := env.client()
	ownerMe := owner.register("owner-mgmt@example.com")
	workspace := owner.createWorkspace("Management Lab", "management-lab")

	var renamed workspaceDTO
	owner.do("PATCH", "/api/workspaces/"+workspace.ID,
		map[string]any{"name": "Management Lab 2"}, owner.csrf, nil, http.StatusOK, &renamed)
	if renamed.Name != "Management Lab 2" {
		t.Fatalf("renamed workspace = %+v", renamed)
	}

	invitee := env.client()
	invitee.register("member-mgmt@example.com")
	var invitation createInvitationResponse
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/invitations",
		map[string]any{"email": "member-mgmt@example.com", "role": "member"},
		owner.csrf, nil, http.StatusCreated, &invitation)
	acceptToken := tokenFromURL(t, invitation.DevAcceptURL)
	invitee.do("POST", "/api/invitations/accept",
		map[string]any{"token": acceptToken}, invitee.csrf, nil, http.StatusOK, nil)

	var members membersResponse
	owner.do("GET", "/api/workspaces/"+workspace.ID+"/members",
		nil, "", nil, http.StatusOK, &members)
	var inviteeID string
	for _, member := range members.Members {
		if member.Email == "member-mgmt@example.com" {
			inviteeID = member.UserID
		}
	}
	if inviteeID == "" {
		t.Fatalf("members = %+v", members.Members)
	}

	owner.do("PATCH", "/api/workspaces/"+workspace.ID+"/members/"+inviteeID,
		map[string]any{"role": "admin"}, owner.csrf, nil, http.StatusOK, nil)
	owner.do("GET", "/api/workspaces/"+workspace.ID+"/members",
		nil, "", nil, http.StatusOK, &members)
	foundAdmin := false
	for _, member := range members.Members {
		if member.UserID == inviteeID && member.Role == "admin" {
			foundAdmin = true
		}
	}
	if !foundAdmin {
		t.Fatalf("member role not updated: %+v", members.Members)
	}

	lastOwner := owner.do("PATCH", "/api/workspaces/"+workspace.ID+"/members/"+ownerMe.User.ID,
		map[string]any{"role": "member"}, owner.csrf, nil, http.StatusConflict, nil)
	if lastOwner == nil || lastOwner.Code != "last_owner" {
		t.Fatalf("last owner = %+v", lastOwner)
	}

	owner.do("DELETE", "/api/workspaces/"+workspace.ID+"/members/"+inviteeID,
		nil, owner.csrf, nil, http.StatusOK, nil)
	owner.do("GET", "/api/workspaces/"+workspace.ID+"/members",
		nil, "", nil, http.StatusOK, &members)
	if len(members.Members) != 1 {
		t.Fatalf("members after removal = %+v", members.Members)
	}

	wrong := owner.do("DELETE", "/api/workspaces/"+workspace.ID,
		map[string]any{"confirm_slug": "wrong"}, owner.csrf, nil, http.StatusBadRequest, nil)
	if wrong == nil || wrong.Code != "validation_failed" {
		t.Fatalf("wrong confirmation = %+v", wrong)
	}
	owner.do("DELETE", "/api/workspaces/"+workspace.ID,
		map[string]any{"confirm_slug": "management-lab"}, owner.csrf, nil, http.StatusOK, nil)
	owner.do("GET", "/api/workspaces/"+workspace.ID,
		nil, "", nil, http.StatusNotFound, nil)
}
