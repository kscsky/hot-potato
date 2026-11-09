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

const (
	SessionTTL          = 30 * 24 * time.Hour
	EmailVerifyTokenTTL = 24 * time.Hour
	PasswordResetTTL    = time.Hour
)

type Auth struct {
	Store           *store.Store
	Secret          []byte
	SessionTTL      time.Duration
	Email           Emailer
	AutoVerifyEmail bool
}

func NewAuth(st *store.Store, secret []byte) *Auth {
	return &Auth{Store: st, Secret: secret, SessionTTL: SessionTTL}
}

type RegisterInput struct {
	Email       string
	Password    string
	DisplayName string
	DeviceName  string
	Platform    string
	AppVersion  string
	IP          string
}

type LoginInput struct {
	Email         string
	Password      string
	PreviousToken string
	DeviceName    string
	Platform      string
	AppVersion    string
	IP            string
}

type AuthResult struct {
	User               domain.User
	Memberships        []domain.MeMembership
	SessionToken       string
	CSRFToken          string
	DevVerificationURL string
}

func (a *Auth) Register(ctx context.Context, input RegisterInput) (AuthResult, error) {
	email := auth.NormalizeEmail(input.Email)
	displayName := strings.TrimSpace(input.DisplayName)

	fields := map[string]string{}
	if !auth.ValidEmail(email) {
		fields["email"] = "请输入有效的邮箱地址。"
	}
	if len(input.Password) < 8 {
		fields["password"] = "密码至少 8 个字符。"
	} else if len(input.Password) > 200 {
		fields["password"] = "密码最多 200 个字符。"
	}
	if displayName == "" {
		fields["display_name"] = "请填写显示名称。"
	} else if utf8.RuneCountInString(displayName) > 80 {
		fields["display_name"] = "显示名称最多 80 个字符。"
	}
	if len(fields) > 0 {
		return AuthResult{}, apperr.Validation(fields)
	}

	passwordHash, err := auth.HashPassword(input.Password)
	if err != nil {
		return AuthResult{}, apperr.Internal()
	}
	rawToken, tokenHash, err := auth.NewSessionToken()
	if err != nil {
		return AuthResult{}, apperr.Internal()
	}
	csrfToken, err := auth.NewCSRFToken(a.Secret)
	if err != nil {
		return AuthResult{}, apperr.Internal()
	}
	var verifyRaw, verifyHash string
	if !a.AutoVerifyEmail {
		verifyRaw, verifyHash, err = auth.NewSessionToken()
		if err != nil {
			return AuthResult{}, apperr.Internal()
		}
	}

	tx, err := a.Store.Pool.Begin(ctx)
	if err != nil {
		return AuthResult{}, apperr.Internal()
	}
	defer func() { _ = tx.Rollback(ctx) }()

	user, err := a.Store.CreateUser(ctx, tx, email, passwordHash, displayName)
	if err != nil {
		if store.IsUniqueViolation(err) {
			return AuthResult{}, apperr.Conflict("email_taken", "这个邮箱已经注册过了。")
		}
		return AuthResult{}, apperr.Internal()
	}
	workspaceSlug, err := a.registrationWorkspaceSlug(ctx, tx, email, user.ID)
	if err != nil {
		return AuthResult{}, apperr.Internal()
	}
	workspace, err := a.Store.CreateWorkspace(ctx, tx, displayName, workspaceSlug, user.ID)
	if err != nil {
		return AuthResult{}, apperr.Internal()
	}
	if err := a.Store.CreateMembership(ctx, tx, workspace.ID, user.ID, "owner"); err != nil {
		return AuthResult{}, apperr.Internal()
	}
	if err := a.Store.EnsureWorkspaceQuota(ctx, tx, workspace.ID); err != nil {
		return AuthResult{}, apperr.Internal()
	}
	if _, err := a.Store.CreateSession(ctx, tx, user.ID, tokenHash, time.Now().Add(a.SessionTTL)); err != nil {
		return AuthResult{}, apperr.Internal()
	}
	platform := strings.TrimSpace(input.Platform)
	if platform == "" {
		platform = "web"
	}
	if err := a.Store.SetSessionDeviceByHash(
		ctx, tx, tokenHash, truncateRunes(strings.TrimSpace(input.DeviceName), 200),
		platform, truncateRunes(strings.TrimSpace(input.AppVersion), 40), input.IP,
	); err != nil {
		return AuthResult{}, apperr.Internal()
	}
	if a.AutoVerifyEmail {
		if err := a.Store.MarkEmailVerified(ctx, tx, user.ID); err != nil {
			return AuthResult{}, apperr.Internal()
		}
	} else if err := a.Store.CreateEmailVerificationToken(
		ctx, tx, user.ID, verifyHash, time.Now().Add(EmailVerifyTokenTTL),
	); err != nil {
		return AuthResult{}, apperr.Internal()
	}
	if err := tx.Commit(ctx); err != nil {
		return AuthResult{}, apperr.Internal()
	}

	result := AuthResult{
		User: user,
		Memberships: []domain.MeMembership{{
			WorkspaceID:        workspace.ID,
			WorkspaceName:      workspace.Name,
			WorkspaceSlug:      workspace.Slug,
			Role:               "owner",
			WorkspaceCreatedAt: workspace.CreatedAt,
		}},
		SessionToken: rawToken,
		CSRFToken:    csrfToken,
	}
	if a.AutoVerifyEmail {
		now := time.Now()
		result.User.EmailVerifiedAt = &now
	} else {
		verifyURL := a.Email.link("/verify-email", verifyRaw)
		a.Email.send(ctx, user.Email, "验证你的 Hot Potato 邮箱", verificationEmailBody(user.DisplayName, verifyURL))
		if a.Email.ExposeDevLinks {
			result.DevVerificationURL = verifyURL
		}
	}
	return result, nil
}

