package httpapi

import (
	"context"
	"net/http"
	"testing"

	"hotpotato/api/internal/config"
	"hotpotato/api/internal/service"
)

func TestAutoVerifyEmailsSkipsVerification(t *testing.T) {
	env := newTestEnvWithConfig(t, func(cfg *config.Config) {
		cfg.AutoVerifyEmails = true
	})
	client := env.client()
	me := client.registerUnverified("auto-verify@example.com")
	if !me.User.EmailVerified {
		t.Fatal("auto-verified registration should return verified email")
	}
	if me.DevVerificationURL != "" {
		t.Fatal("auto-verified registration must not expose a verification link")
	}
	if len(me.Memberships) != 1 ||
		me.Memberships[0].WorkspaceName != "Test User" ||
		me.Memberships[0].WorkspaceSlug != "auto-verify" {
		t.Fatalf("registration workspace = %+v", me.Memberships)
	}

	workspace := client.createWorkspace("Auto Lab", "auto-lab")
	client.do("POST", "/api/workspaces/"+workspace.ID+"/agents", map[string]any{
		"name": "Allowed",
	}, client.csrf, nil, http.StatusCreated, nil)

	resent := client.do("POST", "/api/me/email-verification/resend", nil, client.csrf, nil, http.StatusConflict, nil)
	if resent == nil || resent.Code != "already_verified" {
		t.Fatalf("resend after auto verification = %+v", resent)
	}
}

func TestEmailVerificationGateAndTokenReplay(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	me := client.registerUnverified("verify@example.com")
	workspace := client.createWorkspace("Verify Lab", "verify-lab")

	forbidden := client.do("POST", "/api/workspaces/"+workspace.ID+"/agents", map[string]any{
		"name": "Blocked",
	}, client.csrf, nil, http.StatusForbidden, nil)
	if forbidden == nil || forbidden.Code != "email_not_verified" {
		t.Fatalf("unverified agent error = %+v", forbidden)
	}
	forbidden = client.do("POST", "/api/workspaces/"+workspace.ID+"/runtimes", map[string]any{
		"name": "Blocked Runtime",
	}, client.csrf, nil, http.StatusForbidden, nil)
	if forbidden == nil || forbidden.Code != "email_not_verified" {
		t.Fatalf("unverified runtime error = %+v", forbidden)
	}

	token := tokenFromURL(t, me.DevVerificationURL)
	client.verifyEmailToken(token)

	var agent agentDTO
	client.do("POST", "/api/workspaces/"+workspace.ID+"/agents", map[string]any{
		"name": "Allowed",
	}, client.csrf, nil, http.StatusCreated, &agent)

	status, envelope := client.raw("POST", "/api/auth/verify-email", map[string]any{
		"token": token,
	}, "", nil)
	if status != http.StatusBadRequest || envelope.Error == nil || envelope.Error.Code != "invalid_token" {
		t.Fatalf("verification replay = %d %+v", status, envelope.Error)
	}

	var current meResponse
	client.do("GET", "/api/me", nil, "", nil, http.StatusOK, &current)
	if !current.User.EmailVerified {
		t.Fatal("email_verified should be true after verification")
	}

	resent := client.do("POST", "/api/me/email-verification/resend", nil, client.csrf, nil, http.StatusConflict, nil)
	if resent == nil || resent.Code != "already_verified" {
		t.Fatalf("resend after verification = %+v", resent)
	}
}

func TestPasswordResetRevokesSessionsAndRejectsReplay(t *testing.T) {
	env := newTestEnv(t)
	client := env.client()
	client.register("reset@example.com")

	var forgot forgotPasswordResponse
	client.do("POST", "/api/auth/password/forgot", map[string]any{
		"email": "reset@example.com",
	}, "", nil, http.StatusOK, &forgot)
	if forgot.DevResetURL == "" {
		t.Fatal("development reset link missing")
	}
	token := tokenFromURL(t, forgot.DevResetURL)

	client.do("POST", "/api/auth/password/reset", map[string]any{
		"token": token, "password": "brand-new-pass-1",
	}, "", nil, http.StatusOK, nil)

	client.do("GET", "/api/me", nil, "", nil, http.StatusUnauthorized, nil)

	login := env.client()
	old := login.do("POST", "/api/auth/login", map[string]any{
		"email": "reset@example.com", "password": "correct-horse-1",
	}, "", nil, http.StatusUnauthorized, nil)
	if old == nil || old.Code != "invalid_credentials" {
		t.Fatalf("old password login = %+v", old)
	}

	status, envelope := login.raw("POST", "/api/auth/password/reset", map[string]any{
		"token": token, "password": "another-pass-1",
	}, "", nil)
	if status != http.StatusBadRequest || envelope.Error == nil || envelope.Error.Code != "invalid_token" {
		t.Fatalf("reset replay = %d %+v", status, envelope.Error)
	}

	var me meResponse
	login.do("POST", "/api/auth/login", map[string]any{
		"email": "reset@example.com", "password": "brand-new-pass-1",
	}, "", nil, http.StatusOK, &me)
	if len(me.Memberships) != 1 || me.Memberships[0].WorkspaceSlug != "reset" {
		t.Fatalf("unexpected memberships: %+v", me.Memberships)
	}

	var unknown forgotPasswordResponse
	login.do("POST", "/api/auth/password/forgot", map[string]any{
		"email": "missing@example.com",
	}, "", nil, http.StatusOK, &unknown)
	if unknown.DevResetURL != "" {
		t.Fatal("unknown address must not receive a reset link")
	}
}

