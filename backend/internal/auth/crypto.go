package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

// NewToken returns 32 random bytes as base64url. It is the raw value given to
// the browser (session, challenge) or put in an invite link. Only HashToken of
// it is stored.
func NewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("create token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// HashToken is what the database stores for a token: its SHA-256.
func HashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

const aesKeyBytes = 32

// Seal encrypts plaintext with AES-256-GCM. The additional data binds the
// ciphertext to one person, so a secret copied between rows does not open.
func Seal(key, plaintext []byte, staffID string) (ciphertext, nonce []byte, err error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, nil, err
	}
	nonce = make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, nil, fmt.Errorf("create nonce: %w", err)
	}
	return gcm.Seal(nil, nonce, plaintext, []byte(staffID)), nonce, nil
}

// Open decrypts what Seal produced for the same person.
func Open(key, ciphertext, nonce []byte, staffID string) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, errors.New("bad nonce size")
	}
	pt, err := gcm.Open(nil, nonce, ciphertext, []byte(staffID))
	if err != nil {
		return nil, errors.New("could not decrypt")
	}
	return pt, nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != aesKeyBytes {
		return nil, errors.New("encryption key must be 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create gcm: %w", err)
	}
	return gcm, nil
}

// CSRFToken is base64url(HMAC-SHA256(secret, "csrf:" + session id)). It is
// derived, never stored, and different for every session.
func CSRFToken(secret, sessionID string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte("csrf:" + sessionID))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// CheckCSRF compares a presented token with the expected one in constant time.
func CheckCSRF(secret, sessionID, got string) bool {
	want := CSRFToken(secret, sessionID)
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

// MaskEmail hides most of an address for the audit log: s***@gmail.com.
func MaskEmail(email string) string {
	local, domain, ok := strings.Cut(strings.TrimSpace(email), "@")
	if !ok || local == "" || domain == "" {
		return "***"
	}
	r := []rune(local)
	return string(r[:1]) + "***@" + domain
}
