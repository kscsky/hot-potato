package httpapi

import (
	"net/http"

	"hotpotato/api/internal/apperr"
)

type tokenRequest struct {
	Token string `json:"token"`
}

type resetPasswordRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

type forgotPasswordRequest struct {
	Email string `json:"email"`
}

type deleteAccountRequest struct {
	Password string `json:"password"`
}

type forgotPasswordResponse struct {
	Message     string `json:"message"`
	DevResetURL string `json:"dev_reset_url,omitempty"`
}

type resendVerificationResponse struct {
	OK                 bool   `json:"ok"`
	DevVerificationURL string `json:"dev_verification_url,omitempty"`
}

func (s *Server) handleVerifyEmail(w http.ResponseWriter, r *http.Request) {
	var req tokenRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	if err := s.accounts.VerifyEmail(r.Context(), req.Token); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleResendVerification(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	link, err := s.accounts.ResendVerification(r.Context(), user)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, resendVerificationResponse{OK: true, DevVerificationURL: link})
}

func (s *Server) handleForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req forgotPasswordRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	link, err := s.accounts.ForgotPassword(r.Context(), req.Email)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, forgotPasswordResponse{
		Message:     "如果这个邮箱已经注册，重置邮件已发送。请检查收件箱。",
		DevResetURL: link,
	})
}

func (s *Server) handleResetPassword(w http.ResponseWriter, r *http.Request) {
	var req resetPasswordRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	if err := s.accounts.ResetPassword(r.Context(), req.Token, req.Password); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	s.clearAuthCookies(w)
	writeData(w, http.StatusOK, okResponse{OK: true})
}

func (s *Server) handleExportAccount(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	export, err := s.accounts.Export(r.Context(), user)
	if err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	writeData(w, http.StatusOK, export)
}

func (s *Server) handleDeleteAccount(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		s.writeServiceError(w, r, unauthorizedError())
		return
	}
	var req deleteAccountRequest
	if err := decodeJSON(w, r, &req); err != nil {
		s.writeServiceError(w, r, apperr.BadRequest("invalid_json", "请发送合法的 JSON 对象。"))
		return
	}
	if err := s.accounts.Delete(r.Context(), user, req.Password); err != nil {
		s.writeServiceError(w, r, err)
		return
	}
	s.clearAuthCookies(w)
	writeData(w, http.StatusOK, okResponse{OK: true})
}
