package httpapi

import (
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
)

type organizationDTO struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Slug      string     `json:"slug"`
	CreatedAt time.Time  `json:"created_at"`
	DeletedAt *time.Time `json:"deleted_at"`
}

type organizationMemberDTO struct {
	UserID      string    `json:"user_id"`
	DisplayName string    `json:"display_name"`
	Email       string    `json:"email"`
	Role        string    `json:"role"`
	CreatedAt   time.Time `json:"created_at"`
}

type organizationMembersResponse struct {
	Members []organizationMemberDTO `json:"members"`
}

type organizationsResponse struct {
	Organizations []organizationDTO `json:"organizations"`
}

type orgDomainDTO struct {
	ID          string     `json:"id"`
	Domain      string     `json:"domain"`
	VerifyToken string     `json:"verify_token"`
	VerifiedAt  *time.Time `json:"verified_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

type orgDomainsResponse struct {
	Domains []orgDomainDTO `json:"domains"`
}

type ssoStatusDTO struct {
	Issuer    string `json:"issuer"`
	ClientID  string `json:"client_id"`
	Enabled   bool   `json:"enabled"`
	Enforce   bool   `json:"enforce"`
	HasSecret bool   `json:"has_secret"`
}

type subscriptionDTO struct {
	Plan             string     `json:"plan"`
	Status           string     `json:"status"`
	CurrentPeriodEnd *time.Time `json:"current_period_end"`
}

type entitlementsDTO struct {
	Plan         string `json:"plan"`
	Status       string `json:"status"`
	Workspaces   int    `json:"workspaces"`
	Members      int    `json:"members"`
	RunsPerMonth int    `json:"runs_per_month"`
	ReadOnly     bool   `json:"read_only"`
}

type usageDTO struct {
	Runs       int `json:"runs"`
	Issues     int `json:"issues"`
	Members    int `json:"members"`
	Workspaces int `json:"workspaces"`
}

func toOrganizationDTO(org domain.Organization) organizationDTO {
	return organizationDTO{
		ID: org.ID, Name: org.Name, Slug: org.Slug,
		CreatedAt: org.CreatedAt, DeletedAt: org.DeletedAt,
	}
}

func toOrgDomainDTO(item domain.OrgDomain) orgDomainDTO {
	return orgDomainDTO{
		ID: item.ID, Domain: item.Domain, VerifyToken: item.VerifyToken,
		VerifiedAt: item.VerifiedAt, CreatedAt: item.CreatedAt,
	}
}

func (s *Server) handleListOrganizations(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	items, err := s.saas.List(r.Context(), user.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	views := make([]organizationDTO, 0, len(items))
	for _, item := range items {
		views = append(views, toOrganizationDTO(item))
	}
	writeData(w, http.StatusOK, organizationsResponse{Organizations: views})
}

func (s *Server) handleCreateOrganization(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	var req struct {
		Name string `json:"name"`
		Slug string `json:"slug"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	org, err := s.saas.Create(r.Context(), user.ID, req.Name, req.Slug)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, toOrganizationDTO(org))
}

func (s *Server) handleGetOrganization(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	org, _, err := s.saas.Get(r.Context(), r.PathValue("org"), user.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toOrganizationDTO(org))
}

func (s *Server) handleUpdateOrganization(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	org, err := s.saas.Update(r.Context(), r.PathValue("org"), user.ID, req.Name)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toOrganizationDTO(org))
}

