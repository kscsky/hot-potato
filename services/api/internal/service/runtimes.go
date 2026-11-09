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

type Runtimes struct {
	Store *store.Store
}

func NewRuntimes(st *store.Store) *Runtimes {
	return &Runtimes{Store: st}
}

type RuntimeCreation struct {
	Runtime domain.Runtime
	Token   string
}

func (r *Runtimes) Create(ctx context.Context, workspaceID, actorID, name string) (RuntimeCreation, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return RuntimeCreation{}, apperr.Validation(map[string]string{
			"name": "请填写运行时名称。",
		})
	}
	if utf8.RuneCountInString(name) > 80 {
		return RuntimeCreation{}, apperr.Validation(map[string]string{
			"name": "名称最多 80 个字符。",
		})
	}
	raw, hash, err := newRuntimeToken()
	if err != nil {
		return RuntimeCreation{}, apperr.Internal()
	}
	tx, err := r.Store.Pool.Begin(ctx)
	if err != nil {
		return RuntimeCreation{}, apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	runtime, err := r.Store.CreateRuntime(
		ctx, tx, workspaceID, name, hash, runtimeTokenPrefix(raw), actorID,
	)
	if err != nil {
		return RuntimeCreation{}, apperr.Cause(err)
	}
	isDefault, err := r.Store.SetWorkspaceDefaultRuntimeIfEmpty(ctx, tx, workspaceID, runtime.ID)
	if err != nil {
		return RuntimeCreation{}, apperr.Cause(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return RuntimeCreation{}, apperr.Cause(err)
	}
	runtime.IsDefault = isDefault
	return RuntimeCreation{Runtime: runtime, Token: raw}, nil
}

func (r *Runtimes) Rotate(ctx context.Context, workspaceID, runtimeID string) (RuntimeCreation, error) {
	raw, hash, err := newRuntimeToken()
	if err != nil {
		return RuntimeCreation{}, apperr.Internal()
	}
	runtime, err := r.Store.RotateRuntimeToken(
		ctx, r.Store.Pool, workspaceID, runtimeID, hash, runtimeTokenPrefix(raw),
	)
	if err != nil {
		if store.IsNotFound(err) {
			return RuntimeCreation{}, apperr.NotFound("runtime_not_found", "找不到运行时")
		}
		return RuntimeCreation{}, apperr.Cause(err)
	}
	defaultID, err := r.Store.WorkspaceDefaultRuntimeID(ctx, r.Store.Pool, workspaceID)
	if err != nil {
		return RuntimeCreation{}, apperr.Cause(err)
	}
	runtime.IsDefault = defaultID != nil && *defaultID == runtime.ID
	return RuntimeCreation{Runtime: runtime, Token: raw}, nil
}

func (r *Runtimes) SetDisabledAdapters(
	ctx context.Context, workspaceID, runtimeID string, disabled []string,
) (domain.Runtime, error) {
	runtime, err := r.Get(ctx, workspaceID, runtimeID)
	if err != nil {
		return domain.Runtime{}, err
	}
	detected := map[string]bool{}
	for _, id := range runtime.Adapters {
		detected[id] = true
	}
	cleaned := make([]string, 0, len(disabled))
	seen := map[string]bool{}
	for _, raw := range disabled {
		id := strings.TrimSpace(raw)
		if id == "" || seen[id] {
			continue
		}
		if !detected[id] {
			return domain.Runtime{}, apperr.Validation(map[string]string{
				"disabled_adapters": "只能调整已经探测到的适配器。",
			})
		}
		seen[id] = true
		cleaned = append(cleaned, id)
	}
	if err := r.Store.SetRuntimeDisabledAdapters(ctx, r.Store.Pool, workspaceID, runtime.ID, cleaned); err != nil {
		if store.IsNotFound(err) {
			return domain.Runtime{}, apperr.NotFound("runtime_not_found", "找不到运行时")
		}
		return domain.Runtime{}, apperr.Cause(err)
	}
	runtime.DisabledAdapters = cleaned
	return runtime, nil
}

func (r *Runtimes) SetDefault(ctx context.Context, workspaceID, runtimeID string) (domain.Runtime, error) {
	runtime, err := r.Get(ctx, workspaceID, runtimeID)
	if err != nil {
		return domain.Runtime{}, err
	}
	if runtime.RevokedAt != nil {
		return domain.Runtime{}, apperr.NotFound("runtime_not_found", "找不到运行时")
	}
	if err := r.Store.SetWorkspaceDefaultRuntime(ctx, r.Store.Pool, workspaceID, runtime.ID); err != nil {
		return domain.Runtime{}, apperr.Cause(err)
	}
	runtime.IsDefault = true
	return runtime, nil
}

func newRuntimeToken() (raw, hash string, err error) {
	value, _, err := auth.NewSessionToken()
	if err != nil {
		return "", "", err
	}
	raw = "hp_" + value
	return raw, auth.HashToken(raw), nil
}

func runtimeTokenPrefix(raw string) string {
	if len(raw) <= 10 {
		return raw
	}
	return raw[:10] + "…"
}

func (r *Runtimes) List(ctx context.Context, workspaceID string) ([]domain.Runtime, error) {
	runtimes, err := r.Store.ListRuntimes(ctx, r.Store.Pool, workspaceID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return runtimes, nil
}

func (r *Runtimes) Get(ctx context.Context, workspaceID, runtimeID string) (domain.Runtime, error) {
	runtime, err := r.Store.RuntimeByID(ctx, r.Store.Pool, workspaceID, runtimeID)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Runtime{}, apperr.NotFound("runtime_not_found", "找不到运行时")
		}
		return domain.Runtime{}, apperr.Cause(err)
	}
	return runtime, nil
}

