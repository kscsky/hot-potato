package httpapi

import (
	"net/http"

	"hotpotato/api/internal/apperr"
	"hotpotato/api/internal/ratelimit"
)

func (s *Server) limiterFor(r *http.Request) *ratelimit.Limiter {
	if r.Method != http.MethodPost {
		return nil
	}
	switch {
	case r.URL.Path == "/api/auth/login" || r.URL.Path == "/api/auth/register":
		return s.authLimiter
	case r.URL.Path == "/api/workspaces" || isWorkspaceChildCreate(r.URL.Path):
		return s.writeLimiter
	default:
		return nil
	}
}

func (s *Server) withRateLimits(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limiter := s.limiterFor(r)
		if limiter == nil {
			next.ServeHTTP(w, r)
			return
		}
		if !limiter.Allow(clientIP(r) + "|" + r.URL.Path) {
			w.Header().Set("Retry-After", "60")
			s.writeServiceError(w, r, apperr.New(
				http.StatusTooManyRequests,
				"rate_limited",
				"请求太频繁，请一分钟后再试。",
			))
			return
		}
		next.ServeHTTP(w, r)
	})
}
