package app_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

func loginBody(email, password, ts string) map[string]string {
	return map[string]string{"email": email, "password": password, "turnstile_token": ts}
}

func TestInviteAcceptEnrolLoginSessionLogout(t *testing.T) {
	e := newEnv(t)
	id, email, name, token := e.addMember(auth.RoleViewer)
	b := e.newBrowser()

	// The invite page shows who it is for.
	if r := b.get("/v1/auth/invites/" + token); r.code != 200 || r.str("full_name") != name || r.str("email") != email {
		t.Fatalf("invite info: %d %s", r.code, r.body)
	}
	// Unknown link.
	if r := b.get("/v1/auth/invites/not-a-real-token"); r.code != 404 || r.errCode() != "INVITE_NOT_FOUND" {
		t.Fatalf("unknown invite: %d %s", r.code, r.body)
	}

	// Password rules come back as a 400 on the password field.
	for _, pw := range []string{"short", strings.Repeat("a", 129), "my-" + strings.Split(email, "@")[0] + "-pass"} {
		r := b.post("/v1/auth/invites/"+token+"/accept", map[string]string{"password": pw})
		if r.code != 400 || r.errCode() != "VALIDATION" || !strings.Contains(string(r.body), `"password"`) {
			t.Fatalf("password %q should be refused on the password field: %d %s", pw, r.code, r.body)
		}
	}
	if e.queryInt(`SELECT count(*) FROM admin.mfa_challenges WHERE staff_id = $1::uuid`, id) != 0 {
		t.Fatal("a refused password must not open a challenge")
	}

	acc := b.post("/v1/auth/invites/"+token+"/accept", map[string]string{"password": testPassword})
	if acc.code != 200 {
		t.Fatalf("accept: %d %s", acc.code, acc.body)
	}
	if !strings.HasPrefix(acc.str("otpauth_url"), "otpauth://totp/") || !strings.HasPrefix(acc.str("qr_png"), "data:image/png;base64,") || acc.str("secret") == "" {
		t.Fatalf("accept body incomplete: %s", acc.body)
	}
	if b.cookie(auth.MFACookie) == "" {
		t.Fatal("accept must set the enrolment cookie")
	}
	// Nothing reaches the person's row until the first code is right.
	if e.queryInt(`SELECT count(*) FROM admin.staff_users WHERE id = $1::uuid AND password_hash IS NULL AND totp_secret_enc IS NULL AND status = 'invited'`, id) != 1 {
		t.Fatal("the password and secret must wait in the challenge until the first code is right")
	}
	p := &person{id: id, email: email, name: name, role: auth.RoleViewer, secret: acc.str("secret"), b: b}

	// A wrong first code is refused and the invite still works.
	if r := b.post("/v1/auth/invites/"+token+"/2fa", map[string]string{"code": "000000"}); r.code != 401 || r.errCode() != "INVALID_CODE" {
		t.Fatalf("wrong first code: %d %s", r.code, r.body)
	}
	fin := b.post("/v1/auth/invites/"+token+"/2fa", map[string]string{"code": e.codeNow(p)})
	if fin.code != 200 {
		t.Fatalf("finish: %d %s", fin.code, fin.body)
	}
	codes, _ := fin.json["recovery_codes"].([]any)
	if len(codes) != 10 {
		t.Fatalf("want 10 recovery codes, got %d", len(codes))
	}
	if fin.str("session", "user", "email") != email || fin.str("session", "user", "role") != "viewer" {
		t.Fatalf("session body wrong: %s", fin.body)
	}
	if b.cookie(auth.SessionCookie) == "" || b.cookie(auth.MFACookie) != "" {
		t.Fatalf("session cookie must be set and the challenge cookie cleared: %v", b.cookies)
	}
	if e.queryInt(`SELECT count(*) FROM admin.staff_users WHERE id = $1::uuid AND status = 'active' AND totp_enabled_at IS NOT NULL AND password_hash LIKE '$argon2id$%'`, id) != 1 {
		t.Fatal("the person should now be active with a hashed password and 2FA on")
	}
	if e.queryInt(`SELECT count(*) FROM admin.staff_users WHERE id = $1::uuid AND position($2 in encode(totp_secret_enc, 'escape')) > 0`, id, p.secret) != 0 {
		t.Fatal("the 2FA secret must be stored encrypted")
	}

	// The invite link is spent.
	if r := b.get("/v1/auth/invites/" + token); r.code != 404 {
		t.Fatalf("a used invite must be gone: %d", r.code)
	}

	// Session probe.
	s := b.get("/v1/auth/session")
	if s.code != 200 || s.str("user", "id") != id || s.str("csrf_token") == "" || s.str("expires_at") == "" || s.str("idle_expires_at") == "" {
		t.Fatalf("session: %d %s", s.code, s.body)
	}
	if perms, _ := s.json["permissions"].([]any); len(perms) != len(auth.PermissionsFor(auth.RoleViewer)) {
		t.Fatalf("a viewer gets exactly the viewer permissions, got %v", s.json["permissions"])
	}
	if s.json["step_up_until"] != nil {
		t.Fatal("no step up yet")
	}

	// Sign out, then the cookie is dead.
	old := b.cookie(auth.SessionCookie)
	if r := b.post("/v1/auth/logout", nil); r.code != 204 {
		t.Fatalf("logout: %d %s", r.code, r.body)
	}
	if b.cookie(auth.SessionCookie) != "" {
		t.Fatal("logout must clear the cookie")
	}
	b.cookies[auth.SessionCookie] = old
	if r := b.get("/v1/auth/session"); r.code != 401 || r.errCode() != "UNAUTHENTICATED" {
		t.Fatalf("a signed out session must be refused: %d %s", r.code, r.body)
	}

	// Sign in again with password and code.
	b2 := e.newBrowser()
	if r := b2.post("/v1/auth/login", loginBody(email, testPassword, goodTurnstile)); r.code != 200 || r.str("next") != "2fa" {
		t.Fatalf("login: %d %s", r.code, r.body)
	}
	if b2.cookie(auth.MFACookie) == "" || b2.cookie(auth.SessionCookie) != "" {
		t.Fatal("password step sets only the challenge cookie")
	}
	r := b2.post("/v1/auth/login/2fa", map[string]string{"code": e.nextCode(p)})
	if r.code != 200 || r.str("user", "email") != email || b2.cookie(auth.SessionCookie) == "" || b2.cookie(auth.MFACookie) != "" {
		t.Fatalf("2fa: %d %s %v", r.code, r.body, b2.cookies)
	}
	if e.queryInt(`SELECT count(*) FROM admin.sessions WHERE staff_id = $1::uuid AND revoked_at IS NULL`, id) != 1 {
		t.Fatal("each sign in is a new session, the signed out one stays revoked")
	}
}

