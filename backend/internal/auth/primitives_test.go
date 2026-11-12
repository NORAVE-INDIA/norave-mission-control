package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

func mustVerify(t *testing.T, password, phc string) bool {
	t.Helper()
	ok, err := VerifyPassword(context.Background(), password, phc)
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

func TestPasswordHashAndVerify(t *testing.T) {
	ctx := context.Background()
	hash, err := HashPassword(ctx, "correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("not the agreed PHC format: %s", hash)
	}
	if parts := strings.Split(hash, "$"); len(parts) != 6 {
		t.Fatalf("PHC string should have 6 parts, got %d", len(parts))
	}
	if !mustVerify(t, "correct horse battery staple", hash) {
		t.Fatal("right password refused")
	}
	if mustVerify(t, "correct horse battery stapl", hash) {
		t.Fatal("wrong password accepted")
	}
	other, _ := HashPassword(ctx, "correct horse battery staple")
	if other == hash {
		t.Fatal("two hashes of the same password must use different salts")
	}
	for _, bad := range []string{"", "plain", "$argon2id$v=19$m=1,t=1,p=1$x", "$argon2i$v=19$m=19456,t=2,p=1$AAAA$AAAA", "$argon2id$v=19$m=zz,t=2,p=1$AAAA$AAAA"} {
		if mustVerify(t, "x", bad) {
			t.Fatalf("malformed hash %q accepted", bad)
		}
	}
}

func TestDummyVerifyDoesNotPanic(t *testing.T) {
	if err := DummyVerify(context.Background(), "anything"); err != nil {
		t.Fatal(err)
	}
}

// The slots bound how many Argon2id runs share the process at once.
func TestArgonSlotsBoundConcurrency(t *testing.T) {
	if cap(argonSem) != 4 {
		t.Fatalf("the process wide limit is 4 at once, got %d", cap(argonSem))
	}
	sem := make(chan struct{}, argonSlots)
	var running, peak atomic.Int32
	var wg sync.WaitGroup
	for range 40 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := withSlot(context.Background(), sem, func() {
				n := running.Add(1)
				for {
					p := peak.Load()
					if n <= p || peak.CompareAndSwap(p, n) {
						break
					}
				}
				time.Sleep(5 * time.Millisecond)
				running.Add(-1)
			})
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if got := peak.Load(); got > argonSlots || got < 2 {
		t.Fatalf("peak concurrency = %d, want between 2 and %d", got, argonSlots)
	}
}

// Hash, verify and the dummy check all queue for the same slots and stop
// waiting when the request ends.
func TestArgonCallsHonourTheContextWhileWaiting(t *testing.T) {
	for range argonSlots {
		argonSem <- struct{}{}
	}
	t.Cleanup(func() {
		for range argonSlots {
			<-argonSem
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := HashPassword(ctx, "whatever password 1"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("HashPassword with every slot busy: %v", err)
	}
	if ok, err := VerifyPassword(ctx, "x", dummyHash); ok || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("VerifyPassword with every slot busy: %v %v", ok, err)
	}
	if err := DummyVerify(ctx, "x"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("DummyVerify with every slot busy: %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Error("waiting callers must give up promptly")
	}
	done, cancelNow := context.WithCancel(context.Background())
	cancelNow()
	if _, err := HashPassword(done, "x"); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled request must not wait: %v", err)
	}
}

func TestPasswordPolicy(t *testing.T) {
	tests := []struct {
		name, password, email string
		wantErr               bool
	}{
		{"fine", "a long enough phrase", "simran@example.com", false},
		{"exactly 12", "abcdefghijkl", "x@example.com", false},
		{"too short", "abcdefghijk", "x@example.com", true},
		{"128 long", strings.Repeat("a", 128), "x@example.com", false},
		{"129 long", strings.Repeat("a", 129), "x@example.com", true},
		{"contains local part", "my-simran-secret-1", "Simran@example.com", true},
		{"local part upper", "MY-SIMRAN-SECRET-1", "simran@example.com", true},
		{"short local part still checked", "xxxx-ab-xxxxxxxx", "ab@example.com", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidatePassword(tt.password, tt.email)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidatePassword err = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil && err.Error() == "" {
				t.Fatal("policy errors must carry a plain message")
			}
		})
	}
}

func TestSealOpenRoundTrip(t *testing.T) {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	staff := "0190c1a2-0000-7000-8000-000000000001"
	ct, nonce, err := Seal(key, []byte("JBSWY3DPEHPK3PXP"), staff)
	if err != nil {
		t.Fatal(err)
	}
	if len(nonce) != 12 {
		t.Fatalf("nonce is %d bytes, want 12", len(nonce))
	}
	got, err := Open(key, ct, nonce, staff)
	if err != nil || string(got) != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("round trip failed: %q %v", got, err)
	}
	if _, err := Open(key, ct, nonce, "0190c1a2-0000-7000-8000-000000000002"); err == nil {
		t.Fatal("a secret sealed for one person must not open for another")
	}
	tampered := bytes.Clone(ct)
	tampered[0] ^= 1
	if _, err := Open(key, tampered, nonce, staff); err == nil {
		t.Fatal("tampered ciphertext opened")
	}
	if _, _, err := Seal(key[:16], []byte("x"), staff); err == nil {
		t.Fatal("a short key must be refused")
	}
}

func TestTOTPAcceptsSkewAndReportsStep(t *testing.T) {
	secret := "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"
	now := time.Unix(1_800_000_000, 0)
	code := func(at time.Time) string {
		c, err := totp.GenerateCodeCustom(secret, at, totpOpts)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	nowStep := now.Unix() / 30

	tests := []struct {
		name     string
		code     string
		wantOK   bool
		wantStep int64
	}{
		{"current", code(now), true, nowStep},
		{"one step old", code(now.Add(-30 * time.Second)), true, nowStep - 1},
		{"one step ahead", code(now.Add(30 * time.Second)), true, nowStep + 1},
		{"two steps old", code(now.Add(-60 * time.Second)), false, 0},
		{"two steps ahead", code(now.Add(60 * time.Second)), false, 0},
		{"not digits", "abcdef", false, 0},
		{"too short", "12345", false, 0},
		{"spaces trimmed", " " + code(now) + " ", true, nowStep},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			step, ok := MatchTOTP(secret, tt.code, now)
			if ok != tt.wantOK || (ok && step != tt.wantStep) {
				t.Fatalf("MatchTOTP = (%d, %v), want (%d, %v)", step, ok, tt.wantStep, tt.wantOK)
			}
		})
	}
}

