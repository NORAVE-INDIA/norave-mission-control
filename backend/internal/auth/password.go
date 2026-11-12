// Package auth is Mission Control's staff sign in: Argon2id passwords, TOTP
// two factor codes, recovery codes, sessions, CSRF, roles and the HTTP
// handlers and middleware that use them.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Argon2id settings (OWASP's minimum): 19 MiB, 2 passes, 1 lane.
const (
	argonMemoryKiB = 19456
	argonTime      = 2
	argonThreads   = 1
	argonSaltLen   = 16
	argonKeyLen    = 32

	// A stored hash with settings beyond these is treated as broken, so a
	// corrupted row can never make the server allocate gigabytes.
	argonMaxMemoryKiB = 256 * 1024
	argonMaxTime      = 10

	minPasswordLen = 12
	maxPasswordLen = 128
)

// argonSlots is how many Argon2id computations may run at once in this
// process. Each one holds about 19 MiB, so this bounds the memory a burst of
// sign ins can take, whatever the request rate limits allow through.
const argonSlots = 4

var argonSem = make(chan struct{}, argonSlots)

// withSlot runs fn once a slot in sem is free. It stops waiting, without
// running fn, when ctx ends.
func withSlot(ctx context.Context, sem chan struct{}, fn func()) error {
	select {
	case sem <- struct{}{}:
	case <-ctx.Done():
		return fmt.Errorf("waiting for a password check: %w", ctx.Err())
	}
	defer func() { <-sem }()
	fn()
	return nil
}

// HashPassword returns a PHC string: $argon2id$v=19$m=19456,t=2,p=1$<salt>$<hash>.
// It waits for one of the process wide Argon2id slots and gives up with ctx.
func HashPassword(ctx context.Context, password string) (string, error) {
	var phc string
	var err error
	if werr := withSlot(ctx, argonSem, func() { phc, err = hashPassword(password) }); werr != nil {
		return "", werr
	}
	return phc, err
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("create salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemoryKiB, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version,
		argonMemoryKiB, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// VerifyPassword reports whether password matches the PHC string. It compares
// in constant time and returns false for anything it cannot parse. It waits
// for one of the process wide Argon2id slots and returns an error only when
// ctx ends first.
func VerifyPassword(ctx context.Context, password, phc string) (bool, error) {
	ok := false
	if err := withSlot(ctx, argonSem, func() { ok = verifyPassword(password, phc) }); err != nil {
		return false, err
	}
	return ok, nil
}

func verifyPassword(password, phc string) bool {
	parts := strings.Split(phc, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false
	}
	var memory, passes uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &passes, &threads); err != nil {
		return false
	}
	if memory == 0 || memory > argonMaxMemoryKiB || passes == 0 || passes > argonMaxTime || threads == 0 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, passes, memory, threads, uint32(len(want))) //nolint:gosec // len is bounded by the stored hash
	return subtle.ConstantTimeCompare(got, want) == 1
}

// dummyHash is verified when the email is unknown or has no password yet, so
// the response time does not tell a visitor which emails exist.
var dummyHash = func() string {
	h, err := hashPassword("not a real password, only here to spend the same time")
	if err != nil {
		panic(err)
	}
	return h
}()

// DummyVerify spends the time of one real password check, in a slot like the
// real ones. It returns an error only when ctx ends first.
func DummyVerify(ctx context.Context, password string) error {
	_, err := VerifyPassword(ctx, password, dummyHash)
	return err
}

// PolicyError is a password rule the person can fix. Its text is shown to them.
type PolicyError struct{ Message string }

func (e *PolicyError) Error() string { return e.Message }

// ValidatePassword enforces 12 to 128 characters and that the password does
// not contain the part of the email before the @ (any case).
func ValidatePassword(password, email string) error {
	n := utf8.RuneCountInString(password)
	switch {
	case n < minPasswordLen:
		return &PolicyError{"Use at least 12 characters."}
	case n > maxPasswordLen:
		return &PolicyError{"Use 128 characters or fewer."}
	}
	local, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(email)), "@")
	if local != "" && strings.Contains(strings.ToLower(password), local) {
		return &PolicyError{"Do not use your email name inside your password."}
	}
	return nil
}

// IsPolicyError reports whether err is a password policy failure.
func IsPolicyError(err error) bool {
	var pe *PolicyError
	return errors.As(err, &pe)
}
