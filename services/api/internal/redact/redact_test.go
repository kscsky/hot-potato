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

func TestExplicitSecret(t *testing.T) {
	redactor := New("hp_runtime_secret_value")
	got := redactor.Redact("token hp_runtime_secret_value")
	if strings.Contains(got, "hp_runtime_secret_value") || !strings.Contains(got, "[REDACTED:secret]") {
		t.Fatalf("explicit secret = %q", got)
	}
}