func TestTOTPEnrolment(t *testing.T) {
	e, err := NewTOTPEnrolment("akash@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(e.URL, "otpauth://totp/") || !strings.Contains(e.URL, "issuer=NORAVE") || !strings.Contains(e.URL, "akash@example.com") {
		t.Fatalf("unexpected otpauth url %s", e.URL)
	}
	if !strings.Contains(e.URL, "algorithm=SHA1") || !strings.Contains(e.URL, "digits=6") || !strings.Contains(e.URL, "period=30") {
		t.Fatalf("otpauth url must say SHA1, 6 digits, 30 s: %s", e.URL)
	}
	if !strings.HasPrefix(e.QRDataURL, "data:image/png;base64,") {
		t.Fatal("qr must be a PNG data url")
	}
	if raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(e.QRDataURL, "data:image/png;base64,")); err != nil || !bytes.HasPrefix(raw, []byte("\x89PNG")) {
		t.Fatal("qr data url does not hold a PNG")
	}
	if len(e.Secret) < 16 {
		t.Fatalf("secret too short: %q", e.Secret)
	}
	c, _ := totp.GenerateCodeCustom(e.Secret, time.Now(), totp.ValidateOpts{Period: 30, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1})
	if _, ok := MatchTOTP(e.Secret, c, time.Now()); !ok {
		t.Fatal("a code from the new secret must verify")
	}
}

// stepGate mimics the database rule in SetTOTPStep: a step must be newer than the last accepted one.
func TestTOTPReuseRule(t *testing.T) {
	secret := "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"
	now := time.Unix(1_800_000_000, 0)
	c, _ := totp.GenerateCodeCustom(secret, now, totpOpts)
	step, ok := MatchTOTP(secret, c, now)
	if !ok {
		t.Fatal("code should match")
	}
	var last int64
	accept := func(step int64) bool {
		if step <= last {
			return false
		}
		last = step
		return true
	}
	if !accept(step) {
		t.Fatal("first use refused")
	}
	if accept(step) {
		t.Fatal("same code accepted twice")
	}
	prev, _ := totp.GenerateCodeCustom(secret, now.Add(-30*time.Second), totpOpts)
	pstep, _ := MatchTOTP(secret, prev, now)
	if accept(pstep) {
		t.Fatal("an older code was accepted after a newer one")
	}
}

