package redact

import (
	"regexp"
	"strings"
)

var (
	bearerPattern      = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._~+/\-=]{6,}`)
	authHeaderPattern  = regexp.MustCompile(`(?i)\bAuthorization\s*:\s*[^\s]+`)
	tokenPattern       = regexp.MustCompile(`\b(?:sk-[A-Za-z0-9_-]{6,}|ghp_[A-Za-z0-9]{6,}|github_pat_[A-Za-z0-9_]{6,}|xoxb-[A-Za-z0-9-]{6,})`)
	databaseURLPattern = regexp.MustCompile(`(?i)\b(?:postgres(?:ql)?|redis(?:s)?)://[^\s"']+`)
	secretKeyPattern   = regexp.MustCompile(`(?i)\b(runtime_token|api_key|password|secret|session_secret)\b\s*[=:]\s*("[^"]*"|'[^']*'|[^\s,;]+)`)
	windowsUserPath    = regexp.MustCompile(`(^|[\s"'(])([A-Za-z]:\\Users\\[^\\\s"']+)`)
	unixUserPath       = regexp.MustCompile(`(^|[\s"'(])/(?:Users|home)/[^/\s"']+`)
)

type Redactor struct {
	secrets []string
}

func New(values ...string) *Redactor {
	cleaned := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if len(value) >= 4 {
			cleaned = append(cleaned, value)
		}
	}
	return &Redactor{secrets: cleaned}
}

func (r *Redactor) Redact(value string) string {
	for _, secret := range r.secrets {
		value = strings.ReplaceAll(value, secret, "[REDACTED:secret]")
	}
	return Text(value)
}

// Text applies the shared redaction rules without configured secret values.
func Text(value string) string {
	value = bearerPattern.ReplaceAllString(value, "[REDACTED:bearer]")
	value = authHeaderPattern.ReplaceAllString(value, "Authorization: [REDACTED:auth]")
	value = tokenPattern.ReplaceAllString(value, "[REDACTED:token]")
	value = databaseURLPattern.ReplaceAllString(value, "[REDACTED:database_url]")
	value = secretKeyPattern.ReplaceAllString(value, "$1=[REDACTED:secret]")
	value = windowsUserPath.ReplaceAllString(value, "$1[REDACTED:user_path]")
	value = unixUserPath.ReplaceAllString(value, "$1[REDACTED:user_path]")
	return value
}