func TestInvitationLifecycle(t *testing.T) {
	env := newTestEnv(t)
	owner := env.client()
	owner.register("owner@example.com")
	workspace := owner.createWorkspace("Invite Lab", "invite-lab")

	invitee := env.client()
	inviteeMe := invitee.register("invitee@example.com")

	var created createInvitationResponse
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/invitations", map[string]any{
		"email": "invitee@example.com", "role": "member",
	}, owner.csrf, nil, http.StatusCreated, &created)
	if created.DevAcceptURL == "" {
		t.Fatal("development invitation link missing")
	}
	acceptToken := tokenFromURL(t, created.DevAcceptURL)

	duplicate := owner.do("POST", "/api/workspaces/"+workspace.ID+"/invitations", map[string]any{
		"email": "invitee@example.com", "role": "member",
	}, owner.csrf, nil, http.StatusConflict, nil)
	if duplicate == nil || duplicate.Code != "invitation_pending" {
		t.Fatalf("duplicate invitation = %+v", duplicate)
	}

	var pending invitationsResponse
	owner.do("GET", "/api/workspaces/"+workspace.ID+"/invitations", nil, "", nil, http.StatusOK, &pending)
	if len(pending.Invitations) != 1 || pending.Invitations[0].Email != "invitee@example.com" {
		t.Fatalf("pending invitations = %+v", pending.Invitations)
	}

	stranger := env.client()
	stranger.register("stranger@example.com")
	mismatch := stranger.do("POST", "/api/invitations/accept", map[string]any{
		"token": acceptToken,
	}, stranger.csrf, nil, http.StatusForbidden, nil)
	if mismatch == nil || mismatch.Code != "invitation_email_mismatch" {
		t.Fatalf("email mismatch = %+v", mismatch)
	}

	var joined workspaceDTO
	invitee.do("POST", "/api/invitations/accept", map[string]any{
		"token": acceptToken,
	}, invitee.csrf, nil, http.StatusOK, &joined)
	if joined.ID != workspace.ID || joined.Role != "member" {
		t.Fatalf("joined workspace = %+v", joined)
	}

	var members membersResponse
	owner.do("GET", "/api/workspaces/"+workspace.ID+"/members", nil, "", nil, http.StatusOK, &members)
	if len(members.Members) != 2 {
		t.Fatalf("members = %+v", members.Members)
	}

	status, envelope := invitee.raw("POST", "/api/invitations/accept", map[string]any{
		"token": acceptToken,
	}, invitee.csrf, nil)
	if status != http.StatusBadRequest || envelope.Error == nil || envelope.Error.Code != "invalid_invitation" {
		t.Fatalf("invitation replay = %d %+v", status, envelope.Error)
	}

	forbidden := invitee.do("POST", "/api/workspaces/"+workspace.ID+"/invitations", map[string]any{
		"email": "someone@example.com",
	}, invitee.csrf, nil, http.StatusForbidden, nil)
	if forbidden == nil || forbidden.Code != "forbidden" {
		t.Fatalf("non-admin invitation = %+v", forbidden)
	}

	var second createInvitationResponse
	owner.do("POST", "/api/workspaces/"+workspace.ID+"/invitations", map[string]any{
		"email": "revoked@example.com",
	}, owner.csrf, nil, http.StatusCreated, &second)
	owner.do("DELETE", "/api/workspaces/"+workspace.ID+"/invitations/"+second.Invitation.ID,
		nil, owner.csrf, nil, http.StatusOK, nil)

	revokedToken := tokenFromURL(t, second.DevAcceptURL)
	revokedUser := env.client()
	revokedUser.register("revoked@example.com")
	revoked := revokedUser.do("POST", "/api/invitations/accept", map[string]any{
		"token": revokedToken,
	}, revokedUser.csrf, nil, http.StatusBadRequest, nil)
	if revoked == nil || revoked.Code != "invalid_invitation" {
		t.Fatalf("revoked invitation = %+v", revoked)
	}

	_ = inviteeMe
}

