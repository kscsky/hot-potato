package redact

import (
	"strings"
	"testing"
)

func TestRedact(t *testing.T) {
	redactor := New("super-secret-token")
	got := redactor.Redact("token=super-secret-token")
	if strings.Contains(got, "super-secret-token") {
		t.Fatalf("secret not redacted: %q", got)
	}
	if !strings.Contains(got, "已脱敏") {
		t.Fatalf("redaction marker missing: %q", got)
	}
}

func TestRedactIgnoresShortValues(t *testing.T) {
	redactor := New("ab")
	if got := redactor.Redact("ab is short"); got != "ab is short" {
		t.Fatalf("short value should not be redacted: %q", got)
	}
}
