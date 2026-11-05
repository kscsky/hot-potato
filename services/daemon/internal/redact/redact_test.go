package redact

import (
	"strings"
	"testing"
)

func TestTextRedactsSharedVectors(t *testing.T) {
	cases := []struct {
		input  string
		want   string
		secret string
	}{
		{"Authorization: Bearer abcdef123456", "[REDACTED", "abcdef123456"},
		{"token=sk-ant-abcdef123456", "[REDACTED:token]", "sk-ant-abcdef123456"},
		{"postgres://user:pass@db:5432/hotpotato", "[REDACTED:database_url]", "user:pass"},
		{"open C:\\Users\\alice\\secret.txt", "[REDACTED:user_path]", "alice"},
		{"read /home/bob/project", "[REDACTED:user_path]", "bob"},
		{`api_key="abc123456"`, "[REDACTED:secret]", "abc123456"},
	}
	for _, tc := range cases {
		got := Text(tc.input)
		if !strings.Contains(got, tc.want) {
			t.Errorf("Text(%q) = %q, want marker %q", tc.input, got, tc.want)
		}
		if strings.Contains(got, tc.secret) {
			t.Errorf("Text(%q) leaked %q: %q", tc.input, tc.secret, got)
		}
	}
}

func TestRedact(t *testing.T) {
	redactor := New("super-secret-token")
	got := redactor.Redact("token=super-secret-token")
	if strings.Contains(got, "super-secret-token") {
		t.Fatalf("secret not redacted: %q", got)
	}
	if !strings.Contains(got, "[REDACTED:secret]") {
		t.Fatalf("redaction marker missing: %q", got)
	}
}

func TestRedactIgnoresShortValues(t *testing.T) {
	redactor := New("ab")
	if got := redactor.Redact("ab is short"); got != "ab is short" {
		t.Fatalf("short value should not be redacted: %q", got)
	}
}
