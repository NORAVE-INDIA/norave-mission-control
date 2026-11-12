package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"strings"
)

// recoveryAlphabet has 32 letters: no i, l, o or 0, so a code read off paper
// cannot be mistaken. 32 divides 256, so every random byte maps evenly.
const recoveryAlphabet = "abcdefghjkmnpqrstuvwxyz123456789"

const (
	recoveryCodeCount = 10
	recoveryHalfLen   = 5
)

// NewRecoveryCodes makes 10 single use codes shaped xxxxx-xxxxx.
func NewRecoveryCodes() ([]string, error) {
	codes := make([]string, 0, recoveryCodeCount)
	seen := make(map[string]bool, recoveryCodeCount)
	for len(codes) < recoveryCodeCount {
		b := make([]byte, recoveryHalfLen*2)
		if _, err := rand.Read(b); err != nil {
			return nil, fmt.Errorf("create recovery code: %w", err)
		}
		var sb strings.Builder
		for i, v := range b {
			if i == recoveryHalfLen {
				sb.WriteByte('-')
			}
			sb.WriteByte(recoveryAlphabet[int(v)&31])
		}
		if c := sb.String(); !seen[c] {
			seen[c] = true
			codes = append(codes, c)
		}
	}
	return codes, nil
}

// normaliseRecoveryCode lower cases and drops dashes and spaces.
func normaliseRecoveryCode(code string) string {
	code = strings.ToLower(code)
	return strings.NewReplacer("-", "", " ", "").Replace(code)
}

// HashRecoveryCode is the SHA-256 of the normalised code, which is what is stored.
func HashRecoveryCode(code string) []byte {
	sum := sha256.Sum256([]byte(normaliseRecoveryCode(code)))
	return sum[:]
}

// LooksLikeRecoveryCode is a cheap shape check before touching the database.
func LooksLikeRecoveryCode(code string) bool {
	n := normaliseRecoveryCode(code)
	if len(n) != recoveryHalfLen*2 {
		return false
	}
	for _, r := range n {
		if !strings.ContainsRune(recoveryAlphabet, r) {
			return false
		}
	}
	return true
}
