package httpapi

import (
	"net/http"

	"hotpotato/api/internal/apperr"
)

type publicConfigResponse struct {
	DemoMode     bool   `json:"demo_mode"`
	SupportEmail string `json:"support_email"`
	Release      string `json:"release"`
}

func (s *Server) handlePublicConfig(w http.ResponseWriter, r *http.Request) {
	writeData(w, http.StatusOK, publicConfigResponse{
		DemoMode: s.cfg.DemoMode, SupportEmail: s.cfg.SupportEmail,
		Release: s.cfg.Release,
	})
}

func (s *Server) notInDemo(next http.Handler) http.Handler {
	if !s.cfg.DemoMode {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.writeServiceError(w, r, apperr.Forbidden(
			"demo_mode", "演示环境不允许这个操作。请在本机自部署后使用完整功能。",
		))
	})
}
