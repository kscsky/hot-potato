package service

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/auth"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

type Tokens struct {
	Store *store.Store
}

func NewTokens(st *store.Store) *Tokens {
	return &Tokens{Store: st}
}

var patScopes = map[string]bool{
	"workspace:read": true,
	"issue:read":     true,
	"issue:write":    true,
	"run:trigger":    true,
	"chat:write":     true,
	"admin":          true,
}

type TokenCreation struct {
	Token domain.PersonalAccessToken
	Raw   string
}

func (t *Tokens) List(
	ctx context.Context, userID string,
) ([]domain.PersonalAccessToken, error) {
	items, err := t.Store.ListPersonalAccessTokens(ctx, t.Store.Pool, userID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return items, nil
}

func (t *Tokens) Create(
	ctx context.Context, userID, name string, scopes []string, expiresInDays int,
) (TokenCreation, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return TokenCreation{}, apperr.Validation(map[string]string{"name": "请填写令牌名称。"})
	}
	if utf8.RuneCountInString(name) > 80 {
		return TokenCreation{}, apperr.Validation(map[string]string{"name": "名称最多 80 个字符。"})
	}
	if len(scopes) == 0 {
		return TokenCreation{}, apperr.Validation(map[string]string{"scopes": "至少选择一个权限。"})
	}
	seen := map[string]bool{}
	unique := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		scope = strings.TrimSpace(scope)
		if !patScopes[scope] {
			return TokenCreation{}, apperr.Validation(map[string]string{"scopes": "包含未知的权限。"})
		}
		if !seen[scope] {
			seen[scope] = true
			unique = append(unique, scope)
		}
	}
	if expiresInDays < 0 || expiresInDays > 365 {
		return TokenCreation{}, apperr.Validation(map[string]string{
			"expires_in_days": "有效期必须在 0 到 365 天之间。",
		})
	}
	raw, err := randomHex(32)
	if err != nil {
		return TokenCreation{}, apperr.Internal()
	}
	value := "hp_pat_" + raw
	prefix := value
	if len(prefix) > 14 {
		prefix = prefix[:14] + "…"
	}
	var expiresAt *time.Time
	if expiresInDays > 0 {
		value := time.Now().AddDate(0, 0, expiresInDays)
		expiresAt = &value
	}
	token, err := t.Store.CreatePersonalAccessToken(
		ctx, t.Store.Pool, userID, name, auth.HashToken(value), prefix, unique, expiresAt,
	)
	if err != nil {
		return TokenCreation{}, apperr.Cause(err)
	}
	return TokenCreation{Token: token, Raw: value}, nil
}

func (t *Tokens) Revoke(ctx context.Context, userID, tokenID string) error {
	if _, err := t.Store.PersonalAccessTokenByID(ctx, t.Store.Pool, userID, tokenID); err != nil {
		if store.IsNotFound(err) {
			return apperr.NotFound("token_not_found", "找不到令牌")
		}
		return apperr.Cause(err)
	}
	if err := t.Store.RevokePersonalAccessToken(ctx, t.Store.Pool, userID, tokenID); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func (t *Tokens) Authenticate(
	ctx context.Context, raw string,
) (domain.User, domain.PersonalAccessToken, error) {
	token, err := t.Store.PersonalAccessTokenByHash(
		ctx, t.Store.Pool, auth.HashToken(raw),
	)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.User{}, domain.PersonalAccessToken{}, apperr.Unauthorized()
		}
		return domain.User{}, domain.PersonalAccessToken{}, apperr.Cause(err)
	}
	if token.RevokedAt != nil || (token.ExpiresAt != nil && token.ExpiresAt.Before(time.Now())) {
		return domain.User{}, domain.PersonalAccessToken{}, apperr.Unauthorized()
	}
	user, err := t.Store.UserByID(ctx, t.Store.Pool, token.UserID)
	if err != nil {
		return domain.User{}, domain.PersonalAccessToken{}, apperr.Unauthorized()
	}
	_ = t.Store.TouchPersonalAccessToken(ctx, t.Store.Pool, token.ID)
	return user, token, nil
}

func (t *Tokens) CreateForCLI(
	ctx context.Context, userID, workspaceID, clientName string,
) (TokenCreation, error) {
	scopes := []string{"workspace:read", "issue:read", "issue:write", "run:trigger", "chat:write"}
	creation, err := t.Create(ctx, userID, "CLI · "+clientName, scopes, 90)
	if err != nil {
		return TokenCreation{}, err
	}
	return creation, nil
}
