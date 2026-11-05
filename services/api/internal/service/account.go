package service

import (
	"context"
	"strings"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/auth"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

type Accounts struct {
	Store *store.Store
	Email Emailer
}

func NewAccounts(st *store.Store) *Accounts {
	return &Accounts{Store: st}
}

func (a *Accounts) VerifyEmail(ctx context.Context, rawToken string) error {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return invalidAccountToken()
	}

	tx, err := a.Store.Pool.Begin(ctx)
	if err != nil {
		return apperr.Internal()
	}
	defer func() { _ = tx.Rollback(ctx) }()

	userID, err := a.Store.UseEmailVerificationToken(ctx, tx, auth.HashToken(rawToken))
	if err != nil {
		if store.IsNotFound(err) {
			return invalidAccountToken()
		}
		return apperr.Internal()
	}
	if err := a.Store.MarkEmailVerified(ctx, tx, userID); err != nil {
		return apperr.Internal()
	}
	if err := tx.Commit(ctx); err != nil {
		return apperr.Internal()
	}
	return nil
}

func (a *Accounts) ResendVerification(ctx context.Context, user domain.User) (string, error) {
	if user.EmailVerified() {
		return "", apperr.Conflict("already_verified", "邮箱已经验证过了。")
	}
	rawToken, tokenHash, err := auth.NewSessionToken()
	if err != nil {
		return "", apperr.Internal()
	}
	if err := a.Store.CreateEmailVerificationToken(
		ctx, a.Store.Pool, user.ID, tokenHash, time.Now().Add(EmailVerifyTokenTTL),
	); err != nil {
		return "", apperr.Internal()
	}
	link := a.Email.link("/verify-email", rawToken)
	a.Email.send(ctx, user.Email, "验证你的 Hot Potato 邮箱", verificationEmailBody(user.DisplayName, link))
	if a.Email.ExposeDevLinks {
		return link, nil
	}
	return "", nil
}

func (a *Accounts) ForgotPassword(ctx context.Context, email string) (string, error) {
	email = auth.NormalizeEmail(email)
	if !auth.ValidEmail(email) {
		return "", apperr.Validation(map[string]string{"email": "请输入有效的邮箱地址。"})
	}

	user, err := a.Store.UserByEmail(ctx, a.Store.Pool, email)
	if err != nil {
		if store.IsNotFound(err) {
			// Do not reveal whether the address is registered.
			return "", nil
		}
		return "", apperr.Internal()
	}
	rawToken, tokenHash, err := auth.NewSessionToken()
	if err != nil {
		return "", apperr.Internal()
	}
	if err := a.Store.CreatePasswordResetToken(
		ctx, a.Store.Pool, user.ID, tokenHash, time.Now().Add(PasswordResetTTL),
	); err != nil {
		return "", apperr.Internal()
	}
	link := a.Email.link("/reset-password", rawToken)
	a.Email.send(ctx, user.Email, "重置你的 Hot Potato 密码", resetEmailBody(user.DisplayName, link))
	if a.Email.ExposeDevLinks {
		return link, nil
	}
	return "", nil
}

func resetEmailBody(displayName, link string) string {
	return "你好 " + displayName + "：\n\n" +
		"请打开下面的链接设置新密码，链接 1 小时内有效，且只能使用一次：\n\n" +
		link + "\n\n" +
		"如果这不是你发起的操作，忽略这封邮件即可，密码不会变化。\n"
}

func (a *Accounts) ResetPassword(ctx context.Context, rawToken, password string) error {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return invalidAccountToken()
	}
	if len(password) < 8 {
		return apperr.Validation(map[string]string{"password": "密码至少 8 个字符。"})
	}
	if len(password) > 200 {
		return apperr.Validation(map[string]string{"password": "密码最多 200 个字符。"})
	}

	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		return apperr.Internal()
	}

	tx, err := a.Store.Pool.Begin(ctx)
	if err != nil {
		return apperr.Internal()
	}
	defer func() { _ = tx.Rollback(ctx) }()

	userID, err := a.Store.UsePasswordResetToken(ctx, tx, auth.HashToken(rawToken))
	if err != nil {
		if store.IsNotFound(err) {
			return invalidAccountToken()
		}
		return apperr.Internal()
	}
	if err := a.Store.UpdatePassword(ctx, tx, userID, passwordHash); err != nil {
		return apperr.Internal()
	}
	if err := a.Store.DeleteSessionsForUser(ctx, tx, userID); err != nil {
		return apperr.Internal()
	}
	if err := tx.Commit(ctx); err != nil {
		return apperr.Internal()
	}
	return nil
}

