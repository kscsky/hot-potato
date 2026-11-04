package httpapi

import (
	"net/http"
	"time"

	"hotpotato/api/internal/auth"
	"hotpotato/api/internal/service"
)

const (
	sessionCookieName = "hp_session"
	csrfCookieName    = "hp_csrf"
)

func (s *Server) setAuthCookies(w http.ResponseWriter, sessionToken, csrfToken string) {
	maxAge := int(service.SessionTTL.Seconds())
	expires := time.Now().Add(service.SessionTTL)
	secure := s.cfg.Env == "production"

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    sessionToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   maxAge,
		Expires:  expires,
	})
	s.setCSRFCookie(w, csrfToken)
}

func (s *Server) setCSRFCookie(w http.ResponseWriter, csrfToken string) {
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    csrfToken,
		Path:     "/",
		HttpOnly: false,
		Secure:   s.cfg.Env == "production",
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(service.SessionTTL.Seconds()),
		Expires:  time.Now().Add(service.SessionTTL),
	})
}

func (s *Server) clearAuthCookies(w http.ResponseWriter) {
	for _, name := range []string{sessionCookieName, csrfCookieName} {
		http.SetCookie(w, &http.Cookie{
			Name:     name,
			Value:    "",
			Path:     "/",
			HttpOnly: name == sessionCookieName,
			Secure:   s.cfg.Env == "production",
			SameSite: http.SameSiteLaxMode,
			MaxAge:   -1,
			Expires:  time.Unix(0, 0),
		})
	}
}

func sessionTokenFrom(r *http.Request) string {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

// ensureCSRFToken reuses a valid double-submit token, or issues a new one.
func (s *Server) ensureCSRFToken(w http.ResponseWriter, r *http.Request) string {
	if cookie, err := r.Cookie(csrfCookieName); err == nil {
		if auth.ValidCSRFToken(s.cfg.SessionSecret, cookie.Value) {
			return cookie.Value
		}
	}
	token, err := auth.NewCSRFToken(s.cfg.SessionSecret)
	if err != nil {
		return ""
	}
	s.setCSRFCookie(w, token)
	return token
}