func (r *Runtimes) Revoke(ctx context.Context, workspaceID, runtimeID string, actor Actor) error {
	tx, err := r.Store.Pool.Begin(ctx)
	if err != nil {
		return apperr.Cause(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	runtime, err := r.Store.RevokeRuntime(ctx, tx, workspaceID, runtimeID)
	if err != nil {
		if store.IsNotFound(err) {
			return apperr.NotFound("runtime_not_found", "找不到运行时")
		}
		return apperr.Cause(err)
	}
	if err := r.Store.ClearWorkspaceDefaultRuntime(ctx, tx, workspaceID, runtime.ID); err != nil {
		return apperr.Cause(err)
	}

	turns, err := r.Store.StopTurnsForRuntime(ctx, tx, runtime.ID, "runtime_offline")
	if err != nil {
		return apperr.Cause(err)
	}
	if err := r.Store.CancelActiveRunsForRuntime(ctx, tx, runtime.ID); err != nil {
		return apperr.Cause(err)
	}
	actorID := actor.UserID
	for _, held := range turns {
		payload := map[string]any{
			"turn_id":     held.ID,
			"runtime_id":  runtime.ID,
			"reason":      "runtime_offline",
			"actor_label": actor.DisplayName,
		}
		if err := r.Store.InsertActivity(
			ctx, tx, workspaceID, held.IssueID, "member", &actorID, "turn.waiting", payload,
		); err != nil {
			return apperr.Cause(err)
		}
		if err := r.Store.InsertOutboxEvent(
			ctx, tx, workspaceID, held.IssueID, "turn.waiting", payload,
		); err != nil {
			return apperr.Cause(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func (r *Runtimes) Authenticate(ctx context.Context, rawToken string) (domain.Runtime, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return domain.Runtime{}, invalidRuntimeToken()
	}
	runtime, err := r.Store.RuntimeByTokenHash(ctx, r.Store.Pool, auth.HashToken(rawToken))
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Runtime{}, invalidRuntimeToken()
		}
		return domain.Runtime{}, apperr.Cause(err)
	}
	if runtime.RevokedAt != nil {
		return domain.Runtime{}, invalidRuntimeToken()
	}
	_ = r.Store.TouchRuntime(ctx, r.Store.Pool, runtime.ID)
	return runtime, nil
}

func invalidRuntimeToken() *apperr.Error {
	return apperr.New(401, "invalid_runtime_token", "运行时令牌无效或已撤销。")
}
