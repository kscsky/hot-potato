package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/auth"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

const InvitationTTL = 7 * 24 * time.Hour

type Invitations struct {
	Store *store.Store
	Email Emailer
}

func NewInvitations(st *store.Store) *Invitations {
	return &Invitations{Store: st}
}

type CreateInvitationInput struct {
	Email string
	Role  string
}

type InvitationCreation struct {
	Invitation   domain.Invitation
	DevAcceptURL string
}

func (i *Invitations) Create(
	ctx context.Context, workspace domain.Workspace, actor domain.User, input CreateInvitationInput,
) (InvitationCreation, error) {
	email := auth.NormalizeEmail(input.Email)
	role := strings.ToLower(strings.TrimSpace(input.Role))
	if role == "" {
		role = "member"
	}
	if !auth.ValidEmail(email) {
		return InvitationCreation{}, apperr.Validation(map[string]string{
			"email": "请输入有效的邮箱地址。",
		})
	}
	if role != "admin" && role != "member" && role != "viewer" {
		return InvitationCreation{}, apperr.Validation(map[string]string{
			"role": "邀请角色只能是管理员、成员或观察者。",
		})
	}

	existing, err := i.Store.UserByEmail(ctx, i.Store.Pool, email)
	if err == nil {
		isMember, err := i.Store.HasMembership(ctx, i.Store.Pool, workspace.ID, existing.ID)
		if err != nil {
			return InvitationCreation{}, apperr.Internal()
		}
		if isMember {
			return InvitationCreation{}, apperr.Conflict("already_member", "这个邮箱已经是工作区成员。")
		}
	} else if !store.IsNotFound(err) {
		return InvitationCreation{}, apperr.Internal()
	}

	rawToken, tokenHash, err := auth.NewSessionToken()
	if err != nil {
		return InvitationCreation{}, apperr.Internal()
	}
	invitation, err := i.Store.CreateInvitation(
		ctx, i.Store.Pool, workspace.ID, email, role, actor.ID,
		tokenHash, time.Now().Add(InvitationTTL),
	)
	if err != nil {
		if store.IsUniqueViolation(err) {
			return InvitationCreation{}, apperr.Conflict("invitation_pending", "这个邮箱已经有一条待接受的邀请。")
		}
		return InvitationCreation{}, apperr.Internal()
	}

	link := i.Email.link("/invitations/accept", rawToken)
	body := fmt.Sprintf(
		"你好：\n\n%s 邀请你加入 Hot Potato 工作区「%s」，角色为%s。\n\n%s\n\n邀请 7 天内有效。\n",
		actor.DisplayName, workspace.Name, invitationRoleLabel(role), link,
	)
	i.Email.send(ctx, email, "邀请你加入 "+workspace.Name, body)

	creation := InvitationCreation{Invitation: invitation}
	if i.Email.ExposeDevLinks {
		creation.DevAcceptURL = link
	}
	return creation, nil
}

func invitationRoleLabel(role string) string {
	switch role {
	case "admin":
		return "管理员"
	case "viewer":
		return "观察者"
	default:
		return "成员"
	}
}

func (i *Invitations) List(ctx context.Context, workspaceID string) ([]domain.Invitation, error) {
	invitations, err := i.Store.ListPendingInvitations(ctx, i.Store.Pool, workspaceID)
	if err != nil {
		return nil, apperr.Internal()
	}
	return invitations, nil
}

func (i *Invitations) Revoke(ctx context.Context, workspaceID, invitationID string) error {
	if err := i.Store.RevokeInvitation(ctx, i.Store.Pool, workspaceID, invitationID); err != nil {
		if store.IsNotFound(err) {
			return apperr.NotFound("invitation_not_found", "找不到这条待接受的邀请。")
		}
		return apperr.Internal()
	}
	return nil
}

func (i *Invitations) Accept(
	ctx context.Context, user domain.User, rawToken string,
) (domain.Workspace, domain.Membership, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return domain.Workspace{}, domain.Membership{}, invalidInvitation()
	}

	tx, err := i.Store.Pool.Begin(ctx)
	if err != nil {
		return domain.Workspace{}, domain.Membership{}, apperr.Internal()
	}
	defer func() { _ = tx.Rollback(ctx) }()

	invitation, err := i.Store.InvitationByTokenHashForUpdate(ctx, tx, auth.HashToken(rawToken))
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Workspace{}, domain.Membership{}, invalidInvitation()
		}
		return domain.Workspace{}, domain.Membership{}, apperr.Internal()
	}
	if invitation.AcceptedAt != nil || invitation.RevokedAt != nil ||
		!invitation.ExpiresAt.After(time.Now()) {
		return domain.Workspace{}, domain.Membership{}, invalidInvitation()
	}
	if auth.NormalizeEmail(user.Email) != invitation.Email {
		return domain.Workspace{}, domain.Membership{}, apperr.Forbidden(
			"invitation_email_mismatch", "请使用收到邀请的邮箱登录后再接受。",
		)
	}

	workspace, err := i.Store.WorkspaceByIdentifier(ctx, tx, invitation.WorkspaceID)
	if err != nil {
		return domain.Workspace{}, domain.Membership{}, apperr.Internal()
	}

	exists, err := i.Store.HasMembership(ctx, tx, workspace.ID, user.ID)
	if err != nil {
		return domain.Workspace{}, domain.Membership{}, apperr.Internal()
	}
	if !exists {
		if err := i.Store.CreateMembership(ctx, tx, workspace.ID, user.ID, invitation.Role); err != nil {
			return domain.Workspace{}, domain.Membership{}, apperr.Internal()
		}
	}
	if err := i.Store.MarkInvitationAccepted(ctx, tx, invitation.ID, user.ID); err != nil {
		return domain.Workspace{}, domain.Membership{}, apperr.Internal()
	}
	// Accepting from the invited inbox proves control of that address.
	if err := i.Store.MarkEmailVerified(ctx, tx, user.ID); err != nil {
		return domain.Workspace{}, domain.Membership{}, apperr.Internal()
	}
	membership, err := i.Store.MembershipFor(ctx, tx, workspace.ID, user.ID)
	if err != nil {
		return domain.Workspace{}, domain.Membership{}, apperr.Internal()
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Workspace{}, domain.Membership{}, apperr.Internal()
	}
	return workspace, membership, nil
}

func invalidInvitation() *apperr.Error {
	return apperr.BadRequest("invalid_invitation", "邀请链接无效或已过期。")
}
