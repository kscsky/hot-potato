package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"strings"
)

const sessionTokenBytes = 32

func NewSessionToken() (raw string, hash string, err error) {
	buf := make([]byte, sessionTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	raw = b64.EncodeToString(buf)
	return raw, HashToken(raw), nil
}

func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func NewCSRFToken(secret []byte) (string, error) {
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	signature := signCSRF(secret, nonce)
	return b64.EncodeToString(nonce) + "." + b64.EncodeToString(signature), nil
}

func ValidCSRFToken(secret []byte, token string) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return false
	}
	nonce, err := b64.DecodeString(parts[0])
	if err != nil || len(nonce) != 16 {
		return false
	}
	signature, err := b64.DecodeString(parts[1])
	if err != nil {
		return false
	}
	expected := signCSRF(secret, nonce)
	return subtle.ConstantTimeCompare(signature, expected) == 1
}

func signCSRF(secret, nonce []byte) []byte {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("hot-potato-csrf:"))
	mac.Write(nonce)
	return mac.Sum(nil)
}

var ErrEmptyToken = errors.New("empty token")
