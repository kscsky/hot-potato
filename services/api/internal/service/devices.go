package service

import (
	"context"
	"strings"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/auth"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

type Devices struct {
	Store *store.Store
}

func NewDevices(st *store.Store) *Devices {
	return &Devices{Store: st}
}

func (d *Devices) List(
	ctx context.Context, userID, sessionToken string,
) ([]domain.DeviceSession, error) {
	items, err := d.Store.ListDevicesForUser(ctx, d.Store.Pool, userID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	if sessionToken != "" {
		currentID, err := d.Store.SessionIDByHash(
			ctx, d.Store.Pool, auth.HashToken(sessionToken),
		)
		if err == nil {
			for index := range items {
				items[index].Current = items[index].ID == currentID
			}
		}
	}
	return items, nil
}

func (d *Devices) Revoke(ctx context.Context, userID, sessionID string) error {
	if err := d.Store.RevokeDeviceSession(ctx, d.Store.Pool, userID, sessionID); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

type PushTokenInput struct {
	Provider    string
	Token       string
	Platform    string
	AppVersion  string
	WorkspaceID string
}

func (d *Devices) CreatePushToken(
	ctx context.Context, userID string, input PushTokenInput,
) (domain.PushToken, error) {
	provider := strings.TrimSpace(input.Provider)
	if provider != "expo" && provider != "apns" && provider != "fcm" {
		return domain.PushToken{}, apperr.Validation(map[string]string{
			"provider": "provider 只能是 expo、apns 或 fcm。",
		})
	}
	token := strings.TrimSpace(input.Token)
	if token == "" || len(token) > 4096 {
		return domain.PushToken{}, apperr.Validation(map[string]string{
			"token": "推送 token 不能为空。",
		})
	}
	platform := strings.TrimSpace(input.Platform)
	if platform == "" {
		return domain.PushToken{}, apperr.Validation(map[string]string{
			"platform": "请填写平台。",
		})
	}
	workspaceID := strings.TrimSpace(input.WorkspaceID)
	if workspaceID != "" {
		if _, err := d.Store.MembershipFor(ctx, d.Store.Pool, workspaceID, userID); err != nil {
			if store.IsNotFound(err) {
				return domain.PushToken{}, apperr.Validation(map[string]string{
					"workspace_id": "工作区不存在或你不是成员。",
				})
			}
			return domain.PushToken{}, apperr.Cause(err)
		}
	}
	created, err := d.Store.CreatePushToken(
		ctx, d.Store.Pool, userID, workspaceID, provider, token, platform, input.AppVersion,
	)
	if err != nil {
		return domain.PushToken{}, apperr.Cause(err)
	}
	return created, nil
}

func (d *Devices) ListPushTokens(
	ctx context.Context, userID string,
) ([]domain.PushToken, error) {
	items, err := d.Store.ListPushTokens(ctx, d.Store.Pool, userID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return items, nil
}

func (d *Devices) DeletePushToken(ctx context.Context, userID, tokenID string) error {
	if err := d.Store.DeletePushToken(ctx, d.Store.Pool, userID, tokenID); err != nil {
		if store.IsNotFound(err) {
			return apperr.NotFound("push_token_not_found", "找不到推送 token")
		}
		return apperr.Cause(err)
	}
	return nil
}
