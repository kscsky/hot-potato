package httpapi

import (
	"net/http"
	"strings"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/service"
)

func truncateHeader(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}

type registerRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}

	result, err := s.auth.Register(r.Context(), service.RegisterInput{
		Email:       req.Email,
		Password:    req.Password,
		DisplayName: req.DisplayName,
	})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}

	s.setAuthCookies(w, result.SessionToken, result.CSRFToken)
	writeData(w, http.StatusCreated, toAuthMeResponse(result))
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}

	deviceName := strings.TrimSpace(r.Header.Get("X-HotPotato-Device-Name"))
	if deviceName == "" {
		deviceName = truncateHeader(r.UserAgent(), 200)
	}
	result, err := s.auth.Login(r.Context(), service.LoginInput{
		Email:         req.Email,
		Password:      req.Password,
		PreviousToken: sessionTokenFrom(r),
		DeviceName:    deviceName,
		Platform:      r.Header.Get("X-HotPotato-Platform"),
		AppVersion:    r.Header.Get("X-HotPotato-App-Version"),
		IP:            clientIP(r),
	})
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}

	s.setAuthCookies(w, result.SessionToken, result.CSRFToken)
	writeData(w, http.StatusOK, toAuthMeResponse(result))
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.Logout(r.Context(), sessionTokenFrom(r)); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	s.clearAuthCookies(w)
	writeData(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	memberships, err := s.auth.MembershipsForUser(r.Context(), user.ID)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, meResponse{
		User:        toUserDTO(user),
		Memberships: toMembershipDTOs(memberships),
		CSRFToken:   s.ensureCSRFToken(w, r),
	})
}