func TestAccountExportAndDeletionTransfer(t *testing.T) {
	env := newTestEnv(t)
	owner := env.client()
	owner.register("keep@example.com")
	shared := owner.createWorkspace("Shared Lab", "shared-lab")

	member := env.client()
	memberMe := member.register("leaver@example.com")
	var invitation createInvitationResponse
	owner.do("POST", "/api/workspaces/"+shared.ID+"/invitations", map[string]any{
		"email": "leaver@example.com", "role": "admin",
	}, owner.csrf, nil, http.StatusCreated, &invitation)
	member.do("POST", "/api/invitations/accept", map[string]any{
		"token": tokenFromURL(t, invitation.DevAcceptURL),
	}, member.csrf, nil, http.StatusOK, nil)

	issue := member.createIssue(shared.ID, createIssueRequest{
		Title: "Work that must survive",
		Turns: []createTurnRequest{{HolderKind: "member", HolderID: memberMe.User.ID, Title: "Own it"}},
	}, nil)

	sole := member.createWorkspace("Solo Lab", "solo-lab")

	var export service.DataExport
	member.do("GET", "/api/account/export", nil, "", nil, http.StatusOK, &export)
	if export.User.Email != "leaver@example.com" {
		t.Fatalf("export user = %+v", export.User)
	}
	if len(export.Memberships) != 3 {
		t.Fatalf("export memberships = %+v", export.Memberships)
	}
	foundIssue := false
	for _, item := range export.CreatedIssues {
		if item.ID == issue.Issue.ID {
			foundIssue = true
		}
	}
	if !foundIssue {
		t.Fatalf("created issue missing from export: %+v", export.CreatedIssues)
	}
	foundSolo := false
	for _, item := range export.CreatedWorkspaces {
		if item.Slug == sole.Slug {
			foundSolo = true
		}
	}
	if !foundSolo {
		t.Fatalf("created workspaces = %+v", export.CreatedWorkspaces)
	}

	wrong := member.do("POST", "/api/account/delete", map[string]any{
		"password": "not-the-password",
	}, member.csrf, nil, http.StatusForbidden, nil)
	if wrong == nil || wrong.Code != "invalid_password" {
		t.Fatalf("wrong password delete = %+v", wrong)
	}

	member.do("POST", "/api/account/delete", map[string]any{
		"password": "correct-horse-1",
	}, member.csrf, nil, http.StatusOK, nil)
	member.do("GET", "/api/me", nil, "", nil, http.StatusUnauthorized, nil)

	owner.do("GET", "/api/workspaces/"+shared.ID, nil, "", nil, http.StatusOK, nil)
	var remaining membersResponse
	owner.do("GET", "/api/workspaces/"+shared.ID+"/members", nil, "", nil, http.StatusOK, &remaining)
	if len(remaining.Members) != 1 || remaining.Members[0].Email != "keep@example.com" {
		t.Fatalf("remaining members = %+v", remaining.Members)
	}
	if remaining.Members[0].Role != "owner" {
		t.Fatalf("ownership not preserved: %+v", remaining.Members[0])
	}

	kept := owner.getIssue(shared.ID, issue.Issue.ID)
	if kept.Issue.CreatedBy != "" {
		t.Fatalf("deleted author should be detached, got %q", kept.Issue.CreatedBy)
	}

	var workspaces int
	if err := env.store.Pool.QueryRow(context.Background(), `
		SELECT count(*) FROM workspaces WHERE slug = 'solo-lab'
	`).Scan(&workspaces); err != nil {
		t.Fatal(err)
	}
	if workspaces != 0 {
		t.Fatalf("sole-member workspace was not deleted: %d", workspaces)
	}

	// Ownership transfers to the remaining member when an owner deletes their account.
	inherited := owner.createWorkspace("Inherited Lab", "inherited-lab")
	var inheritedInvite createInvitationResponse
	owner.do("POST", "/api/workspaces/"+inherited.ID+"/invitations", map[string]any{
		"email": "heir@example.com",
	}, owner.csrf, nil, http.StatusCreated, &inheritedInvite)
	heir := env.client()
	heir.register("heir@example.com")
	heir.do("POST", "/api/invitations/accept", map[string]any{
		"token": tokenFromURL(t, inheritedInvite.DevAcceptURL),
	}, heir.csrf, nil, http.StatusOK, nil)

	if _, err := env.store.Pool.Exec(context.Background(), `
		UPDATE memberships SET role = 'owner' WHERE workspace_id = $1::uuid AND user_id = $2::uuid
	`, inherited.ID, heirUserID(t, env, "heir@example.com")); err != nil {
		t.Fatal(err)
	}
	if _, err := env.store.Pool.Exec(context.Background(), `
		UPDATE memberships SET role = 'admin' WHERE workspace_id = $1::uuid AND user_id = $2::uuid
	`, inherited.ID, heirUserID(t, env, "keep@example.com")); err != nil {
		t.Fatal(err)
	}

	owner.do("POST", "/api/account/delete", map[string]any{
		"password": "correct-horse-1",
	}, owner.csrf, nil, http.StatusOK, nil)

	var role string
	if err := env.store.Pool.QueryRow(context.Background(), `
		SELECT role FROM memberships WHERE workspace_id = $1::uuid AND user_id = $2::uuid
	`, inherited.ID, heirUserID(t, env, "heir@example.com")).Scan(&role); err != nil {
		t.Fatal(err)
	}
	if role != "owner" {
		t.Fatalf("inherited role = %q, want owner", role)
	}
}

func heirUserID(t *testing.T, env *testEnv, email string) string {
	t.Helper()
	var id string
	if err := env.store.Pool.QueryRow(context.Background(), `
		SELECT id::text FROM users WHERE email = $1
	`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
