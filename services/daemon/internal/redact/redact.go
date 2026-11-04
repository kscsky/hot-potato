package redact

import "strings"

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
		value = strings.ReplaceAll(value, secret, "[已脱敏]")
	}
	return value
}
