// Package outbox tells the store about changes. A change writes an outbox row in its own transaction, a
// dispatcher sends it with a signed call (right after the commit, and again from the tick job when the first
// try failed), and a row that keeps failing becomes a dead letter someone retries from the System page.
package outbox

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Key is one signing key. Mission Control signs with the first key it has, the store accepts any it lists.
type Key struct {
	ID  string
	Key []byte
}

var keyIDPattern = regexp.MustCompile(`^[a-z0-9]{1,8}$`)

// keyBytes is the size every key must have.
const keyBytes = 32

// ParseKeys reads INTERNAL_HMAC_KEYS: id:base64key[,id:base64key]. Each key must be exactly 32 bytes.
func ParseKeys(raw string) ([]Key, error) {
	var keys []Key
	seen := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, enc, ok := strings.Cut(part, ":")
		if !ok || !keyIDPattern.MatchString(id) {
			return nil, errors.New("INTERNAL_HMAC_KEYS must look like id:base64key (the id is 1 to 8 lower case letters or digits)")
		}
		b, err := base64.StdEncoding.DecodeString(enc)
		if err != nil || len(b) != keyBytes {
			return nil, fmt.Errorf("INTERNAL_HMAC_KEYS key %q must be base64 of exactly %d bytes", id, keyBytes)
		}
		if seen[id] {
			return nil, fmt.Errorf("INTERNAL_HMAC_KEYS lists key %q twice", id)
		}
		seen[id] = true
		keys = append(keys, Key{ID: id, Key: b})
	}
	return keys, nil
}

// canonicalVersion starts the signed text, so a later format cannot be confused with this one.
const canonicalVersion = "NORAVE-HMAC-V1"

// Canonical is the text that gets signed: six lines joined by a newline, no trailing newline.
func Canonical(method, path, keyID, timestamp, nonce string, body []byte) string {
	sum := sha256.Sum256(body)
	return strings.Join([]string{canonicalVersion, strings.ToUpper(method), path, keyID, timestamp, nonce, hex.EncodeToString(sum[:])}, "\n")
}

// Sign returns v1= and the lower case hex HMAC-SHA256 of the canonical text.
func Sign(key []byte, canonical string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(canonical))
	return "v1=" + hex.EncodeToString(m.Sum(nil))
}

// NewNonce returns 16 random bytes as 22 URL safe characters.
func NewNonce() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
