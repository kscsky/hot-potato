package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/auth"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/store"
)

type Organizations struct {
	Store               *store.Store
	WorkspaceService    *Workspaces
	Auth                *Auth
	Box                 *SecretBox
	PublicURL           string
	WebOrigin           string
	PortalURL           string
	WebhookSecret       string
	StripeSecretKey     string
	StripeWebhookSecret string
	StripeAPIBase       string
	PriceTeam           string
	PriceEnterprise     string
	Client              *http.Client
}

func NewOrganizations(
	st *store.Store, workspaces *Workspaces, authService *Auth,
	sessionSecret []byte, publicURL, webOrigin, portalURL, webhookSecret string,
) *Organizations {
	return &Organizations{
		Store: st, WorkspaceService: workspaces, Auth: authService,
		Box: NewSecretBox(sessionSecret), PublicURL: strings.TrimRight(publicURL, "/"),
		WebOrigin: strings.TrimRight(webOrigin, "/"), PortalURL: strings.TrimRight(portalURL, "/"),
		WebhookSecret: webhookSecret,
		Client:        &http.Client{Timeout: 15 * time.Second},
	}
}

func (o *Organizations) List(
	ctx context.Context, userID string,
) ([]domain.Organization, error) {
	items, err := o.Store.OrganizationsForUser(ctx, o.Store.Pool, userID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return items, nil
}

func (o *Organizations) Get(
	ctx context.Context, identifier, userID string,
) (domain.Organization, string, error) {
	org, role, err := o.Store.OrganizationForUser(
		ctx, o.Store.Pool, identifier, userID,
	)
	if err != nil {
		if store.IsNotFound(err) {
			return domain.Organization{}, "", apperr.NotFound("org_not_found", "找不到组织")
		}
		return domain.Organization{}, "", apperr.Cause(err)
	}
	return org, role, nil
}

func (o *Organizations) Create(
	ctx context.Context, userID, name, slugInput string,
) (domain.Organization, error) {
	name = strings.TrimSpace(name)
	slug := strings.TrimSpace(strings.ToLower(slugInput))
	if slug == "" {
		slug = auth.DeriveSlug(name)
	}
	fields := map[string]string{}
	if name == "" || utf8.RuneCountInString(name) > 120 {
		fields["name"] = "名称必须在 1 到 120 个字符之间。"
	}
	if !auth.ValidSlug(slug) {
		fields["slug"] = "请使用 2–48 个小写字母、数字和连字符。"
	}
	if len(fields) > 0 {
		return domain.Organization{}, apperr.Validation(fields)
	}
	tx, err := o.Store.Pool.Begin(ctx)
	if err != nil {
		return domain.Organization{}, apperr.Internal()
	}
	defer func() { _ = tx.Rollback(ctx) }()
	org, err := o.Store.CreateOrganization(ctx, tx, name, slug, userID)
	if err != nil {
		if store.IsUniqueViolation(err) {
			return domain.Organization{}, apperr.Conflict("org_slug_taken", "这个组织标识已经被占用。")
		}
		return domain.Organization{}, apperr.Cause(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Organization{}, apperr.Cause(err)
	}
	return org, nil
}

func (o *Organizations) Update(
	ctx context.Context, identifier, userID, name string,
) (domain.Organization, error) {
	org, role, err := o.Get(ctx, identifier, userID)
	if err != nil {
		return domain.Organization{}, err
	}
	if role != "owner" && role != "admin" {
		return domain.Organization{}, apperr.Forbidden("forbidden", "只有组织所有者和管理员可以修改组织。")
	}
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 120 {
		return domain.Organization{}, apperr.Validation(map[string]string{
			"name": "名称必须在 1 到 120 个字符之间。",
		})
	}
	return o.Store.UpdateOrganization(ctx, o.Store.Pool, org.ID, name)
}

func (o *Organizations) Delete(
	ctx context.Context, identifier, userID string,
) error {
	org, role, err := o.Get(ctx, identifier, userID)
	if err != nil {
		return err
	}
	if role != "owner" {
		return apperr.Forbidden("forbidden", "只有组织所有者可以删除组织。")
	}
	workspaces, err := o.Store.OrganizationWorkspaceIDs(ctx, o.Store.Pool, org.ID)
	if err != nil {
		return apperr.Cause(err)
	}
	if len(workspaces) > 0 {
		return apperr.Conflict("org_has_workspaces", "请先解绑所有工作区。")
	}
	subscription, err := o.Store.OrganizationSubscription(ctx, o.Store.Pool, org.ID)
	if err != nil {
		return apperr.Cause(err)
	}
	if subscription.Plan != "free" || subscription.ExternalID != "" {
		return apperr.Conflict("org_has_subscription", "请先取消订阅。")
	}
	if err := o.Store.DeleteOrganization(ctx, o.Store.Pool, org.ID); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func (o *Organizations) Members(
	ctx context.Context, identifier, userID string,
) ([]domain.OrganizationMember, error) {
	org, _, err := o.Get(ctx, identifier, userID)
	if err != nil {
		return nil, err
	}
	members, err := o.Store.OrganizationMembers(ctx, o.Store.Pool, org.ID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return members, nil
}

var orgRoles = map[string]bool{
	"owner": true, "admin": true, "billing": true, "member": true,
}

func (o *Organizations) AddMember(
	ctx context.Context, identifier, actorID, email, role string,
) error {
	org, actorRole, err := o.Get(ctx, identifier, actorID)
	if err != nil {
		return err
	}
	if actorRole != "owner" && actorRole != "admin" {
		return apperr.Forbidden("forbidden", "只有组织所有者和管理员可以添加成员。")
	}
	role = strings.TrimSpace(role)
	if !orgRoles[role] {
		return apperr.Validation(map[string]string{"role": "未知的组织角色。"})
	}
	user, err := o.Store.UserByEmail(ctx, o.Store.Pool, strings.ToLower(strings.TrimSpace(email)))
	if err != nil {
		if store.IsNotFound(err) {
			return apperr.Validation(map[string]string{
				"email": "该用户还没有注册 Hot Potato。",
			})
		}
		return apperr.Cause(err)
	}
	if err := o.Store.AddOrganizationMember(ctx, o.Store.Pool, org.ID, user.ID, role); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func (o *Organizations) UpdateMemberRole(
	ctx context.Context, identifier, actorID, targetUserID, role string,
) error {
	org, actorRole, err := o.Get(ctx, identifier, actorID)
	if err != nil {
		return err
	}
	if actorRole != "owner" && actorRole != "admin" {
		return apperr.Forbidden("forbidden", "只有组织所有者和管理员可以修改成员角色。")
	}
	if !orgRoles[strings.TrimSpace(role)] {
		return apperr.Validation(map[string]string{"role": "未知的组织角色。"})
	}
	if role != "owner" {
		if err := o.ensureAnotherOwner(ctx, org.ID, targetUserID); err != nil {
			return err
		}
	}
	if err := o.Store.UpdateOrganizationMemberRole(
		ctx, o.Store.Pool, org.ID, targetUserID, role,
	); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func (o *Organizations) RemoveMember(
	ctx context.Context, identifier, actorID, targetUserID string,
) error {
	org, actorRole, err := o.Get(ctx, identifier, actorID)
	if err != nil {
		return err
	}
	if actorRole != "owner" && actorRole != "admin" {
		return apperr.Forbidden("forbidden", "只有组织所有者和管理员可以移除成员。")
	}
	if err := o.ensureAnotherOwner(ctx, org.ID, targetUserID); err != nil {
		return err
	}
	if err := o.Store.RemoveOrganizationMember(
		ctx, o.Store.Pool, org.ID, targetUserID,
	); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func (o *Organizations) ensureAnotherOwner(
	ctx context.Context, orgID, excludingUserID string,
) error {
	members, err := o.Store.OrganizationMembers(ctx, o.Store.Pool, orgID)
	if err != nil {
		return apperr.Cause(err)
	}
	owners := 0
	targetIsOwner := false
	for _, member := range members {
		if member.Role == "owner" {
			owners++
			if member.UserID == excludingUserID {
				targetIsOwner = true
			}
		}
	}
	if targetIsOwner && owners <= 1 {
		return apperr.Conflict("last_owner", "组织必须至少保留一个所有者。")
	}
	return nil
}

func (o *Organizations) Workspaces(
	ctx context.Context, identifier, userID string,
) ([]domain.Workspace, error) {
	org, _, err := o.Get(ctx, identifier, userID)
	if err != nil {
		return nil, err
	}
	ids, err := o.Store.OrganizationWorkspaceIDs(ctx, o.Store.Pool, org.ID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	items := make([]domain.Workspace, 0, len(ids))
	for _, id := range ids {
		workspace, err := o.Store.WorkspaceByIdentifier(ctx, o.Store.Pool, id)
		if err != nil {
			continue
		}
		items = append(items, workspace)
	}
	return items, nil
}

func (o *Organizations) CreateWorkspace(
	ctx context.Context, identifier, userID, name, slug string,
) (domain.Workspace, error) {
	org, role, err := o.Get(ctx, identifier, userID)
	if err != nil {
		return domain.Workspace{}, err
	}
	if role != "owner" && role != "admin" {
		return domain.Workspace{}, apperr.Forbidden("forbidden", "只有组织所有者和管理员可以创建工作区。")
	}
	workspace, _, err := o.WorkspaceService.Create(ctx, userID, name, slug)
	if err != nil {
		return domain.Workspace{}, err
	}
	if err := o.Store.BindOrganizationWorkspace(
		ctx, o.Store.Pool, org.ID, workspace.ID,
	); err != nil {
		return domain.Workspace{}, apperr.Cause(err)
	}
	return workspace, nil
}

func (o *Organizations) BindWorkspace(
	ctx context.Context, identifier, userID, workspaceID string,
) error {
	org, role, err := o.Get(ctx, identifier, userID)
	if err != nil {
		return err
	}
	if role != "owner" && role != "admin" {
		return apperr.Forbidden("forbidden", "只有组织所有者和管理员可以绑定工作区。")
	}
	workspace, err := o.Store.WorkspaceByIdentifier(ctx, o.Store.Pool, workspaceID)
	if err != nil {
		return apperr.Validation(map[string]string{"workspace_id": "找不到工作区。"})
	}
	membership, err := o.Store.MembershipFor(ctx, o.Store.Pool, workspace.ID, userID)
	if err != nil || !membership.CanManage() {
		return apperr.Forbidden("forbidden", "你需要是工作区所有者或管理员。")
	}
	if err := o.Store.BindOrganizationWorkspace(
		ctx, o.Store.Pool, org.ID, workspace.ID,
	); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func (o *Organizations) UnbindWorkspace(
	ctx context.Context, identifier, userID, workspaceID string,
) error {
	org, role, err := o.Get(ctx, identifier, userID)
	if err != nil {
		return err
	}
	if role != "owner" && role != "admin" {
		return apperr.Forbidden("forbidden", "只有组织所有者和管理员可以解绑工作区。")
	}
	if err := o.Store.UnbindOrganizationWorkspace(
		ctx, o.Store.Pool, org.ID, workspaceID,
	); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

type SSOStatus struct {
	Issuer    string
	ClientID  string
	Enabled   bool
	Enforce   bool
	HasSecret bool
}

func (o *Organizations) SSOStatus(
	ctx context.Context, identifier, userID string,
) (SSOStatus, error) {
	org, role, err := o.Get(ctx, identifier, userID)
	if err != nil {
		return SSOStatus{}, err
	}
	if role != "owner" && role != "admin" {
		return SSOStatus{}, apperr.Forbidden("forbidden", "只有组织所有者和管理员可以查看 SSO 配置。")
	}
	issuer, clientID, secret, enabled, enforce, err := o.Store.OrganizationSSO(
		ctx, o.Store.Pool, org.ID,
	)
	if err != nil {
		if store.IsNotFound(err) {
			return SSOStatus{}, nil
		}
		return SSOStatus{}, apperr.Cause(err)
	}
	return SSOStatus{
		Issuer: issuer, ClientID: clientID, Enabled: enabled,
		Enforce: enforce, HasSecret: secret != "",
	}, nil
}

func (o *Organizations) ConfigureSSO(
	ctx context.Context, identifier, userID, issuer, clientID, clientSecret string,
	enabled, enforce bool,
) error {
	org, role, err := o.Get(ctx, identifier, userID)
	if err != nil {
		return err
	}
	if role != "owner" {
		return apperr.Forbidden("forbidden", "只有组织所有者可以配置 SSO。")
	}
	issuer = strings.TrimSpace(issuer)
	clientID = strings.TrimSpace(clientID)
	fields := map[string]string{}
	if issuer == "" || !strings.HasPrefix(issuer, "https://") {
		fields["issuer"] = "issuer 必须是 HTTPS 地址。"
	}
	if clientID == "" {
		fields["client_id"] = "请填写 client_id。"
	}
	if enabled {
		domains, err := o.Store.OrganizationDomains(ctx, o.Store.Pool, org.ID)
		if err != nil {
			return apperr.Cause(err)
		}
		verified := false
		for _, domain := range domains {
			if domain.VerifiedAt != nil {
				verified = true
				break
			}
		}
		if !verified {
			fields["enabled"] = "启用 SSO 前至少需要验证一个域名。"
		}
	}
	if len(fields) > 0 {
		return apperr.Validation(fields)
	}
	encrypted := ""
	if strings.TrimSpace(clientSecret) != "" {
		encrypted, err = o.Box.Encrypt(strings.TrimSpace(clientSecret))
		if err != nil {
			return apperr.Internal()
		}
	} else {
		_, _, existing, _, _, configErr := o.Store.OrganizationSSO(ctx, o.Store.Pool, org.ID)
		if configErr == nil {
			encrypted = existing
		} else if store.IsNotFound(configErr) {
			return apperr.Validation(map[string]string{"client_secret": "请填写 client_secret。"})
		} else {
			return apperr.Cause(configErr)
		}
	}
	if err := o.Store.UpsertOrganizationSSO(
		ctx, o.Store.Pool, org.ID, issuer, clientID, encrypted, enabled, enforce,
	); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func (o *Organizations) DeleteSSO(
	ctx context.Context, identifier, userID string,
) error {
	org, role, err := o.Get(ctx, identifier, userID)
	if err != nil {
		return err
	}
	if role != "owner" {
		return apperr.Forbidden("forbidden", "只有组织所有者可以删除 SSO 配置。")
	}
	owners, err := o.Store.CountOrganizationOwners(ctx, o.Store.Pool, org.ID)
	if err != nil {
		return apperr.Cause(err)
	}
	if owners < 1 {
		return apperr.Conflict("last_owner", "组织必须至少保留一个所有者。")
	}
	if err := o.Store.DeleteOrganizationSSO(ctx, o.Store.Pool, org.ID); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func (o *Organizations) Domains(
	ctx context.Context, identifier, userID string,
) ([]domain.OrgDomain, error) {
	org, role, err := o.Get(ctx, identifier, userID)
	if err != nil {
		return nil, err
	}
	if role != "owner" && role != "admin" {
		return nil, apperr.Forbidden("forbidden", "只有组织所有者和管理员可以查看域名。")
	}
	items, err := o.Store.OrganizationDomains(ctx, o.Store.Pool, org.ID)
	if err != nil {
		return nil, apperr.Cause(err)
	}
	return items, nil
}

func (o *Organizations) AddDomain(
	ctx context.Context, identifier, userID, domainName string,
) (domain.OrgDomain, error) {
	org, role, err := o.Get(ctx, identifier, userID)
	if err != nil {
		return domain.OrgDomain{}, err
	}
	if role != "owner" && role != "admin" {
		return domain.OrgDomain{}, apperr.Forbidden("forbidden", "只有组织所有者和管理员可以添加域名。")
	}
	domainName = strings.ToLower(strings.TrimSpace(domainName))
	if domainName == "" || !strings.Contains(domainName, ".") {
		return domain.OrgDomain{}, apperr.Validation(map[string]string{"domain": "请填写有效域名。"})
	}
	token, err := randomHex(16)
	if err != nil {
		return domain.OrgDomain{}, apperr.Internal()
	}
	item, err := o.Store.AddOrganizationDomain(
		ctx, o.Store.Pool, org.ID, domainName, "hotpotato-verify="+token,
	)
	if err != nil {
		if store.IsUniqueViolation(err) {
			return domain.OrgDomain{}, apperr.Conflict("domain_taken", "这个域名已经被使用。")
		}
		return domain.OrgDomain{}, apperr.Cause(err)
	}
	return item, nil
}

func (o *Organizations) VerifyDomain(
	ctx context.Context, identifier, userID, domainID string,
) error {
	org, role, err := o.Get(ctx, identifier, userID)
	if err != nil {
		return err
	}
	if role != "owner" && role != "admin" {
		return apperr.Forbidden("forbidden", "只有组织所有者和管理员可以验证域名。")
	}
	item, err := o.Store.OrganizationDomainByID(ctx, o.Store.Pool, org.ID, domainID)
	if err != nil {
		if store.IsNotFound(err) {
			return apperr.NotFound("domain_not_found", "找不到域名")
		}
		return apperr.Cause(err)
	}
	records, err := netLookupTXT(item.Domain)
	if err != nil {
		return apperr.Conflict("domain_not_verified", "还没有找到 DNS TXT 记录。")
	}
	found := false
	for _, record := range records {
		if strings.TrimSpace(record) == item.VerifyToken {
			found = true
			break
		}
	}
	if !found {
		return apperr.Conflict("domain_not_verified", "DNS TXT 记录不匹配。")
	}
	if err := o.Store.MarkOrganizationDomainVerified(
		ctx, o.Store.Pool, org.ID, domainID,
	); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

func (o *Organizations) DeleteDomain(
	ctx context.Context, identifier, userID, domainID string,
) error {
	org, role, err := o.Get(ctx, identifier, userID)
	if err != nil {
		return err
	}
	if role != "owner" && role != "admin" {
		return apperr.Forbidden("forbidden", "只有组织所有者和管理员可以删除域名。")
	}
	if err := o.Store.DeleteOrganizationDomain(
		ctx, o.Store.Pool, org.ID, domainID,
	); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

type SSOStart struct {
	AuthorizeURL string
}

func (o *Organizations) StartSSO(
	ctx context.Context, identifier, email string,
) (SSOStart, error) {
	org, err := o.Store.OrganizationForIdentifier(ctx, o.Store.Pool, identifier)
	if err != nil {
		return SSOStart{}, apperr.NotFound("org_not_found", "找不到组织")
	}
	issuer, clientID, encrypted, enabled, _, err := o.Store.OrganizationSSO(
		ctx, o.Store.Pool, org.ID,
	)
	if err != nil || !enabled {
		return SSOStart{}, apperr.NotFound("sso_not_enabled", "组织没有启用 SSO。")
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || !strings.Contains(email, "@") {
		return SSOStart{}, apperr.Validation(map[string]string{"email": "请填写邮箱。"})
	}
	domainName := email[strings.LastIndex(email, "@")+1:]
	domainItem, err := o.Store.VerifiedOrganizationDomainByName(
		ctx, o.Store.Pool, org.ID, domainName,
	)
	if err != nil || domainItem.VerifiedAt == nil {
		return SSOStart{}, apperr.Validation(map[string]string{
			"email": "这个邮箱域名还没有验证。",
		})
	}
	secret, err := o.Box.Decrypt(encrypted)
	if err != nil {
		return SSOStart{}, apperr.Internal()
	}
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return SSOStart{}, apperr.New(502, "sso_unavailable", "无法连接身份提供商。")
	}
	nonce, err := randomHex(16)
	if err != nil {
		return SSOStart{}, apperr.Internal()
	}
	state, err := randomHex(24)
	if err != nil {
		return SSOStart{}, apperr.Internal()
	}
	redirectURI := o.PublicURL + "/api/auth/sso/callback"
	if err := o.Store.CreateOrganizationSSOState(
		ctx, o.Store.Pool, state, org.ID, nonce, redirectURI, time.Now().Add(10*time.Minute),
	); err != nil {
		return SSOStart{}, apperr.Cause(err)
	}
	config := oauth2.Config{
		ClientID: clientID, ClientSecret: secret,
		Endpoint:    provider.Endpoint(),
		RedirectURL: redirectURI,
		Scopes:      []string{oidc.ScopeOpenID, "email", "profile"},
	}
	authURL := config.AuthCodeURL(state, oauth2.SetAuthURLParam("nonce", nonce))
	return SSOStart{AuthorizeURL: authURL}, nil
}

type SSOCallbackResult struct {
	Redirect     string
	SessionToken string
	CSRFToken    string
}

func (o *Organizations) SSOCallback(
	ctx context.Context, code, state string,
) (SSOCallbackResult, error) {
	orgID, nonce, redirectURI, err := o.Store.ConsumeOrganizationSSOState(
		ctx, o.Store.Pool, state,
	)
	if err != nil {
		return SSOCallbackResult{}, apperr.BadRequest("invalid_state", "SSO state 无效或已过期。")
	}
	org, err := o.Store.OrganizationByID(ctx, o.Store.Pool, orgID)
	if err != nil {
		return SSOCallbackResult{}, apperr.NotFound("org_not_found", "找不到组织")
	}
	issuer, clientID, encrypted, enabled, _, err := o.Store.OrganizationSSO(
		ctx, o.Store.Pool, orgID,
	)
	if err != nil || !enabled {
		return SSOCallbackResult{}, apperr.NotFound("sso_not_enabled", "组织没有启用 SSO。")
	}
	secret, err := o.Box.Decrypt(encrypted)
	if err != nil {
		return SSOCallbackResult{}, apperr.Internal()
	}
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return SSOCallbackResult{}, apperr.New(502, "sso_unavailable", "无法连接身份提供商。")
	}
	config := oauth2.Config{
		ClientID: clientID, ClientSecret: secret,
		Endpoint: provider.Endpoint(), RedirectURL: redirectURI,
		Scopes: []string{oidc.ScopeOpenID, "email", "profile"},
	}
	token, err := config.Exchange(ctx, code)
	if err != nil {
		return SSOCallbackResult{}, apperr.New(401, "sso_exchange_failed", "SSO 授权失败。")
	}
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return SSOCallbackResult{}, apperr.New(401, "sso_token_invalid", "身份提供商没有返回 id_token。")
	}
	idToken, err := provider.Verifier(&oidc.Config{ClientID: clientID}).Verify(ctx, rawIDToken)
	if err != nil || idToken.Nonce != nonce {
		return SSOCallbackResult{}, apperr.New(401, "sso_token_invalid", "id_token 校验失败。")
	}
	var claims struct {
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		Name          string `json:"name"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return SSOCallbackResult{}, apperr.New(401, "sso_token_invalid", "id_token 缺少必要字段。")
	}
	email := strings.ToLower(strings.TrimSpace(claims.Email))
	if email == "" || !claims.EmailVerified {
		return SSOCallbackResult{}, apperr.New(401, "sso_email_unverified", "身份提供商没有验证邮箱。")
	}
	domainName := email[strings.LastIndex(email, "@")+1:]
	domainItem, err := o.Store.VerifiedOrganizationDomainByName(
		ctx, o.Store.Pool, org.ID, domainName,
	)
	if err != nil || domainItem.VerifiedAt == nil {
		return SSOCallbackResult{}, apperr.Forbidden("sso_domain_not_allowed", "邮箱域名不属于该组织。")
	}
	user, err := o.Store.UserByEmail(ctx, o.Store.Pool, email)
	if err != nil {
		if !store.IsNotFound(err) {
			return SSOCallbackResult{}, apperr.Cause(err)
		}
		randomPassword, hashErr := randomHex(24)
		if hashErr != nil {
			return SSOCallbackResult{}, apperr.Internal()
		}
		passwordHash, hashErr := auth.HashPassword(randomPassword)
		if hashErr != nil {
			return SSOCallbackResult{}, apperr.Internal()
		}
		displayName := strings.TrimSpace(claims.Name)
		if displayName == "" {
			displayName = strings.Split(email, "@")[0]
		}
		user, err = o.Store.CreateUser(ctx, o.Store.Pool, email, passwordHash, displayName)
		if err != nil {
			return SSOCallbackResult{}, apperr.Cause(err)
		}
	}
	if !user.EmailVerified() {
		_ = o.Store.MarkEmailVerified(ctx, o.Store.Pool, user.ID)
	}
	if err := o.Store.AddOrganizationMember(
		ctx, o.Store.Pool, org.ID, user.ID, "member",
	); err != nil {
		return SSOCallbackResult{}, apperr.Cause(err)
	}
	sessionToken, csrfToken, err := o.Auth.IssueSession(ctx, user)
	if err != nil {
		return SSOCallbackResult{}, apperr.Cause(err)
	}
	redirect := o.WebOrigin + "/"
	if workspaces, err := o.Store.OrganizationWorkspaceIDs(
		ctx, o.Store.Pool, org.ID,
	); err == nil && len(workspaces) > 0 {
		if workspace, err := o.Store.WorkspaceByIdentifier(
			ctx, o.Store.Pool, workspaces[0],
		); err == nil {
			redirect = o.WebOrigin + "/w/" + workspace.Slug
		}
	}
	return SSOCallbackResult{
		Redirect: redirect, SessionToken: sessionToken, CSRFToken: csrfToken,
	}, nil
}

func (o *Organizations) Subscription(
	ctx context.Context, identifier, userID string,
) (domain.OrgSubscription, error) {
	org, role, err := o.Get(ctx, identifier, userID)
	if err != nil {
		return domain.OrgSubscription{}, err
	}
	if role != "owner" && role != "billing" {
		return domain.OrgSubscription{}, apperr.Forbidden("forbidden", "只有组织所有者和财务可以查看订阅。")
	}
	return o.Store.OrganizationSubscription(ctx, o.Store.Pool, org.ID)
}

func (o *Organizations) Entitlements(
	ctx context.Context, identifier, userID string,
) (domain.OrgEntitlements, error) {
	org, _, err := o.Get(ctx, identifier, userID)
	if err != nil {
		return domain.OrgEntitlements{}, err
	}
	subscription, err := o.Store.OrganizationSubscription(ctx, o.Store.Pool, org.ID)
	if err != nil {
		return domain.OrgEntitlements{}, apperr.Cause(err)
	}
	entitlements := entitlementsForPlan(subscription.Plan)
	entitlements.Status = subscription.Status
	entitlements.ReadOnly = subscriptionReadOnly(subscription)
	return entitlements, nil
}

func entitlementsForPlan(plan string) domain.OrgEntitlements {
	switch plan {
	case "team":
		return domain.OrgEntitlements{Plan: "team", Workspaces: 10, Members: 50, RunsPerMonth: 5000}
	case "enterprise":
		return domain.OrgEntitlements{Plan: "enterprise", Workspaces: -1, Members: -1, RunsPerMonth: -1}
	default:
		return domain.OrgEntitlements{Plan: "free", Workspaces: 1, Members: 5, RunsPerMonth: 100}
	}
}

func (o *Organizations) Usage(
	ctx context.Context, identifier, userID string,
) (domain.OrgUsage, error) {
	org, role, err := o.Get(ctx, identifier, userID)
	if err != nil {
		return domain.OrgUsage{}, err
	}
	if role != "owner" && role != "billing" {
		return domain.OrgUsage{}, apperr.Forbidden("forbidden", "只有组织所有者和财务可以查看用量。")
	}
	return o.Store.OrganizationUsage(ctx, o.Store.Pool, org.ID)
}

func (o *Organizations) BillingPortal(
	ctx context.Context, identifier, userID string,
) (string, error) {
	org, role, err := o.Get(ctx, identifier, userID)
	if err != nil {
		return "", err
	}
	if role != "owner" && role != "billing" {
		return "", apperr.Forbidden("forbidden", "只有组织所有者和财务可以打开账单门户。")
	}
	if o.PortalURL == "" {
		return "", apperr.New(503, "billing_not_configured", "账单门户未配置。")
	}
	sub, err := o.Store.OrganizationSubscription(ctx, o.Store.Pool, org.ID)
	if err != nil {
		return "", apperr.Cause(err)
	}
	query := url.Values{}
	query.Set("org", org.ID)
	query.Set("external_id", sub.ExternalID)
	return o.PortalURL + "?" + query.Encode(), nil
}

func (o *Organizations) BillingWebhook(
	ctx context.Context, signature string, rawBody []byte,
) error {
	if o.WebhookSecret == "" {
		return apperr.New(503, "billing_not_configured", "账单 webhook 未配置。")
	}
	mac := hmac.New(sha256.New, []byte(o.WebhookSecret))
	mac.Write(rawBody)
	provided := strings.TrimPrefix(strings.TrimSpace(signature), "sha256=")
	decoded, err := hex.DecodeString(provided)
	if err != nil || !hmac.Equal(decoded, mac.Sum(nil)) {
		return apperr.New(401, "webhook_signature_invalid", "webhook 签名无效。")
	}
	var payload struct {
		ID               string     `json:"id"`
		OrgID            string     `json:"org_id"`
		Plan             string     `json:"plan"`
		Status           string     `json:"status"`
		ExternalID       string     `json:"external_id"`
		CurrentPeriodEnd *time.Time `json:"current_period_end"`
	}
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return apperr.BadRequest("invalid_json", "webhook 负载无效。")
	}
	if payload.ID == "" || payload.OrgID == "" {
		return apperr.Validation(map[string]string{"id": "缺少事件 id 或组织。"})
	}
	switch payload.Status {
	case "active", "trialing", "past_due", "canceled":
	default:
		return apperr.Validation(map[string]string{"status": "未知订阅状态。"})
	}
	inserted, err := o.Store.InsertBillingEvent(ctx, o.Store.Pool, payload.ID)
	if err != nil {
		return apperr.Cause(err)
	}
	if !inserted {
		return nil
	}
	if err := o.Store.UpsertOrganizationSubscription(
		ctx, o.Store.Pool, payload.OrgID, payload.Plan, payload.Status,
		payload.ExternalID, payload.CurrentPeriodEnd,
	); err != nil {
		return apperr.Cause(err)
	}
	return nil
}

var netLookupTXT = net.LookupTXT
