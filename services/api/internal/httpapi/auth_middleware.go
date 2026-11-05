package httpapi

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/auth"
	"hotpotato/api/internal/domain"
)

func (s *Server) withSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") ||
			strings.HasPrefix(r.URL.Path, "/api/daemon/") ||
			s.auth == nil {
			next.ServeHTTP(w, r)
			return
		}
		token := sessionTokenFrom(r)
		if token == "" {
			next.ServeHTTP(w, r)
			return
		}
		user, err := s.auth.Authenticate(r.Context(), token)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r.WithContext(withUser(r.Context(), user)))
	})
}

func (s *Server) withCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isSafeMethod(r.Method) || strings.HasPrefix(r.URL.Path, "/api/daemon/") {
			next.ServeHTTP(w, r)
			return
		}
		switch r.URL.Path {
		case "/api/auth/login", "/api/auth/register",
			"/api/auth/verify-email", "/api/auth/password/forgot", "/api/auth/password/reset":
			next.ServeHTTP(w, r)
			return
		}
		if _, ok := userFrom(r.Context()); !ok {
			next.ServeHTTP(w, r)
			return
		}

		header := r.Header.Get("X-CSRF-Token")
		cookie, err := r.Cookie(csrfCookieName)
		if err != nil || header == "" || cookie.Value == "" {
			s.rejectCSRF(w, r)
			return
		}
		if subtle.ConstantTimeCompare([]byte(header), []byte(cookie.Value)) != 1 ||
			!auth.ValidCSRFToken(s.cfg.SessionSecret, header) {
			s.rejectCSRF(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) rejectCSRF(w http.ResponseWriter, r *http.Request) {
	s.writeServiceError(w, r, csrfError())
}

func (s *Server) requireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := userFrom(r.Context()); !ok {
			s.writeServiceError(w, r, unauthorizedError())
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireVerified(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := userFrom(r.Context())
		if !ok {
			s.writeServiceError(w, r, unauthorizedError())
			return
		}
		if !user.EmailVerified() {
			s.writeServiceError(w, r, apperr.Forbidden(
				"email_not_verified", "请先验证邮箱，再创建智能体或运行时。",
			))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireWorkspace(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := userFrom(r.Context())
		if !ok {
			s.writeServiceError(w, r, unauthorizedError())
			return
		}
		workspace, membership, err := s.workspaces.FindForUser(r.Context(), r.PathValue("ws"), user.ID)
		if err != nil {
			s.writeServiceError(w, r, err)
			return
		}
		if membership.Role == "viewer" && !viewerRequestAllowed(r) {
			s.writeServiceError(w, r, apperr.Forbidden(
				"viewer_read_only", "观察者只能查看工作区；评论可以写，但工作流操作只读。",
			))
			return
		}
		ctx := withWorkspace(r.Context(), workspace)
		ctx = withMembership(ctx, membership)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// Viewers are read-only for relay operations but may participate in the
// discussion; comment edit/delete authorization is enforced by the comments
// service.
func viewerRequestAllowed(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		return true
	case http.MethodPost:
		return strings.HasSuffix(r.URL.Path, "/comments")
	case http.MethodPatch, http.MethodDelete:
		return strings.Contains(r.URL.Path, "/comments/")
	default:
		return false
	}
}

func requireManage(membership domain.Membership) bool {
	return membership.CanManage()
}