// A person may skip the authenticator when joining, after confirming it: the password
// alone then signs them in, the account says the login code is off, the invite is used
// up, and the skip only works from the browser that just chose the password.
func TestInviteSkipLoginCode(t *testing.T) {
	e := newEnv(t)
	_, email, _, token := e.addMember("editor")
	b := e.newBrowser()

	// Without choosing a password first there is no challenge cookie, so nothing to skip.
	if r := b.post("/v1/auth/invites/"+token+"/skip-code", map[string]string{}); r.code != 401 || r.errCode() != "CHALLENGE_EXPIRED" {
		t.Fatalf("skip before a password: %d %s", r.code, r.body)
	}
	if acc := b.post("/v1/auth/invites/"+token+"/accept", map[string]string{"password": testPassword}); acc.code != 200 {
		t.Fatalf("accept invite: %d %s", acc.code, acc.body)
	}
	// Another browser holding only the link cannot skip for them.
	if r := e.newBrowser().post("/v1/auth/invites/"+token+"/skip-code", map[string]string{}); r.code != 401 || r.errCode() != "CHALLENGE_EXPIRED" {
		t.Fatalf("skip from another browser: %d %s", r.code, r.body)
	}
	skip := b.post("/v1/auth/invites/"+token+"/skip-code", map[string]string{})
	if skip.code != 200 || skip.str("next") != "done" {
		t.Fatalf("skip code: %d %s", skip.code, skip.body)
	}
	id := skip.json["session"].(map[string]any)["user"].(map[string]any)["id"].(string)
	e.ids = append(e.ids, id)
	if r := b.get("/v1/auth/session"); r.code != 200 || r.json["user"].(map[string]any)["two_factor"] != false {
		t.Fatalf("session after skipping: %d %s", r.code, r.body)
	}
	if r := b.get("/v1/auth/invites/" + token); r.code != 404 || r.errCode() != "INVITE_USED" {
		t.Fatalf("invite after skipping: %d %s", r.code, r.body)
	}
	// The challenge and the invite are used up, so neither step can be replayed.
	if r := b.post("/v1/auth/invites/"+token+"/skip-code", map[string]string{}); r.code != 404 {
		t.Fatalf("skip replayed: %d %s", r.code, r.body)
	}
	if r := b.post("/v1/auth/invites/"+token+"/2fa", map[string]string{"code": "000000"}); r.code != 404 {
		t.Fatalf("code step after skipping: %d %s", r.code, r.body)
	}
	if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action IN ('auth.enrolled', 'auth.login_code_off', 'auth.signed_in') AND actor_id = $1::uuid`, id); n != 3 {
		t.Fatalf("audit rows for joining without a code: got %d, want 3", n)
	}
	if n := e.queryInt(`SELECT count(*) FROM admin.staff_users WHERE id = $1::uuid AND status = 'active' AND NOT two_factor_on AND totp_secret_enc IS NULL AND totp_nonce IS NULL AND totp_enabled_at IS NULL`, id); n != 1 {
		t.Fatalf("account not active with the login code off")
	}
	if n := e.queryInt(`SELECT count(*) FROM admin.recovery_codes WHERE staff_id = $1::uuid`, id); n != 0 {
		t.Fatalf("recovery codes exist without an authenticator: %d", n)
	}

	// From now on the password alone signs them in, with no code screen.
	b2 := e.newBrowser()
	if r := b2.post("/v1/auth/login", map[string]string{"email": email, "password": testPassword, "turnstile_token": goodTurnstile}); r.code != 200 || r.str("next") != "done" {
		t.Fatalf("password only sign in: %d %s", r.code, r.body)
	}
	if r := b2.get("/v1/auth/session"); r.code != 200 {
		t.Fatalf("session after password only sign in: %d %s", r.code, r.body)
	}
}

func TestInviteExpiredAndReissued(t *testing.T) {
	e := newEnv(t)
	id, _, _, token := e.addMember(auth.RoleViewer)
	b := e.newBrowser()
	e.exec(`UPDATE admin.invites SET expires_at = now() - interval '1 minute' WHERE staff_id = $1::uuid`, id)
	if r := b.get("/v1/auth/invites/" + token); r.code != 410 || r.errCode() != "INVITE_EXPIRED" {
		t.Fatalf("expired invite: %d %s", r.code, r.body)
	}
	if r := b.post("/v1/auth/invites/"+token+"/accept", map[string]string{"password": testPassword}); r.code != 410 {
		t.Fatalf("an expired invite must not accept a password: %d", r.code)
	}
}

// Five wrong passwords from one address lock that address out of the account for 15 minutes (opening check 2,
// S14b): a stranger who knows the email cannot lock the owner out everywhere, the owner signs in from elsewhere.
func TestLoginFailuresLockTheAccount(t *testing.T) {
	e := newEnv(t)
	p := e.join(auth.RoleViewer)
	b := e.newBrowser()
	bad := loginBody(p.email, "not-the-password-123", goodTurnstile)

	// The first four wrong passwords, and the fifth that locks, all answer the same way.
	var first *resp
	for i := 1; i <= 5; i++ {
		r := b.post("/v1/auth/login", bad)
		if r.code != 401 || r.errCode() != "INVALID_CREDENTIALS" || r.str("error", "message") != "That email and password do not match." {
			t.Fatalf("failure %d: %d %s", i, r.code, r.body)
		}
		if first == nil {
			first = r
		}
	}
	if e.queryInt(`SELECT count(*) FROM admin.sign_in_tries WHERE staff_id = $1::uuid AND locked_until > now()`, p.id) != 1 {
		t.Fatal("the fifth wrong password must lock this address out, even though it answers 401")
	}
	if e.queryInt(`SELECT count(*) FROM admin.staff_users WHERE id = $1::uuid AND locked_until > now()`, p.id) != 0 {
		t.Fatal("five wrong passwords from one address must not lock the account everywhere")
	}
	// More wrong passwords while locked look the same and are not counted.
	for i := 0; i < 2; i++ {
		r := b.post("/v1/auth/login", bad)
		if r.code != 401 || r.errCode() != "INVALID_CREDENTIALS" || r.str("error", "message") != first.str("error", "message") || r.header.Get("Retry-After") != "" {
			t.Fatalf("a wrong password on a locked address must look like any wrong password: %d %v %s", r.code, r.header, r.body)
		}
	}
	// A visitor guessing emails cannot tell this account from one that does not exist.
	ghost := b.post("/v1/auth/login", loginBody(e.ghostEmail(), "not-the-password-123", goodTurnstile))
	if ghost.code != first.code || ghost.errCode() != first.errCode() || ghost.str("error", "message") != first.str("error", "message") {
		t.Fatalf("unknown email and locked account must answer alike: %d %s vs %d %s", ghost.code, ghost.body, first.code, first.body)
	}
	// Only someone who knows the password is told about the lock.
	r := b.post("/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile))
	if r.code != 429 || r.errCode() != "ACCOUNT_LOCKED" || r.header.Get("Retry-After") == "" {
		t.Fatalf("the right password from the locked address: %d %v %s", r.code, r.header, r.body)
	}
	if !strings.Contains(r.str("error", "message"), "PM.") && !strings.Contains(r.str("error", "message"), "AM.") {
		t.Fatalf("the lock message should give a 12 hour time: %s", r.str("error", "message"))
	}
	if b.cookie(auth.MFACookie) != "" {
		t.Fatal("a locked address must not get a challenge")
	}
	// The person signs in from anywhere else as usual.
	elsewhere := e.newBrowser()
	if r := elsewhere.post("/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile)); r.code != 200 {
		t.Fatalf("the right password from another address: %d %s", r.code, r.body)
	}
	if r := elsewhere.post("/v1/auth/login/2fa", map[string]string{"code": e.nextCode(p)}); r.code != 200 {
		t.Fatalf("2fa from another address: %d %s", r.code, r.body)
	}
	// Audit: exactly the five counted failures and the address lock, no account lock. Every test email masks to the
	// same text, so only this run's own addresses are counted, whatever another run left in the shared database.
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'auth.sign_in_failed' AND after->>'email' = $1 AND ip <<= ($2::text || '/48')::inet`, auth.MaskEmail(p.email), e.net) != 5 {
		t.Fatal("five failed sign ins should be audited, and none after the lock")
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'auth.address_locked' AND actor_id = $1::uuid`, p.id) != 1 ||
		e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'auth.locked' AND actor_id = $1::uuid`, p.id) != 0 {
		t.Fatal("the address lock is audited, and the account was never locked")
	}

	// When the lock passes the right password works from the locked address too, and its count starts again.
	e.exec(`UPDATE admin.sign_in_tries SET locked_until = now() - interval '1 second' WHERE staff_id = $1::uuid`, p.id)
	if r := b.post("/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile)); r.code != 200 {
		t.Fatalf("after the lock: %d %s", r.code, r.body)
	}
	if r := b.post("/v1/auth/login/2fa", map[string]string{"code": e.nextCode(p)}); r.code != 200 {
		t.Fatalf("2fa after the lock: %d %s", r.code, r.body)
	}
	if n := e.queryInt(`SELECT count(*) FROM admin.sign_in_tries WHERE staff_id = $1::uuid`, p.id); n != 0 {
		t.Fatalf("a full sign in clears the address's count: %d left", n)
	}
	if e.queryInt(`SELECT failed_logins FROM admin.staff_users WHERE id = $1::uuid`, p.id) != 0 {
		t.Fatal("a full sign in resets the account's count")
	}
}