func TestRecoveryCodes(t *testing.T) {
	codes, err := NewRecoveryCodes()
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != 10 {
		t.Fatalf("want 10 codes, got %d", len(codes))
	}
	shape := regexp.MustCompile(`^[a-z1-9]{5}-[a-z1-9]{5}$`)
	seen := map[string]bool{}
	for _, c := range codes {
		if !shape.MatchString(c) {
			t.Fatalf("code %q is not xxxxx-xxxxx from the safe alphabet", c)
		}
		if strings.ContainsAny(c, "ilo0") {
			t.Fatalf("code %q has a look alike character", c)
		}
		if seen[c] {
			t.Fatalf("duplicate code %q", c)
		}
		seen[c] = true
	}
	if len(recoveryAlphabet) != 32 {
		t.Fatalf("alphabet has %d letters, want 32", len(recoveryAlphabet))
	}
	// Normalisation: case, dash and spaces do not matter, the hash is stable.
	h1 := HashRecoveryCode("ABCDE-23456")
	h2 := HashRecoveryCode(" abcde23456 ")
	if !bytes.Equal(h1, h2) || len(h1) != 32 {
		t.Fatal("recovery code hash must ignore case, dash and spaces and be a SHA-256")
	}
	if bytes.Equal(h1, HashRecoveryCode("abcde-23457")) {
		t.Fatal("different codes must hash differently")
	}
	if !LooksLikeRecoveryCode("ABCDE-23456") || LooksLikeRecoveryCode("12345") {
		t.Fatal("recovery code shape check is wrong")
	}
}

func TestSessionTokens(t *testing.T) {
	a, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := NewToken()
	if a == b {
		t.Fatal("tokens must be random")
	}
	raw, err := base64.RawURLEncoding.DecodeString(a)
	if err != nil || len(raw) != 32 {
		t.Fatalf("token should be 32 random bytes base64url, got %d bytes err %v", len(raw), err)
	}
	if bytes.Equal(HashToken(a), []byte(a)) || len(HashToken(a)) != 32 {
		t.Fatal("stored value must be a SHA-256 of the token")
	}
}

func TestCSRFToken(t *testing.T) {
	secret := strings.Repeat("k", 40)
	tok := CSRFToken(secret, "session-1")
	if tok == CSRFToken(secret, "session-2") {
		t.Fatal("csrf token must differ per session")
	}
	if tok == CSRFToken("another-secret-another-secret-another", "session-1") {
		t.Fatal("csrf token must depend on the secret")
	}
	if !CheckCSRF(secret, "session-1", tok) {
		t.Fatal("valid token refused")
	}
	for _, bad := range []string{"", "x", tok + "x", CSRFToken(secret, "session-2")} {
		if CheckCSRF(secret, "session-1", bad) {
			t.Fatalf("bad csrf token %q accepted", bad)
		}
	}
}

func TestSessionCookieFlags(t *testing.T) {
	rec := httptest.NewRecorder()
	SetSessionCookie(rec, "tok")
	SetMFACookie(rec, "chal")
	cookies := rec.Result().Cookies()
	if len(cookies) != 2 {
		t.Fatalf("want 2 cookies, got %d", len(cookies))
	}
	want := map[string]int{"__Host-mc_session": 43200, "__Host-mc_mfa": 300}
	for _, c := range cookies {
		age, ok := want[c.Name]
		if !ok {
			t.Fatalf("unexpected cookie %s", c.Name)
		}
		if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.Domain != "" || c.MaxAge != age {
			t.Fatalf("cookie %s has wrong flags: %+v", c.Name, c)
		}
	}
	rec = httptest.NewRecorder()
	ClearSessionCookie(rec)
	ClearMFACookie(rec)
	for _, c := range rec.Result().Cookies() {
		if c.MaxAge >= 0 || c.Value != "" || !c.Secure || !c.HttpOnly || c.Path != "/" || c.Domain != "" {
			t.Fatalf("clearing cookie %s must expire it with the same flags: %+v", c.Name, c)
		}
	}
}

func TestMaskEmail(t *testing.T) {
	tests := map[string]string{
		"simran@gmail.com": "s***@gmail.com",
		"a@x.in":           "a***@x.in",
		"noatsign":         "***",
		"":                 "***",
	}
	for in, want := range tests {
		if got := MaskEmail(in); got != want {
			t.Errorf("MaskEmail(%q) = %q, want %q", in, got, want)
		}
	}
}

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
