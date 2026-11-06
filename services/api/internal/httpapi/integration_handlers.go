package httpapi

import (
	"net/http"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
	"hotpotato/api/internal/service"
)

type integrationEndpointDTO struct {
	ID                string     `json:"id"`
	Kind              string     `json:"kind"`
	URL               string     `json:"url"`
	Events            []string   `json:"events"`
	Enabled           bool       `json:"enabled"`
	CreatedAt         time.Time  `json:"created_at"`
	LastDeliveryAt    *time.Time `json:"last_delivery_at"`
	LastDeliveryState string     `json:"last_delivery_state"`
	LastDeliveryError string     `json:"last_delivery_error"`
}

type integrationsResponse struct {
	Endpoints []integrationEndpointDTO `json:"endpoints"`
}

type createIntegrationResponse struct {
	Endpoint integrationEndpointDTO `json:"endpoint"`
	Secret   string                 `json:"secret"`
}

type integrationRequest struct {
	Kind    string   `json:"kind"`
	URL     string   `json:"url"`
	Events  []string `json:"events"`
	Enabled *bool    `json:"enabled"`
}

type integrationPatchRequest struct {
	URL     *string  `json:"url"`
	Events  []string `json:"events"`
	Enabled *bool    `json:"enabled"`
}

type issueLinkDTO struct {
	ID        string    `json:"id"`
	Provider  string    `json:"provider"`
	Label     string    `json:"label"`
	URL       string    `json:"url"`
	CreatedAt time.Time `json:"created_at"`
}

type issueLinksResponse struct {
	Links []issueLinkDTO `json:"links"`
}

type issueLinkRequest struct {
	Provider string `json:"provider"`
	Label    string `json:"label"`
	URL      string `json:"url"`
}

func toIntegrationEndpointDTO(endpoint domain.IntegrationEndpoint) integrationEndpointDTO {
	events := endpoint.Events
	if events == nil {
		events = []string{}
	}
	return integrationEndpointDTO{
		ID: endpoint.ID, Kind: endpoint.Kind, URL: endpoint.URL,
		Events: events, Enabled: endpoint.Enabled, CreatedAt: endpoint.CreatedAt,
		LastDeliveryAt:    endpoint.LastDeliveryAt,
		LastDeliveryState: endpoint.LastDeliveryState,
		LastDeliveryError: endpoint.LastDeliveryError,
	}
}

func toIssueLinkDTO(link domain.IssueLink) issueLinkDTO {
	return issueLinkDTO{
		ID: link.ID, Provider: link.Provider, Label: link.Label,
		URL: link.URL, CreatedAt: link.CreatedAt,
	}
}

func (s *Server) handleListIntegrations(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	endpoints, err := s.integrations.List(r.Context(), workspace.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]integrationEndpointDTO, 0, len(endpoints))
	for _, endpoint := range endpoints {
		items = append(items, toIntegrationEndpointDTO(endpoint))
	}
	writeData(w, http.StatusOK, integrationsResponse{Endpoints: items})
}

func (s *Server) handleCreateIntegration(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以配置集成。"))
		return
	}
	var req integrationRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	endpoint, secret, err := s.integrations.Create(
		r.Context(), workspace.ID, membership.UserID,
		service.IntegrationInput{
			Kind: req.Kind, URL: req.URL, Events: req.Events, Enabled: enabled,
		})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, createIntegrationResponse{
		Endpoint: toIntegrationEndpointDTO(endpoint), Secret: secret,
	})
}

func (s *Server) handleUpdateIntegration(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以配置集成。"))
		return
	}
	var req integrationPatchRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	endpoint, err := s.integrations.Update(
		r.Context(), workspace.ID, r.PathValue("id"),
		service.IntegrationPatch{URL: req.URL, Events: req.Events, Enabled: req.Enabled},
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, toIntegrationEndpointDTO(endpoint))
}

func (s *Server) handleDeleteIntegration(w http.ResponseWriter, r *http.Request) {
	workspace, membership, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if !requireManage(membership) {
		s.writeServiceError(w, r, apperr.Forbidden("forbidden", "只有工作区所有者和管理员可以配置集成。"))
		return
	}
	if err := s.integrations.Delete(r.Context(), workspace.ID, r.PathValue("id")); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *Server) handleListIssueLinks(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	links, err := s.issueLinks.List(r.Context(), workspace.ID, r.PathValue("id"))
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	items := make([]issueLinkDTO, 0, len(links))
	for _, link := range links {
		items = append(items, toIssueLinkDTO(link))
	}
	writeData(w, http.StatusOK, issueLinksResponse{Links: items})
}

func (s *Server) handleCreateIssueLink(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	var req issueLinkRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	link, err := s.issueLinks.Create(
		r.Context(), workspace.ID, r.PathValue("id"),
		req.Provider, req.Label, req.URL,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, toIssueLinkDTO(link))
}

func (s *Server) handleDeleteIssueLink(w http.ResponseWriter, r *http.Request) {
	workspace, _, ok := s.agentContext(w, r)
	if !ok {
		return
	}
	if err := s.issueLinks.Delete(
		r.Context(), workspace.ID, r.PathValue("id"), r.PathValue("linkID"),
	); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, map[string]bool{"deleted": true})
}