func (a *Auth) registrationWorkspaceSlug(
	ctx context.Context, db store.DB, email, userID string,
) (string, error) {
	local := email
	if at := strings.Index(email, "@"); at > 0 {
		local = email[:at]
	}
	base := auth.DeriveSlug(local)
	if !auth.ValidSlug(base) {
		base = "workspace"
	}
	_, err := a.Store.WorkspaceByIdentifier(ctx, db, base)
	if err == nil {
		suffix := strings.ReplaceAll(userID, "-", "")
		if len(suffix) > 8 {
			suffix = suffix[:8]
		}
		limit := 48 - len(suffix) - 1
		if len(base) > limit {
			base = strings.Trim(base[:limit], "-")
		}
		candidate := base + "-" + suffix
		if auth.ValidSlug(candidate) {
			return candidate, nil
		}
		return "workspace-" + suffix, nil
	}
	if store.IsNotFound(err) {
		return base, nil
	}
	return "", err
}

func verificationEmailBody(displayName, link string) string {
	return "你好 " + displayName + "：\n\n" +
		"请打开下面的链接验证你的 Hot Potato 邮箱，链接 24 小时内有效：\n\n" +
		link + "\n\n" +
		"如果这不是你发起的注册，忽略这封邮件即可。\n"
}

func (a *Auth) Login(ctx context.Context, input LoginInput) (AuthResult, error) {
	email := auth.NormalizeEmail(input.Email)

	fields := map[string]string{}
	if !auth.ValidEmail(email) {
		fields["email"] = "请输入有效的邮箱地址。"
	}
	if input.Password == "" {
		fields["password"] = "请输入密码。"
	}
	if len(fields) > 0 {
		return AuthResult{}, apperr.Validation(fields)
	}

	user, err := a.Store.UserByEmail(ctx, a.Store.Pool, email)
	if err != nil {
		if store.IsNotFound(err) {
			auth.BurnPasswordCheck(input.Password)
			return AuthResult{}, invalidCredentials()
		}
		return AuthResult{}, apperr.Internal()
	}
	if !auth.VerifyPassword(user.PasswordHash, input.Password) {
		return AuthResult{}, invalidCredentials()
	}

	rawToken, tokenHash, err := auth.NewSessionToken()
	if err != nil {
		return AuthResult{}, apperr.Internal()
	}
	csrfToken, err := auth.NewCSRFToken(a.Secret)
	if err != nil {
		return AuthResult{}, apperr.Internal()
	}

	tx, err := a.Store.Pool.Begin(ctx)
	if err != nil {
		return AuthResult{}, apperr.Internal()
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := a.Store.CreateSession(ctx, tx, user.ID, tokenHash, time.Now().Add(a.SessionTTL)); err != nil {
		return AuthResult{}, apperr.Internal()
	}
	platform := strings.TrimSpace(input.Platform)
	if platform == "" {
		platform = "web"
	}
	if err := a.Store.SetSessionDeviceByHash(
		ctx, tx, tokenHash, truncateRunes(strings.TrimSpace(input.DeviceName), 200),
		platform, truncateRunes(strings.TrimSpace(input.AppVersion), 40), input.IP,
	); err != nil {
		return AuthResult{}, apperr.Internal()
	}
	if input.PreviousToken != "" && input.PreviousToken != rawToken {
		if err := a.Store.DeleteSessionByHash(ctx, tx, auth.HashToken(input.PreviousToken)); err != nil {
			return AuthResult{}, apperr.Internal()
		}
	}
	memberships, err := a.Store.MembershipsForUser(ctx, tx, user.ID)
	if err != nil {
		return AuthResult{}, apperr.Internal()
	}
	if err := tx.Commit(ctx); err != nil {
		return AuthResult{}, apperr.Internal()
	}

	return AuthResult{
		User:         user,
		Memberships:  memberships,
		SessionToken: rawToken,
		CSRFToken:    csrfToken,
	}, nil
}

func (a *Auth) IssueSession(
	ctx context.Context, user domain.User,
) (sessionToken, csrfToken string, err error) {
	rawToken, tokenHash, err := auth.NewSessionToken()
	if err != nil {
		return "", "", err
	}
	csrfToken, err = auth.NewCSRFToken(a.Secret)
	if err != nil {
		return "", "", err
	}
	if _, err := a.Store.CreateSession(
		ctx, a.Store.Pool, user.ID, tokenHash, time.Now().Add(a.SessionTTL),
	); err != nil {
		return "", "", err
	}
	return rawToken, csrfToken, nil
}

func (a *Auth) Logout(ctx context.Context, rawToken string) error {
	if rawToken == "" {
		return nil
	}
	if err := a.Store.DeleteSessionByHash(ctx, a.Store.Pool, auth.HashToken(rawToken)); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func (a *Auth) Authenticate(ctx context.Context, rawToken string) (domain.User, error) {
	if rawToken == "" {
		return domain.User{}, apperr.Unauthorized()
	}
	session, user, err := a.Store.SessionWithUser(ctx, a.Store.Pool, auth.HashToken(rawToken))
	if err != nil {
		if store.IsNotFound(err) {
			return domain.User{}, apperr.Unauthorized()
		}
		return domain.User{}, apperr.Internal()
	}
	_ = a.Store.TouchSession(ctx, a.Store.Pool, session.ID, time.Now().Add(a.SessionTTL))
	return user, nil
}

func (a *Auth) MembershipsForUser(ctx context.Context, userID string) ([]domain.MeMembership, error) {
	memberships, err := a.Store.MembershipsForUser(ctx, a.Store.Pool, userID)
	if err != nil {
		return nil, apperr.Internal()
	}
	return memberships, nil
}

func invalidCredentials() *apperr.Error {
	return apperr.New(401, "invalid_credentials", "邮箱或密码不正确。")
}
