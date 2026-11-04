package httpapi

import (
	"context"

	"hotpotato/api/internal/domain"
)

type ctxKey string

const (
	userKey       ctxKey = "user"
	workspaceKey  ctxKey = "workspace"
	membershipKey ctxKey = "membership"
)

func userFrom(ctx context.Context) (domain.User, bool) {
	user, ok := ctx.Value(userKey).(domain.User)
	return user, ok
}

func workspaceFrom(ctx context.Context) (domain.Workspace, bool) {
	workspace, ok := ctx.Value(workspaceKey).(domain.Workspace)
	return workspace, ok
}

func membershipFrom(ctx context.Context) (domain.Membership, bool) {
	membership, ok := ctx.Value(membershipKey).(domain.Membership)
	return membership, ok
}

func withUser(ctx context.Context, user domain.User) context.Context {
	return context.WithValue(ctx, userKey, user)
}

func withWorkspace(ctx context.Context, workspace domain.Workspace) context.Context {
	return context.WithValue(ctx, workspaceKey, workspace)
}

func withMembership(ctx context.Context, membership domain.Membership) context.Context {
	return context.WithValue(ctx, membershipKey, membership)
}