type DataExport struct {
	ExportedAt        time.Time          `json:"exported_at"`
	User              ExportUser         `json:"user"`
	Memberships       []ExportMembership `json:"memberships"`
	CreatedWorkspaces []ExportWorkspace  `json:"created_workspaces"`
	CreatedIssues     []ExportIssue      `json:"created_issues"`
	Handoffs          []ExportHandoff    `json:"handoffs"`
	Comments          []ExportComment    `json:"comments"`
	InvitationsSent   []ExportInvitation `json:"invitations_sent"`
}

type ExportUser struct {
	ID          string     `json:"id"`
	Email       string     `json:"email"`
	DisplayName string     `json:"display_name"`
	VerifiedAt  *time.Time `json:"email_verified_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

type ExportMembership struct {
	WorkspaceID   string `json:"workspace_id"`
	WorkspaceName string `json:"workspace_name"`
	WorkspaceSlug string `json:"workspace_slug"`
	Role          string `json:"role"`
}

type ExportWorkspace struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

type ExportIssue struct {
	ID            string    `json:"id"`
	WorkspaceID   string    `json:"workspace_id"`
	WorkspaceName string    `json:"workspace_name"`
	WorkspaceSlug string    `json:"workspace_slug"`
	Title         string    `json:"title"`
	Description   string    `json:"description"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type ExportHandoff struct {
	ID            string    `json:"id"`
	TurnID        string    `json:"turn_id"`
	IssueID       string    `json:"issue_id"`
	IssueTitle    string    `json:"issue_title"`
	WorkspaceSlug string    `json:"workspace_slug"`
	Summary       string    `json:"summary"`
	NextBrief     string    `json:"next_brief"`
	OpenQuestions []string  `json:"open_questions"`
	CreatedAt     time.Time `json:"created_at"`
}

type ExportComment struct {
	ID            string     `json:"id"`
	IssueID       string     `json:"issue_id"`
	IssueTitle    string     `json:"issue_title"`
	WorkspaceSlug string     `json:"workspace_slug"`
	Body          string     `json:"body"`
	CreatedAt     time.Time  `json:"created_at"`
	EditedAt      *time.Time `json:"edited_at"`
	DeletedAt     *time.Time `json:"deleted_at"`
}

type ExportInvitation struct {
	ID          string     `json:"id"`
	WorkspaceID string     `json:"workspace_id"`
	Email       string     `json:"email"`
	Role        string     `json:"role"`
	ExpiresAt   time.Time  `json:"expires_at"`
	AcceptedAt  *time.Time `json:"accepted_at"`
	RevokedAt   *time.Time `json:"revoked_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

func (a *Accounts) Export(ctx context.Context, user domain.User) (DataExport, error) {
	memberships, err := a.Store.MembershipsForUser(ctx, a.Store.Pool, user.ID)
	if err != nil {
		return DataExport{}, apperr.Internal()
	}
	workspaces, err := a.Store.CreatedWorkspacesByUser(ctx, a.Store.Pool, user.ID)
	if err != nil {
		return DataExport{}, apperr.Internal()
	}
	issues, err := a.Store.CreatedIssuesByUser(ctx, a.Store.Pool, user.ID)
	if err != nil {
		return DataExport{}, apperr.Internal()
	}
	handoffs, err := a.Store.MemberHandoffsByUser(ctx, a.Store.Pool, user.ID)
	if err != nil {
		return DataExport{}, apperr.Internal()
	}
	invitations, err := a.Store.InvitationsSentByUser(ctx, a.Store.Pool, user.ID)
	if err != nil {
		return DataExport{}, apperr.Internal()
	}
	comments, err := a.Store.UserCommentsForExport(ctx, a.Store.Pool, user.ID)
	if err != nil {
		return DataExport{}, apperr.Internal()
	}

	export := DataExport{
		ExportedAt: time.Now().UTC(),
		User: ExportUser{
			ID:          user.ID,
			Email:       user.Email,
			DisplayName: user.DisplayName,
			VerifiedAt:  user.EmailVerifiedAt,
			CreatedAt:   user.CreatedAt,
		},
		Memberships:       make([]ExportMembership, 0, len(memberships)),
		CreatedWorkspaces: make([]ExportWorkspace, 0, len(workspaces)),
		CreatedIssues:     make([]ExportIssue, 0, len(issues)),
		Handoffs:          make([]ExportHandoff, 0, len(handoffs)),
		Comments:          make([]ExportComment, 0, len(comments)),
		InvitationsSent:   make([]ExportInvitation, 0, len(invitations)),
	}
	for _, membership := range memberships {
		export.Memberships = append(export.Memberships, ExportMembership{
			WorkspaceID:   membership.WorkspaceID,
			WorkspaceName: membership.WorkspaceName,
			WorkspaceSlug: membership.WorkspaceSlug,
			Role:          membership.Role,
		})
	}
	for _, workspace := range workspaces {
		export.CreatedWorkspaces = append(export.CreatedWorkspaces, ExportWorkspace{
			ID: workspace.ID, Name: workspace.Name, Slug: workspace.Slug,
			Role: workspace.Role, CreatedAt: workspace.CreatedAt,
		})
	}
	for _, issue := range issues {
		export.CreatedIssues = append(export.CreatedIssues, ExportIssue{
			ID: issue.ID, WorkspaceID: issue.WorkspaceID, WorkspaceName: issue.WorkspaceName,
			WorkspaceSlug: issue.WorkspaceSlug, Title: issue.Title, Description: issue.Description,
			Status: issue.Status, CreatedAt: issue.CreatedAt, UpdatedAt: issue.UpdatedAt,
		})
	}
	for _, handoff := range handoffs {
		questions := handoff.OpenQuestions
		if questions == nil {
			questions = []string{}
		}
		export.Handoffs = append(export.Handoffs, ExportHandoff{
			ID: handoff.ID, TurnID: handoff.TurnID, IssueID: handoff.IssueID,
			IssueTitle: handoff.IssueTitle, WorkspaceSlug: handoff.WorkspaceSlug,
			Summary: handoff.Summary, NextBrief: handoff.NextBrief,
			OpenQuestions: questions, CreatedAt: handoff.CreatedAt,
		})
	}
	for _, comment := range comments {
		export.Comments = append(export.Comments, ExportComment{
			ID: comment.ID, IssueID: comment.IssueID, IssueTitle: comment.IssueTitle,
			WorkspaceSlug: comment.WorkspaceSlug, Body: comment.Body,
			CreatedAt: comment.CreatedAt, EditedAt: comment.EditedAt, DeletedAt: comment.DeletedAt,
		})
	}
	for _, invitation := range invitations {
		export.InvitationsSent = append(export.InvitationsSent, ExportInvitation{
			ID: invitation.ID, WorkspaceID: invitation.WorkspaceID, Email: invitation.Email,
			Role: invitation.Role, ExpiresAt: invitation.ExpiresAt,
			AcceptedAt: invitation.AcceptedAt, RevokedAt: invitation.RevokedAt,
			CreatedAt: invitation.CreatedAt,
		})
	}
	return export, nil
}

func (a *Accounts) Delete(ctx context.Context, user domain.User, password string) error {
	if !auth.VerifyPassword(user.PasswordHash, password) {
		return apperr.Forbidden("invalid_password", "密码不正确。")
	}

	tx, err := a.Store.Pool.Begin(ctx)
	if err != nil {
		return apperr.Internal()
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := a.Store.LockUser(ctx, tx, user.ID); err != nil {
		if store.IsNotFound(err) {
			return apperr.Unauthorized()
		}
		return apperr.Internal()
	}

	owned, err := a.Store.LockOwnedWorkspaces(ctx, tx, user.ID)
	if err != nil {
		return apperr.Internal()
	}
	for _, workspace := range owned {
		if workspace.OtherMembers == 0 {
			if err := a.Store.DeleteWorkspaceByID(ctx, tx, workspace.ID); err != nil {
				return apperr.Internal()
			}
			continue
		}
		successor, err := a.Store.OwnerSuccessor(ctx, tx, workspace.ID, user.ID)
		if err != nil {
			return apperr.Internal()
		}
		if err := a.Store.TransferWorkspaceOwner(ctx, tx, workspace.ID, successor); err != nil {
			return apperr.Internal()
		}
	}
	if err := a.Store.DeleteUser(ctx, tx, user.ID); err != nil {
		return apperr.Internal()
	}
	if err := tx.Commit(ctx); err != nil {
		return apperr.Internal()
	}
	return nil
}

func invalidAccountToken() *apperr.Error {
	return apperr.BadRequest("invalid_token", "链接无效或已过期，请重新获取。")
}
