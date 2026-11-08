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
	runtimeKey    ctxKey = "runtime"
	patScopesKey  ctxKey = "pat_scopes"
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

func withPATScopes(ctx context.Context, scopes []string) context.Context {
	return context.WithValue(ctx, patScopesKey, scopes)
}

func patScopesFrom(ctx context.Context) ([]string, bool) {
	scopes, ok := ctx.Value(patScopesKey).([]string)
	return scopes, ok
}

func runtimeFrom(ctx context.Context) (domain.Runtime, bool) {
	runtime, ok := ctx.Value(runtimeKey).(domain.Runtime)
	return runtime, ok
}

func withRuntime(ctx context.Context, runtime domain.Runtime) context.Context {
	return context.WithValue(ctx, runtimeKey, runtime)
}
