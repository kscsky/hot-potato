package service

import (
	"context"
	"strings"
	"unicode/utf8"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/auth"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

type Workspaces struct {
	Store *store.Store
}

func NewWorkspaces(st *store.Store) *Workspaces {
	return &Workspaces{Store: st}
}

func (w *Workspaces) Create(ctx context.Context, userID, name, slugInput string) (domain.Workspace, domain.Membership, error) {
	name = strings.TrimSpace(name)
	slug := strings.TrimSpace(strings.ToLower(slugInput))

	fields := map[string]string{}
	if name == "" {
		fields["name"] = "请填写名称。"
	} else if utf8.RuneCountInString(name) > 80 {
		fields["name"] = "名称最多 80 个字符。"
	}
	if slug == "" {
		slug = auth.DeriveSlug(name)
	}
	if !auth.ValidSlug(slug) {
		fields["slug"] = "请使用 2–48 个小写字母、数字和连字符。"
	}
	if len(fields) > 0 {
		return domain.Workspace{}, domain.Membership{}, apperr.Validation(fields)
	}

	tx, err := w.Store.Pool.Begin(ctx)
	if err != nil {
		return domain.Workspace{}, domain.Membership{}, apperr.Internal()
	}
	defer func() { _ = tx.Rollback(ctx) }()

	workspace, err := w.Store.CreateWorkspace(ctx, tx, name, slug, userID)
	if err != nil {
		if store.IsUniqueViolation(err) {
			return domain.Workspace{}, domain.Membership{}, apperr.Conflict(
				"slug_taken",
				"这个工作区 URL 标识已经被使用。",
			)
		}
		return domain.Workspace{}, domain.Membership{}, apperr.Internal()
	}
	if err := w.Store.CreateMembership(ctx, tx, workspace.ID, userID, "owner"); err != nil {
		return domain.Workspace{}, domain.Membership{}, apperr.Internal()
	}
	if err := w.Store.EnsureWorkspaceQuota(ctx, tx, workspace.ID); err != nil {
		return domain.Workspace{}, domain.Membership{}, apperr.Internal()
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Workspace{}, domain.Membership{}, apperr.Internal()
	}

	return workspace, domain.Membership{
		WorkspaceID: workspace.ID,
		UserID:      userID,
		Role:        "owner",
	}, nil
}

func (w *Workspaces) List(ctx context.Context, userID string) ([]domain.MeMembership, error) {
	memberships, err := w.Store.MembershipsForUser(ctx, w.Store.Pool, userID)
	if err != nil {
		return nil, apperr.Internal()
	}
	return memberships, nil
}

func (w *Workspaces) FindForUser(ctx context.Context, identifier, userID string) (domain.Workspace, domain.Membership, error) {
	workspace, err := w.Store.WorkspaceByIdentifier(ctx, w.Store.Pool, identifier)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Workspace{}, domain.Membership{}, apperr.WorkspaceNotFound()
		}
		return domain.Workspace{}, domain.Membership{}, apperr.Internal()
	}
	membership, err := w.Store.MembershipFor(ctx, w.Store.Pool, workspace.ID, userID)
	if err != nil {
		if store.IsNotFound(err) {
			// Membership is the proof of existence. Do not leak workspaces.
			return domain.Workspace{}, domain.Membership{}, apperr.WorkspaceNotFound()
		}
		return domain.Workspace{}, domain.Membership{}, apperr.Internal()
	}
	return workspace, membership, nil
}

func (w *Workspaces) Members(ctx context.Context, workspaceID string) ([]domain.MemberView, error) {
	members, err := w.Store.WorkspaceMembers(ctx, w.Store.Pool, workspaceID)
	if err != nil {
		return nil, apperr.Internal()
	}
	return members, nil
}

func (w *Workspaces) Rename(
	ctx context.Context, workspaceID, name string,
) (domain.Workspace, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 80 {
		return domain.Workspace{}, apperr.Validation(map[string]string{
			"name": "名称必须在 1 到 80 个字符之间。",
		})
	}
	workspace, err := w.Store.UpdateWorkspaceName(ctx, w.Store.Pool, workspaceID, name)
	if err != nil {
		return domain.Workspace{}, apperr.Cause(err)
	}
	return workspace, nil
}

func (w *Workspaces) Delete(
	ctx context.Context, workspaceID, confirmSlug string,
) error {
	workspace, err := w.Store.WorkspaceByIdentifier(ctx, w.Store.Pool, workspaceID)
	if err != nil {
		return apperr.WorkspaceNotFound()
	}
	if strings.TrimSpace(confirmSlug) != workspace.Slug {
		return apperr.Validation(map[string]string{
			"confirm_slug": "请输入工作区标识以确认删除。",
		})
	}
	if err := w.Store.DeleteWorkspaceByID(ctx, w.Store.Pool, workspaceID); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

var workspaceRoles = map[string]bool{
	"owner": true, "admin": true, "member": true, "viewer": true,
}

func (w *Workspaces) UpdateMemberRole(
	ctx context.Context, workspaceID, targetUserID, role string,
) error {
	role = strings.TrimSpace(role)
	if !workspaceRoles[role] {
		return apperr.Validation(map[string]string{"role": "未知成员角色。"})
	}
	target, err := w.Store.WorkspaceMemberByID(ctx, w.Store.Pool, workspaceID, targetUserID)
	if err != nil {
		if store.IsNotFound(err) {
			return apperr.NotFound("member_not_found", "找不到成员")
		}
		return apperr.Cause(err)
	}
	if target.Role == "owner" && role != "owner" {
		owners, err := w.Store.CountWorkspaceOwners(ctx, w.Store.Pool, workspaceID)
		if err != nil {
			return apperr.Cause(err)
		}
		if owners <= 1 {
			return apperr.Conflict("last_owner", "工作区必须至少保留一名所有者。")
		}
	}
	if err := w.Store.UpdateMembershipRole(
		ctx, w.Store.Pool, workspaceID, targetUserID, role,
	); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func (w *Workspaces) RemoveMember(
	ctx context.Context, workspaceID, targetUserID string,
) error {
	target, err := w.Store.WorkspaceMemberByID(ctx, w.Store.Pool, workspaceID, targetUserID)
	if err != nil {
		if store.IsNotFound(err) {
			return apperr.NotFound("member_not_found", "找不到成员")
		}
		return apperr.Cause(err)
	}
	if target.Role == "owner" {
		owners, err := w.Store.CountWorkspaceOwners(ctx, w.Store.Pool, workspaceID)
		if err != nil {
			return apperr.Cause(err)
		}
		if owners <= 1 {
			return apperr.Conflict("last_owner", "工作区必须至少保留一名所有者。")
		}
	}
	if err := w.Store.DeleteMembership(
		ctx, w.Store.Pool, workspaceID, targetUserID,
	); err != nil {
		return apperr.Cause(err)
	}
	return nil
}