func (s *Server) handleDeleteOrganization(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	if err := s.saas.Delete(r.Context(), r.PathValue("org"), user.ID); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleOrganizationMembers(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	items, err := s.saas.Members(r.Context(), r.PathValue("org"), user.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	views := make([]organizationMemberDTO, 0, len(items))
	for _, item := range items {
		views = append(views, organizationMemberDTO{
			UserID: item.UserID, DisplayName: item.DisplayName,
			Email: item.Email, Role: item.Role, CreatedAt: item.CreatedAt,
		})
	}
	writeData(w, http.StatusOK, organizationMembersResponse{Members: views})
}

func (s *Server) handleAddOrganizationMember(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	var req struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	if err := s.saas.AddMember(r.Context(), r.PathValue("org"), user.ID, req.Email, req.Role); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, okResponse{OK: true})
}

func (s *Server) handleUpdateOrganizationMember(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	var req struct {
		Role string `json:"role"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	if err := s.saas.UpdateMemberRole(
		r.Context(), r.PathValue("org"), user.ID, r.PathValue("userID"), req.Role,
	); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleRemoveOrganizationMember(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	if err := s.saas.RemoveMember(
		r.Context(), r.PathValue("org"), user.ID, r.PathValue("userID"),
	); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleOrganizationWorkspaces(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	items, err := s.saas.Workspaces(r.Context(), r.PathValue("org"), user.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	views := make([]workspaceDTO, 0, len(items))
	for _, item := range items {
		views = append(views, workspaceDTO{
			ID: item.ID, Name: item.Name, Slug: item.Slug,
			Role: "member", CreatedAt: item.CreatedAt,
		})
	}
	writeData(w, http.StatusOK, map[string]any{"workspaces": views})
}

func (s *Server) handleOrganizationCreateWorkspace(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	var req struct {
		Name        string `json:"name"`
		Slug        string `json:"slug"`
		WorkspaceID string `json:"workspace_id"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	if req.WorkspaceID != "" {
		if err := s.saas.BindWorkspace(
			r.Context(), r.PathValue("org"), user.ID, req.WorkspaceID,
		); err != nil {
			s.writeServiceError(w, r, err)
			return
		}
		writeData(w, http.StatusOK, okResponse{OK: true})
		return
	}
	workspace, err := s.saas.CreateWorkspace(
		r.Context(), r.PathValue("org"), user.ID, req.Name, req.Slug,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, workspaceDTO{
		ID: workspace.ID, Name: workspace.Name, Slug: workspace.Slug,
		Role: "owner", CreatedAt: workspace.CreatedAt,
	})
}

func (s *Server) handleOrganizationUnbindWorkspace(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	if err := s.saas.UnbindWorkspace(
		r.Context(), r.PathValue("org"), user.ID, r.PathValue("ws"),
	); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleOrganizationSSO(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	status, err := s.saas.SSOStatus(r.Context(), r.PathValue("org"), user.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, ssoStatusDTO{
		Issuer: status.Issuer, ClientID: status.ClientID,
		Enabled: status.Enabled, Enforce: status.Enforce, HasSecret: status.HasSecret,
	})
}

func (s *Server) handleConfigureOrganizationSSO(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	var req struct {
		Issuer       string `json:"issuer"`
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
		Enabled      bool   `json:"enabled"`
		Enforce      bool   `json:"enforce"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	if err := s.saas.ConfigureSSO(
		r.Context(), r.PathValue("org"), user.ID,
		req.Issuer, req.ClientID, req.ClientSecret, req.Enabled, req.Enforce,
	); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleDeleteOrganizationSSO(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	if err := s.saas.DeleteSSO(r.Context(), r.PathValue("org"), user.ID); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleOrganizationDomains(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	items, err := s.saas.Domains(r.Context(), r.PathValue("org"), user.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	views := make([]orgDomainDTO, 0, len(items))
	for _, item := range items {
		views = append(views, toOrgDomainDTO(item))
	}
	writeData(w, http.StatusOK, orgDomainsResponse{Domains: views})
}

func (s *Server) handleAddOrganizationDomain(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	var req struct {
		Domain string `json:"domain"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	item, err := s.saas.AddDomain(r.Context(), r.PathValue("org"), user.ID, req.Domain)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, toOrgDomainDTO(item))
}

func (s *Server) handleVerifyOrganizationDomain(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	if err := s.saas.VerifyDomain(
		r.Context(), r.PathValue("org"), user.ID, r.PathValue("id"),
	); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleDeleteOrganizationDomain(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	if err := s.saas.DeleteDomain(
		r.Context(), r.PathValue("org"), user.ID, r.PathValue("id"),
	); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleSSOStart(w http.ResponseWriter, r *http.Request) {
	start, err := s.saas.StartSSO(
		r.Context(), r.PathValue("org"), r.URL.Query().Get("email"),
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, map[string]string{"authorize_url": start.AuthorizeURL})
}

func (s *Server) handleSSOCallback(w http.ResponseWriter, r *http.Request) {
	result, err := s.saas.SSOCallback(
		r.Context(), r.URL.Query().Get("code"), r.URL.Query().Get("state"),
	)
	if err != nil {
		http.Redirect(w, r, s.cfg.WebOrigin+"/login?sso=error", http.StatusFound)
		return
	}
	s.setAuthCookies(w, result.SessionToken, result.CSRFToken)
	http.Redirect(w, r, result.Redirect, http.StatusFound)
}

func (s *Server) handleOrganizationSubscription(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	sub, err := s.saas.Subscription(r.Context(), r.PathValue("org"), user.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, subscriptionDTO{
		Plan: sub.Plan, Status: sub.Status, CurrentPeriodEnd: sub.CurrentPeriodEnd,
	})
}

func (s *Server) handleOrganizationEntitlements(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	entitlements, err := s.saas.Entitlements(r.Context(), r.PathValue("org"), user.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, entitlementsDTO{
		Plan: entitlements.Plan, Status: entitlements.Status,
		Workspaces: entitlements.Workspaces, Members: entitlements.Members,
		RunsPerMonth: entitlements.RunsPerMonth, ReadOnly: entitlements.ReadOnly,
	})
}

func (s *Server) handleOrganizationUsage(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	usage, err := s.saas.Usage(r.Context(), r.PathValue("org"), user.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, usageDTO{
		Runs: usage.Runs, Issues: usage.Issues,
		Members: usage.Members, Workspaces: usage.Workspaces,
	})
}

func (s *Server) handleOrganizationUsageExport(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	usage, err := s.saas.Usage(r.Context(), r.PathValue("org"), user.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="usage.csv"`)
	writer := csv.NewWriter(w)
	_ = writer.Write([]string{"metric", "value"})
	_ = writer.Write([]string{"runs", fmt.Sprintf("%d", usage.Runs)})
	_ = writer.Write([]string{"issues", fmt.Sprintf("%d", usage.Issues)})
	_ = writer.Write([]string{"members", fmt.Sprintf("%d", usage.Members)})
	_ = writer.Write([]string{"workspaces", fmt.Sprintf("%d", usage.Workspaces)})
	writer.Flush()
}

func (s *Server) handleBillingPortal(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	portalURL, err := s.saas.BillingPortal(r.Context(), r.PathValue("org"), user.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, map[string]string{"url": portalURL})
}

func (s *Server) handleBillingCheckout(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	var req struct {
		Plan string `json:"plan"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	checkoutURL, err := s.saas.CreateCheckout(
		r.Context(), r.PathValue("org"), user.ID, req.Plan,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, map[string]string{"url": checkoutURL})
}

func (s *Server) handleBillingWebhook(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_body", "请求体无效。"))
		return
	}
	if signature := r.Header.Get("Stripe-Signature"); signature != "" {
		if err := s.saas.StripeWebhook(r.Context(), signature, raw); err != nil {
			s.writeServiceError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusOK)
		return
	}
	if err := s.saas.BillingWebhook(
		r.Context(), r.Header.Get("X-HotPotato-Signature"), raw,
	); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}