// Guessing spread over four addresses: each keeps its five tries, and the twentieth wrong one locks the whole
// account everywhere for 15 minutes, audited once.
func TestLoginFailuresFromManyAddressesLockTheAccount(t *testing.T) {
	e := newEnv(t)
	p := e.join(auth.RoleViewer)
	bad := loginBody(p.email, "not-the-password-123", goodTurnstile)
	var last *browser
	for a := 0; a < 4; a++ {
		last = e.newBrowser()
		for i := 0; i < 5; i++ {
			if r := last.post("/v1/auth/login", bad); r.code != 401 {
				t.Fatalf("address %d, try %d: %d %s", a, i, r.code, r.body)
			}
		}
	}
	// The twentieth wrong try was also the last address's fifth: that address is locked too, so its spent tries
	// can never outlast the account's lock.
	if n := e.queryInt(`SELECT count(*) FROM admin.sign_in_tries WHERE staff_id = $1::uuid AND locked_until > now()`, p.id); n != 4 {
		t.Fatalf("addresses locked = %d, want all 4", n)
	}
	if e.queryInt(`SELECT count(*) FROM admin.staff_users WHERE id = $1::uuid AND locked_until > now()`, p.id) != 1 {
		t.Fatal("twenty wrong passwords from many addresses must lock the account")
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'auth.locked' AND actor_id = $1::uuid`, p.id) != 1 {
		t.Fatal("the account lock is audited once")
	}
	if r := e.newBrowser().post("/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile)); r.code != 429 || r.errCode() != "ACCOUNT_LOCKED" {
		t.Fatalf("the right password from a fresh address while the account is locked: %d %s", r.code, r.body)
	}
	// When both locks have run out, the last address signs in again with the right password.
	e.exec(`UPDATE admin.staff_users SET locked_until = now() - interval '1 second' WHERE id = $1::uuid`, p.id)
	e.exec(`UPDATE admin.sign_in_tries SET locked_until = now() - interval '1 second' WHERE staff_id = $1::uuid`, p.id)
	if r := last.post("/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile)); r.code != 200 {
		t.Fatalf("the last address after both locks ran out: %d %s", r.code, r.body)
	}
}

// A right password gives its try back, so signing in correctly never edges
// the account toward a lock.
func TestRightPasswordDoesNotUseUpTries(t *testing.T) {
	e := newEnv(t)
	p := e.join(auth.RoleViewer)
	for i := 0; i < 8; i++ {
		if r := e.newBrowser().post("/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile)); r.code != 200 {
			t.Fatalf("right password %d: %d %s", i, r.code, r.body)
		}
	}
	if e.queryInt(`SELECT failed_logins FROM admin.staff_users WHERE id = $1::uuid`, p.id) != 0 {
		t.Fatal("right passwords must not leave anything counted")
	}
	// Four wrong then the right one still gets in, and the fifth try is not lost.
	b := e.newBrowser()
	for i := 0; i < 4; i++ {
		b.post("/v1/auth/login", loginBody(p.email, "not-the-password-123", goodTurnstile))
	}
	if r := b.post("/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile)); r.code != 200 {
		t.Fatalf("the right password as the fifth try: %d %s", r.code, r.body)
	}
	if e.queryInt(`SELECT failed_logins FROM admin.staff_users WHERE id = $1::uuid`, p.id) != 4 {
		t.Fatal("the four wrong passwords stay counted until a full sign in")
	}
}

func TestWrongCodesLockToo(t *testing.T) {
	e := newEnv(t)
	p := e.join(auth.RoleViewer)
	b := e.newBrowser()
	if r := b.post("/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile)); r.code != 200 {
		t.Fatalf("login: %d", r.code)
	}
	for i := 1; i <= 4; i++ {
		r := b.post("/v1/auth/login/2fa", map[string]string{"code": "000000"})
		if r.code != 401 || r.errCode() != "INVALID_CODE" || r.str("error", "message") != "That code is not right or has expired." {
			t.Fatalf("wrong code %d: %d %s", i, r.code, r.body)
		}
	}
	// Five wrong codes end the challenge and lock the account.
	r := b.post("/v1/auth/login/2fa", map[string]string{"code": "000000"})
	if r.code != 429 || r.errCode() != "ACCOUNT_LOCKED" {
		t.Fatalf("the fifth wrong code: %d %s", r.code, r.body)
	}
	if e.queryInt(`SELECT count(*) FROM admin.mfa_challenges WHERE staff_id = $1::uuid AND used_at IS NULL`, p.id) != 0 {
		t.Fatal("five wrong codes must end the challenge")
	}
}

func TestChallengeEndsAfterFiveWrongCodesAcrossAFreshAccount(t *testing.T) {
	// Failures from an earlier lock window must not matter: put the person
	// at three failures, then five wrong codes still end the challenge first.
	e := newEnv(t)
	p := e.join(auth.RoleViewer)
	b := e.newBrowser()
	if r := b.post("/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile)); r.code != 200 {
		t.Fatalf("login: %d", r.code)
	}
	ch := b.cookie(auth.MFACookie)
	e.exec(`UPDATE admin.mfa_challenges SET attempts = 4 WHERE staff_id = $1::uuid AND used_at IS NULL`, p.id)
	r := b.post("/v1/auth/login/2fa", map[string]string{"code": "111111"})
	if r.code != 401 || r.errCode() != "CHALLENGE_EXPIRED" || r.str("error", "message") != "Please sign in again." {
		t.Fatalf("the fifth try must end the challenge: %d %s", r.code, r.body)
	}
	// The right code no longer helps on that challenge.
	b.cookies[auth.MFACookie] = ch
	if r := b.post("/v1/auth/login/2fa", map[string]string{"code": e.nextCode(p)}); r.code != 401 || r.errCode() != "CHALLENGE_EXPIRED" {
		t.Fatalf("an ended challenge must stay ended: %d %s", r.code, r.body)
	}
}

func TestReusedCodeAndExpiredChallenge(t *testing.T) {
	e := newEnv(t)
	p := e.join(auth.RoleViewer)

	// A code that signed someone in cannot sign anyone in again.
	b := e.newBrowser()
	b.post("/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile))
	code := e.nextCode(p)
	if r := b.post("/v1/auth/login/2fa", map[string]string{"code": code}); r.code != 200 {
		t.Fatalf("first use: %d %s", r.code, r.body)
	}
	b2 := e.newBrowser()
	b2.post("/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile))
	if r := b2.post("/v1/auth/login/2fa", map[string]string{"code": code}); r.code != 401 || r.errCode() != "INVALID_CODE" {
		t.Fatalf("a reused code must be refused: %d %s", r.code, r.body)
	}
	// A fresh code still works on that same challenge.
	if r := b2.post("/v1/auth/login/2fa", map[string]string{"code": e.nextCode(p)}); r.code != 200 {
		t.Fatalf("a fresh code: %d %s", r.code, r.body)
	}

	// An expired challenge.
	b3 := e.newBrowser()
	b3.post("/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile))
	e.exec(`UPDATE admin.mfa_challenges SET expires_at = now() - interval '1 second' WHERE staff_id = $1::uuid AND used_at IS NULL`, p.id)
	if r := b3.post("/v1/auth/login/2fa", map[string]string{"code": e.nextCode(p)}); r.code != 401 || r.errCode() != "CHALLENGE_EXPIRED" {
		t.Fatalf("expired challenge: %d %s", r.code, r.body)
	}
	// No challenge cookie at all.
	b4 := e.newBrowser()
	if r := b4.post("/v1/auth/login/2fa", map[string]string{"code": e.nextCode(p)}); r.code != 401 || r.errCode() != "CHALLENGE_EXPIRED" {
		t.Fatalf("no challenge: %d %s", r.code, r.body)
	}
}

func TestRecoveryCodeWorksOnce(t *testing.T) {
	e := newEnv(t)
	p := e.join(auth.RoleViewer)
	rc := p.recovery[0]

	b := e.newBrowser()
	b.post("/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile))
	if r := b.post("/v1/auth/login/2fa", map[string]string{"recovery_code": strings.ToUpper(rc)}); r.code != 200 {
		t.Fatalf("recovery code (any case) should sign in: %d %s", r.code, r.body)
	}
	b2 := e.newBrowser()
	b2.post("/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile))
	if r := b2.post("/v1/auth/login/2fa", map[string]string{"recovery_code": rc}); r.code != 401 || r.errCode() != "INVALID_CODE" {
		t.Fatalf("a used recovery code must be refused: %d %s", r.code, r.body)
	}
	if r := b2.post("/v1/auth/login/2fa", map[string]string{"recovery_code": "aaaaa-bbbbb"}); r.code != 401 {
		t.Fatalf("an unknown recovery code must be refused: %d", r.code)
	}
	if r := b2.post("/v1/auth/login/2fa", map[string]string{}); r.code != 400 || r.errCode() != "VALIDATION" {
		t.Fatalf("an empty body must be a validation error: %d %s", r.code, r.body)
	}
	if r := b2.post("/v1/auth/login/2fa", map[string]string{"recovery_code": p.recovery[1]}); r.code != 200 {
		t.Fatalf("another unused code works: %d %s", r.code, r.body)
	}
}

func TestSessionsExpireRevokeAndGoIdle(t *testing.T) {
	e := newEnv(t)
	p := e.join(auth.RoleViewer)

	t.Run("revoked", func(t *testing.T) {
		b := e.signIn(p)
		e.exec(`UPDATE admin.sessions SET revoked_at = now() WHERE staff_id = $1::uuid`, p.id)
		if r := b.get("/v1/auth/session"); r.code != 401 {
			t.Fatalf("revoked: %d", r.code)
		}
	})
	t.Run("idle for 121 minutes", func(t *testing.T) {
		b := e.signIn(p)
		e.exec(`UPDATE admin.sessions SET last_seen_at = last_seen_at - interval '121 minutes' WHERE staff_id = $1::uuid AND revoked_at IS NULL`, p.id)
		if r := b.get("/v1/auth/session"); r.code != 401 || r.errCode() != "UNAUTHENTICATED" {
			t.Fatalf("idle: %d %s", r.code, r.body)
		}
	})
	t.Run("idle for 119 minutes is still fine and activity moves the clock", func(t *testing.T) {
		b := e.signIn(p)
		e.exec(`UPDATE admin.sessions SET last_seen_at = last_seen_at - interval '119 minutes' WHERE staff_id = $1::uuid AND revoked_at IS NULL`, p.id)
		if r := b.get("/v1/auth/session"); r.code != 200 {
			t.Fatalf("119 minutes idle: %d %s", r.code, r.body)
		}
		if e.queryInt(`SELECT count(*) FROM admin.sessions WHERE staff_id = $1::uuid AND revoked_at IS NULL AND last_seen_at > now() - interval '5 minutes'`, p.id) < 1 {
			t.Fatal("a request should move last_seen_at forward")
		}
	})
	t.Run("absolute 12 hours", func(t *testing.T) {
		b := e.signIn(p)
		e.exec(`UPDATE admin.sessions SET expires_at = now() - interval '1 second' WHERE staff_id = $1::uuid AND revoked_at IS NULL`, p.id)
		if r := b.get("/v1/auth/session"); r.code != 401 {
			t.Fatalf("expired: %d", r.code)
		}
	})
	t.Run("a disabled person is signed out at once", func(t *testing.T) {
		q := e.join(auth.RoleViewer)
		e.exec(`UPDATE admin.staff_users SET status = 'disabled' WHERE id = $1::uuid`, q.id)
		if r := q.b.get("/v1/auth/session"); r.code != 401 {
			t.Fatalf("disabled: %d", r.code)
		}
	})
	t.Run("a garbage cookie is just signed out", func(t *testing.T) {
		b := e.newBrowser()
		b.cookies[auth.SessionCookie] = "garbage"
		if r := b.get("/v1/auth/session"); r.code != 401 {
			t.Fatalf("garbage: %d", r.code)
		}
	})
}

func TestEverythingUnderV1NeedsASession(t *testing.T) {
	e := newEnv(t)
	b := e.newBrowser()
	protected := []struct{ method, path string }{
		{"GET", "/v1/system/status"}, {"GET", "/v1/team"}, {"POST", "/v1/team/invites"}, {"POST", "/v1/team/0190c1a2-0000-7000-8000-000000000001/invite"},
		{"PATCH", "/v1/team/0190c1a2-0000-7000-8000-000000000001"}, {"GET", "/v1/audit"}, {"POST", "/v1/auth/logout"},
		{"POST", "/v1/auth/step-up"}, {"GET", "/v1/auth/sessions"}, {"DELETE", "/v1/auth/sessions/0190c1a2-0000-7000-8000-000000000001"},
		{"POST", "/v1/auth/sessions/revoke-others"}, {"POST", "/v1/auth/recovery-codes"},
	}
	for _, rt := range protected {
		r := b.call(rt.method, rt.path, nil)
		if r.code != 401 || r.errCode() != "UNAUTHENTICATED" {
			t.Errorf("%s %s signed out: %d %s", rt.method, rt.path, r.code, r.body)
		}
	}
	// The listed public ones answer without a session.
	if r := b.get("/v1/auth/session"); r.code != 401 || r.errCode() != "UNAUTHENTICATED" {
		t.Errorf("session probe: %d", r.code)
	}
	if r := b.get("/v1/auth/invites/nope"); r.code != 404 || r.errCode() != "INVITE_NOT_FOUND" {
		t.Errorf("invite probe: %d", r.code)
	}
	if r := b.post("/v1/auth/login", loginBody(e.testEmail(), testPassword, goodTurnstile)); r.code != 401 || r.errCode() != "INVALID_CREDENTIALS" {
		t.Errorf("login with an unknown email: %d %s", r.code, r.body)
	}
	// Health checks stay public and unknown paths stay plain 404s.
	if r := b.get("/health"); r.code != 200 {
		t.Errorf("health: %d", r.code)
	}
	if r := b.get("/v1/does-not-exist"); r.code != 404 {
		t.Errorf("unknown path: %d", r.code)
	}
}

func TestLoginErrorsAreGenericAndChecked(t *testing.T) {
	e := newEnv(t)
	p := e.join(auth.RoleViewer)
	invited, invitedEmail, _, _ := e.addMember(auth.RoleViewer)
	_ = invited
	disabled := e.join(auth.RoleViewer)
	e.exec(`UPDATE admin.staff_users SET status = 'disabled' WHERE id = $1::uuid`, disabled.id)
	nb := e.newBrowser // every request from its own address, so the per address limit never gets in the way

	generic := func(name, email, password string) {
		r := nb().post("/v1/auth/login", loginBody(email, password, goodTurnstile))
		if r.code != 401 || r.errCode() != "INVALID_CREDENTIALS" || r.str("error", "message") != "That email and password do not match." {
			t.Errorf("%s: %d %s", name, r.code, r.body)
		}
	}
	generic("unknown email", e.testEmail(), testPassword)
	generic("wrong password", p.email, "wrong-wrong-wrong-1")
	generic("invited account", invitedEmail, testPassword)
	generic("disabled account", disabled.email, testPassword)

	// Validation and the Turnstile check.
	if r := nb().post("/v1/auth/login", map[string]string{"email": "not-an-email", "password": "x", "turnstile_token": goodTurnstile}); r.code != 400 || r.errCode() != "VALIDATION" {
		t.Errorf("bad email: %d %s", r.code, r.body)
	}
	if r := nb().post("/v1/auth/login", map[string]string{"email": p.email, "password": testPassword}); r.code != 400 || r.errCode() != "VALIDATION" {
		t.Errorf("missing turnstile token: %d %s", r.code, r.body)
	}
	if r := nb().post("/v1/auth/login", loginBody(p.email, testPassword, badTurnstile)); r.code != 400 || r.errCode() != "TURNSTILE_FAILED" || r.str("error", "message") != "Please complete the check and try again." {
		t.Errorf("failed turnstile: %d %s", r.code, r.body)
	}
	if r := nb().post("/v1/auth/login", loginBody(p.email, testPassword, downTurnstile)); r.code != 503 || r.errCode() != "TURNSTILE_UNAVAILABLE" {
		t.Errorf("turnstile down must fail closed: %d %s", r.code, r.body)
	}
	if e.queryInt(`SELECT failed_logins FROM admin.staff_users WHERE id = $1::uuid`, p.id) != 1 {
		t.Error("only the one real wrong password should have counted, not the Turnstile failures")
	}
	if r := nb().call("POST", "/v1/auth/login", nil); r.code != 400 {
		t.Errorf("empty body: %d", r.code)
	}
	if r := nb().call("POST", "/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile), withHeader("Origin", "https://evil.example")); r.code != 403 || r.errCode() != "BAD_ORIGIN" {
		t.Errorf("a login from another origin: %d %s", r.code, r.body)
	}
	if r := nb().call("POST", "/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile), noHeader("Origin")); r.code != 403 || r.errCode() != "BAD_ORIGIN" {
		t.Errorf("a login without an origin: %d %s", r.code, r.body)
	}
}

func TestLoginRateLimitPerAddress(t *testing.T) {
	e := newEnv(t)
	b := e.newBrowser()
	for i := 1; i <= 10; i++ {
		r := b.post("/v1/auth/login", loginBody(e.testEmail(), testPassword, goodTurnstile))
		if r.code != 401 {
			t.Fatalf("request %d: %d %s", i, r.code, r.body)
		}
	}
	r := b.post("/v1/auth/login", loginBody(e.testEmail(), testPassword, goodTurnstile))
	if r.code != 429 || r.errCode() != "RATE_LIMITED" || r.header.Get("Retry-After") == "" {
		t.Fatalf("the eleventh login in 15 minutes must be limited: %d %v %s", r.code, r.header, r.body)
	}
	// Another address is not affected.
	if r := e.newBrowser().post("/v1/auth/login", loginBody(e.testEmail(), testPassword, goodTurnstile)); r.code != 401 {
		t.Fatalf("limits are per address: %d", r.code)
	}
}

func TestCSRFAndOriginOnSignedInRequests(t *testing.T) {
	e := newEnv(t)
	p := e.join(auth.RoleViewer)
	b := e.signIn(p)

	if r := b.call("POST", "/v1/auth/sessions/revoke-others", nil, noHeader("X-CSRF-Token")); r.code != 403 || r.errCode() != "CSRF_FAILED" {
		t.Errorf("missing csrf: %d %s", r.code, r.body)
	}
	if r := b.call("POST", "/v1/auth/sessions/revoke-others", nil, withHeader("X-CSRF-Token", "wrong")); r.code != 403 || r.errCode() != "CSRF_FAILED" {
		t.Errorf("wrong csrf: %d %s", r.code, r.body)
	}
	other := e.signIn(p) // a second session has its own token
	if r := b.call("POST", "/v1/auth/sessions/revoke-others", nil, withHeader("X-CSRF-Token", other.csrf)); r.code != 403 || r.errCode() != "CSRF_FAILED" {
		t.Errorf("another session's csrf: %d %s", r.code, r.body)
	}
	if r := b.call("POST", "/v1/auth/sessions/revoke-others", nil, withHeader("Origin", "https://evil.example")); r.code != 403 || r.errCode() != "BAD_ORIGIN" {
		t.Errorf("bad origin: %d %s", r.code, r.body)
	}
	if r := b.call("POST", "/v1/auth/sessions/revoke-others", nil, noHeader("Origin")); r.code != 403 || r.errCode() != "BAD_ORIGIN" {
		t.Errorf("missing origin: %d %s", r.code, r.body)
	}
	if r := b.call("GET", "/v1/auth/sessions", nil); r.code != 200 {
		t.Errorf("a read needs no csrf or origin: %d", r.code)
	}
	if r := b.post("/v1/auth/sessions/revoke-others", nil); r.code != 200 || r.json["revoked"] != float64(2) {
		t.Errorf("with the right headers: %d %s", r.code, r.body)
	}
	// Moving time does not matter for the CSRF check itself.
	e.clk.Advance(time.Second)
}

func TestSessionsListRevokeAndSignOutEverywhereElse(t *testing.T) {
	e := newEnv(t)
	p := e.join(auth.RoleViewer)
	q := e.join(auth.RoleViewer)
	a, bb, c := e.signIn(p), e.signIn(p), e.signIn(p)

	list := a.get("/v1/auth/sessions")
	items, _ := list.json["items"].([]any)
	if list.code != 200 || len(items) != 4 { // the joining session plus three sign ins
		t.Fatalf("list: %d %d items %s", list.code, len(items), list.body)
	}
	current := 0
	for _, it := range items {
		m := it.(map[string]any)
		if m["current"] == true {
			current++
		}
		if m["ip"] == "" || !strings.Contains(m["user_agent"].(string), "Chrome") {
			t.Fatalf("item should carry ip and user agent: %v", m)
		}
	}
	if current != 1 {
		t.Fatalf("exactly one row is this device, got %d", current)
	}

	// Someone else's session is a 404, a made up id is a 404.
	theirs := q.b.get("/v1/auth/sessions").json["items"].([]any)[0].(map[string]any)["id"].(string)
	if r := a.del("/v1/auth/sessions/" + theirs); r.code != 404 {
		t.Fatalf("another person's session: %d", r.code)
	}
	if r := a.del("/v1/auth/sessions/not-a-uuid"); r.code != 404 {
		t.Fatalf("bad id: %d", r.code)
	}
	if r := q.b.get("/v1/auth/session"); r.code != 200 {
		t.Fatal("their session must be untouched")
	}

	// Revoke one of mine by id.
	var other string
	for _, it := range items {
		m := it.(map[string]any)
		if m["current"] != true {
			other = m["id"].(string)
			break
		}
	}
	if r := a.del("/v1/auth/sessions/" + other); r.code != 204 {
		t.Fatalf("revoke: %d", r.code)
	}
	// Sign out everywhere else keeps this one.
	r := a.post("/v1/auth/sessions/revoke-others", nil)
	if r.code != 200 || r.json["revoked"] != float64(2) {
		t.Fatalf("revoke others: %d %s", r.code, r.body)
	}
	if a.get("/v1/auth/session").code != 200 {
		t.Fatal("the current session must survive")
	}
	for name, other := range map[string]*browser{"second": bb, "third": c, "first sign in": p.b} {
		if r := other.get("/v1/auth/session"); r.code != 401 {
			t.Fatalf("the %s session must be dead, got %d", name, r.code)
		}
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'session.revoked' AND actor_id = $1::uuid`, p.id) < 2 {
		t.Fatal("revoking sessions should be audited")
	}
}

