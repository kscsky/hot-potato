package httpapi

import (
	"net/http"
	"time"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/domain"
)

type personalTokenDTO struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	TokenPrefix string     `json:"token_prefix"`
	Scopes      []string   `json:"scopes"`
	ExpiresAt   *time.Time `json:"expires_at"`
	LastUsedAt  *time.Time `json:"last_used_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

type personalTokensResponse struct {
	Tokens []personalTokenDTO `json:"tokens"`
}

type createPersonalTokenResponse struct {
	Token       string           `json:"token"`
	AccessToken personalTokenDTO `json:"access_token"`
}

type deviceAuthorizationDTO struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
}

func toPersonalTokenDTO(token domain.PersonalAccessToken) personalTokenDTO {
	scopes := token.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	return personalTokenDTO{
		ID: token.ID, Name: token.Name, TokenPrefix: token.TokenPrefix,
		Scopes: scopes, ExpiresAt: token.ExpiresAt,
		LastUsedAt: token.LastUsedAt, CreatedAt: token.CreatedAt,
	}
}

func (s *Server) handleListPersonalTokens(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	items, err := s.tokens.List(r.Context(), user.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	views := make([]personalTokenDTO, 0, len(items))
	for _, item := range items {
		views = append(views, toPersonalTokenDTO(item))
	}
	writeData(w, http.StatusOK, personalTokensResponse{Tokens: views})
}

func (s *Server) handleCreatePersonalToken(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	var req struct {
		Name          string   `json:"name"`
		Scopes        []string `json:"scopes"`
		ExpiresInDays int      `json:"expires_in_days"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	creation, err := s.tokens.Create(
		r.Context(), user.ID, req.Name, req.Scopes, req.ExpiresInDays,
	)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusCreated, createPersonalTokenResponse{
		Token: creation.Raw, AccessToken: toPersonalTokenDTO(creation.Token),
	})
}

func (s *Server) handleRevokePersonalToken(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	if err := s.tokens.Revoke(r.Context(), user.ID, r.PathValue("id")); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleCLIDevice(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ClientName string `json:"client_name"`
	}
	if err := decodeOptionalJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	auth, err := s.cli.Start(r.Context(), req.ClientName)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, deviceAuthorizationDTO{
		DeviceCode: auth.DeviceCode, UserCode: auth.UserCode,
		VerificationURI: auth.VerificationURI,
		ExpiresIn:       auth.ExpiresIn, Interval: auth.Interval,
	})
}

func (s *Server) handleCLIToken(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DeviceCode string `json:"device_code"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	token, err := s.cli.Token(r.Context(), req.DeviceCode)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, map[string]string{
		"access_token": token.AccessToken, "token_type": token.TokenType,
	})
}

func (s *Server) handleCLIAuthorize(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	var req struct {
		UserCode    string `json:"user_code"`
		WorkspaceID string `json:"workspace_id"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	workspace, _, err := s.workspaces.FindForUser(r.Context(), req.WorkspaceID, user.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	if err := s.cli.Approve(r.Context(), req.UserCode, user.ID, workspace.ID); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleCLIDeny(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserCode string `json:"user_code"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	if err := s.cli.Deny(r.Context(), req.UserCode); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}
