package auth

import (
	"strings"
	"testing"
)

func TestPasswordHashRoundTrip(t *testing.T) {
	hash, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}
	if strings.Contains(hash, "correct horse") {
		t.Fatal("hash leaks the password")
	}
	if !VerifyPassword(hash, "correct horse battery staple") {
		t.Fatal("expected password to verify")
	}
	if VerifyPassword(hash, "wrong password") {
		t.Fatal("wrong password must not verify")
	}
}

func TestPasswordHashIsSalted(t *testing.T) {
	first, err := HashPassword("same-password")
	if err != nil {
		t.Fatal(err)
	}
	second, err := HashPassword("same-password")
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("identical passwords produced identical hashes")
	}
}

func TestVerifyRejectsMalformedHash(t *testing.T) {
	cases := []string{
		"",
		"plaintext",
		"$argon2id$v=19$m=65536,t=3,p=2$only-five-parts",
		"$argon2i$v=19$m=65536,t=3,p=2$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=999999999,t=3,p=2$c2FsdA$aGFzaA",
	}
	for _, hash := range cases {
		if VerifyPassword(hash, "anything") {
			t.Fatalf("malformed hash accepted: %q", hash)
		}
	}
}

func TestSessionToken(t *testing.T) {
	raw, hash, err := NewSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) < 32 {
		t.Fatalf("token too short: %d", len(raw))
	}
	if hash != HashToken(raw) {
		t.Fatal("hash does not match token")
	}
	if strings.Contains(hash, raw) {
		t.Fatal("hash contains the raw token")
	}
	raw2, _, _ := NewSessionToken()
	if raw == raw2 {
		t.Fatal("tokens are not unique")
	}
}

func TestCSRFToken(t *testing.T) {
	secret := []byte(strings.Repeat("k", 32))
	token, err := NewCSRFToken(secret)
	if err != nil {
		t.Fatal(err)
	}
	if !ValidCSRFToken(secret, token) {
		t.Fatal("valid token rejected")
	}
	if ValidCSRFToken([]byte(strings.Repeat("x", 32)), token) {
		t.Fatal("token accepted with a different secret")
	}
	if ValidCSRFToken(secret, token+"x") {
		t.Fatal("tampered token accepted")
	}
	if ValidCSRFToken(secret, "") {
		t.Fatal("empty token accepted")
	}
}

func TestEmailNormalization(t *testing.T) {
	if got := NormalizeEmail("  Ada@Example.COM "); got != "ada@example.com" {
		t.Fatalf("NormalizeEmail() = %q", got)
	}
	if !ValidEmail("ada@example.com") {
		t.Fatal("valid email rejected")
	}
	for _, email := range []string{"", "not-an-email", "a@b", "a b@c.com"} {
		if ValidEmail(email) {
			t.Fatalf("invalid email accepted: %q", email)
		}
	}
}

func TestDeriveSlug(t *testing.T) {
	cases := map[string]string{
		"Spud Lab":              "spud-lab",
		"  Release  Q3 Report ": "release-q3-report",
		"Hot/Potato___2026":     "hot-potato-2026",
		"土豆":                    "workspace",
		"":                      "workspace",
		"---":                   "workspace",
	}
	for input, want := range cases {
		if got := DeriveSlug(input); got != want {
			t.Fatalf("DeriveSlug(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestValidSlug(t *testing.T) {
	for _, slug := range []string{"spud-lab", "a1", "release-q3-report-2026"} {
		if !ValidSlug(slug) {
			t.Fatalf("valid slug rejected: %q", slug)
		}
	}
	for _, slug := range []string{"", "a", "Spud Lab", "spud_lab", "-spud-", strings.Repeat("a", 49)} {
		if ValidSlug(slug) {
			t.Fatalf("invalid slug accepted: %q", slug)
		}
	}
}
