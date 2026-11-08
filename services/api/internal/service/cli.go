package service

import (
	"context"
	"strings"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/auth"
	"hotpotato/api/internal/store"
)

const (
	deviceCodeTTL  = 10 * time.Minute
	deviceInterval = 5
)

type CLI struct {
	Store     *store.Store
	Tokens    *Tokens
	WebOrigin string
}

func NewCLI(st *store.Store, tokens *Tokens, webOrigin string) *CLI {
	return &CLI{Store: st, Tokens: tokens, WebOrigin: strings.TrimRight(webOrigin, "/")}
}

type DeviceAuthorization struct {
	DeviceCode      string
	UserCode        string
	VerificationURI string
	ExpiresIn       int
	Interval        int
}

type DeviceToken struct {
	AccessToken string
	TokenType   string
}

func (c *CLI) Start(ctx context.Context, clientName string) (DeviceAuthorization, error) {
	clientName = strings.TrimSpace(clientName)
	if clientName == "" {
		clientName = "Hot Potato CLI"
	}
	deviceRaw, err := randomHex(32)
	if err != nil {
		return DeviceAuthorization{}, apperr.Internal()
	}
	userCode, err := newUserCode()
	if err != nil {
		return DeviceAuthorization{}, apperr.Internal()
	}
	if _, err := c.Store.CreateDeviceCode(
		ctx, c.Store.Pool, auth.HashToken(deviceRaw), userCode, clientName,
		deviceInterval, time.Now().Add(deviceCodeTTL),
	); err != nil {
		if store.IsUniqueViolation(err) {
			return DeviceAuthorization{}, apperr.Conflict("user_code_conflict", "请重试。")
		}
		return DeviceAuthorization{}, apperr.Cause(err)
	}
	return DeviceAuthorization{
		DeviceCode:      deviceRaw,
		UserCode:        userCode,
		VerificationURI: c.WebOrigin + "/cli/authorize",
		ExpiresIn:       int(deviceCodeTTL.Seconds()),
		Interval:        deviceInterval,
	}, nil
}

func (c *CLI) Token(ctx context.Context, deviceCode string) (DeviceToken, error) {
	device, err := c.Store.DeviceCodeByHash(
		ctx, c.Store.Pool, auth.HashToken(strings.TrimSpace(deviceCode)),
	)
	if err != nil {
		if store.IsNotFound(err) {
			return DeviceToken{}, apperr.BadRequest("invalid_device_code", "设备码无效。")
		}
		return DeviceToken{}, apperr.Cause(err)
	}
	if device.ExpiresAt.Before(time.Now()) && device.Status != "consumed" {
		if device.Status == "pending" || device.Status == "approved" {
			_ = c.Store.DenyDeviceCode(ctx, c.Store.Pool, device.UserCode)
		}
		return DeviceToken{}, apperr.BadRequest("expired_token", "设备码已过期。")
	}
	switch device.Status {
	case "pending":
		return DeviceToken{}, apperr.BadRequest("authorization_pending", "等待用户在浏览器中确认。")
	case "denied":
		return DeviceToken{}, apperr.BadRequest("access_denied", "用户拒绝了这次授权。")
	case "consumed", "expired":
		return DeviceToken{}, apperr.BadRequest("invalid_device_code", "设备码无效。")
	case "approved":
	default:
		return DeviceToken{}, apperr.BadRequest("invalid_device_code", "设备码无效。")
	}
	consumed, err := c.Store.ConsumeDeviceCode(
		ctx, c.Store.Pool, auth.HashToken(strings.TrimSpace(deviceCode)),
	)
	if err != nil {
		return DeviceToken{}, apperr.Cause(err)
	}
	if consumed.Status != "consumed" || consumed.UserID == nil {
		return DeviceToken{}, apperr.BadRequest("invalid_device_code", "设备码无效。")
	}
	workspaceID := ""
	if consumed.WorkspaceID != nil {
		workspaceID = *consumed.WorkspaceID
	}
	creation, err := c.Tokens.CreateForCLI(
		ctx, *consumed.UserID, workspaceID, consumed.ClientName,
	)
	if err != nil {
		return DeviceToken{}, err
	}
	_ = c.Store.AttachDeviceToken(ctx, c.Store.Pool, consumed.ID, creation.Token.ID)
	return DeviceToken{AccessToken: creation.Raw, TokenType: "Bearer"}, nil
}

func (c *CLI) Approve(ctx context.Context, userCode, userID, workspaceID string) error {
	userCode = normalizeUserCode(userCode)
	if _, err := c.Store.ApproveDeviceCode(ctx, c.Store.Pool, userCode, userID, workspaceID); err != nil {
		if store.IsNotFound(err) {
			return apperr.BadRequest("invalid_user_code", "确认码无效或已过期。")
		}
		return apperr.Cause(err)
	}
	return nil
}

func (c *CLI) Deny(ctx context.Context, userCode string) error {
	userCode = normalizeUserCode(userCode)
	if err := c.Store.DenyDeviceCode(ctx, c.Store.Pool, userCode); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func newUserCode() (string, error) {
	raw, err := randomHex(4)
	if err != nil {
		return "", err
	}
	alphabet := "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
	letters := make([]byte, 8)
	for index := 0; index < 8; index++ {
		value := 0
		if index < 8 {
			hexDigit := raw[index]
			if hexDigit >= '0' && hexDigit <= '9' {
				value = int(hexDigit - '0')
			} else {
				value = int(hexDigit-'a') + 10
			}
		}
		letters[index] = alphabet[value%len(alphabet)]
	}
	return string(letters[:4]) + "-" + string(letters[4:]), nil
}

func normalizeUserCode(value string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, " ", "")
	if len(value) == 8 && !strings.Contains(value, "-") {
		value = value[:4] + "-" + value[4:]
	}
	return value
}