func TestStepUpAndRecoveryCodeRenewal(t *testing.T) {
	e := newEnv(t)
	p := e.join(auth.RoleViewer)
	b := e.signIn(p)

	// Renewing recovery codes needs a fresh code first.
	if r := b.post("/v1/auth/recovery-codes", nil); r.code != 403 || r.errCode() != "STEP_UP_REQUIRED" {
		t.Fatalf("no step up: %d %s", r.code, r.body)
	}
	if r := b.post("/v1/auth/step-up", map[string]string{"code": "000000"}); r.code != 401 || r.errCode() != "INVALID_CODE" {
		t.Fatalf("wrong step up code: %d %s", r.code, r.body)
	}
	if r := b.post("/v1/auth/step-up", map[string]string{}); r.code != 400 {
		t.Fatalf("empty step up: %d", r.code)
	}
	code := e.nextCode(p)
	r := b.post("/v1/auth/step-up", map[string]string{"code": code})
	if r.code != 200 || r.str("step_up_until") == "" {
		t.Fatalf("step up: %d %s", r.code, r.body)
	}
	// The same code cannot open another window.
	b2 := e.signIn(p)
	_ = b2
	if r := b.post("/v1/auth/step-up", map[string]string{"code": code}); r.code != 401 {
		t.Fatalf("a reused step up code: %d %s", r.code, r.body)
	}
	if s := b.get("/v1/auth/session"); s.str("step_up_until") == "" {
		t.Fatalf("session should show the open window: %s", s.body)
	}

	// Within the window the codes are renewed and the old ones die.
	old := p.recovery[0]
	rc := b.post("/v1/auth/recovery-codes", nil)
	if rc.code != 200 {
		t.Fatalf("renew: %d %s", rc.code, rc.body)
	}
	if n := len(rc.json["recovery_codes"].([]any)); n != 10 {
		t.Fatalf("want 10 new codes, got %d", n)
	}
	c := e.newBrowser()
	c.post("/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile))
	if r := c.post("/v1/auth/login/2fa", map[string]string{"recovery_code": old}); r.code != 401 {
		t.Fatalf("an old recovery code must be dead: %d", r.code)
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action IN ('auth.step_up','auth.recovery_codes_renewed') AND actor_id = $1::uuid`, p.id) != 2 {
		t.Fatal("step up and renewal should be audited")
	}

	// After five minutes the window has closed again.
	e.clk.Advance(6 * time.Minute)
	if r := b.post("/v1/auth/recovery-codes", nil); r.code != 403 || r.errCode() != "STEP_UP_REQUIRED" {
		t.Fatalf("an old step up must lapse: %d %s", r.code, r.body)
	}
}

// Whatever a client puts in the address headers, a wrong password is still
// counted and audited: the garbage is ignored, and with no valid address at
// all the address is stored as NULL.
func TestGarbageAddressHeadersNeverBreakFailedSignIn(t *testing.T) {
	e := newEnv(t)
	p := e.join(auth.RoleViewer)
	garbage := []func(*http.Request){
		noHeader("X-Norave-Client-IP"),
		withHeader("CF-Connecting-IP", "'; DROP TABLE admin.audit_log;--"),
		withHeader("X-Forwarded-For", "not an address, 1.2.3.4"),
	}
	last := func(addr string) func(*http.Request) {
		return func(r *http.Request) { r.RemoteAddr = addr }
	}
	bad := loginBody(p.email, "not-the-password-123", goodTurnstile)

	// Garbage in every header, a real socket address: the socket address is used.
	b := e.newBrowser()
	for i := 0; i < 2; i++ {
		r := b.call("POST", "/v1/auth/login", bad, append(garbage, last("["+e.net+"77]:5000"))...)
		if r.code != 401 || r.errCode() != "INVALID_CREDENTIALS" {
			t.Fatalf("garbage headers, wrong password: %d %s", r.code, r.body)
		}
	}
	if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'auth.sign_in_failed' AND ip = $1::inet`, e.net+"77"); n != 2 {
		t.Fatalf("both failures should be audited from the socket address, got %d", n)
	}

	// Garbage everywhere and no usable socket address: still counted and audited, address NULL. Every test address
	// masks the same, so only this run's rows are counted (earlier runs on the shared database leave theirs).
	since := e.queryStr(`SELECT now()::text`)
	for i := 0; i < 3; i++ {
		r := b.call("POST", "/v1/auth/login", bad, append(garbage, last("no-address"))...)
		if r.code != 401 || r.errCode() != "INVALID_CREDENTIALS" {
			t.Fatalf("no valid address at all, wrong password %d: %d %s", i, r.code, r.body)
		}
	}
	if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'auth.sign_in_failed' AND after->>'email' = $1 AND ip IS NULL
	    AND created_at >= $2::timestamptz`, auth.MaskEmail(p.email), since); n != 3 {
		t.Fatalf("three failures without an address should be audited with a NULL address, got %d", n)
	}
	if n := e.queryInt(`SELECT failed_logins FROM admin.staff_users WHERE id = $1::uuid`, p.id); n != 5 || e.isLocked(p.id) {
		t.Fatalf("all five failures must count on the account, which stays open below its own limit, got %d", n)
	}

	// Sign in works through the same garbage and records a session with a NULL address.
	e.exec(`UPDATE admin.staff_users SET locked_until = NULL WHERE id = $1::uuid`, p.id)
	c := e.newBrowser()
	mods := append(garbage, last("no-address"))
	if r := c.call("POST", "/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile), mods...); r.code != 200 {
		t.Fatalf("login through garbage headers: %d %s", r.code, r.body)
	}
	if r := c.call("POST", "/v1/auth/login/2fa", map[string]string{"code": e.nextCode(p)}, mods...); r.code != 200 {
		t.Fatalf("2fa through garbage headers: %d %s", r.code, r.body)
	}
	if n := e.queryInt(`SELECT count(*) FROM admin.sessions WHERE staff_id = $1::uuid AND ip IS NULL`, p.id); n != 1 {
		t.Fatalf("the new session should have a NULL address, got %d such sessions", n)
	}
}
