package app_test

import (
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// The login code switch (owner decision 2026-11-13): off means the password alone signs in and confirms
// sensitive actions; on again means scanning a new authenticator, and the old one stops working.
func TestLoginCodeOffAndOnAgain(t *testing.T) {
	e := newEnv(t)
	p := e.join(auth.RoleViewer)
	b := p.b

	user := func(r *resp) map[string]any {
		u, _ := r.json["user"].(map[string]any)
		return u
	}
	if s := b.get("/v1/auth/session"); user(s)["two_factor"] != true {
		t.Fatalf("a new person starts with the login code on: %s", s.body)
	}

	// Turning it off needs a fresh code first: an open session alone cannot switch it off.
	if r := b.post("/v1/auth/login-code/off", map[string]string{"password": testPassword}); r.code != 403 || r.errCode() != "STEP_UP_REQUIRED" {
		t.Fatalf("turn off without a fresh code: %d %s", r.code, r.body)
	}
	if r := b.post("/v1/auth/step-up", map[string]string{"code": e.nextCode(p)}); r.code != 200 {
		t.Fatalf("step up before turning off: %d %s", r.code, r.body)
	}
	// Then the right password, and a wrong one says so without signing anyone out.
	if r := b.post("/v1/auth/login-code/off", map[string]string{"password": "not-the-password-123"}); r.code != 401 || r.errCode() != "INVALID_CODE" {
		t.Fatalf("wrong password to turn off: %d %s", r.code, r.body)
	}
	if r := b.post("/v1/auth/login-code/off", map[string]string{"password": testPassword}); r.code != 204 {
		t.Fatalf("turn off: %d %s", r.code, r.body)
	}
	if s := b.get("/v1/auth/session"); user(s)["two_factor"] != false {
		t.Fatalf("the session should show the code off: %s", s.body)
	}

	// Signing in is now the password alone.
	c := e.newBrowser()
	if r := c.post("/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile)); r.code != 200 || r.str("next") != "done" {
		t.Fatalf("password only sign in: %d %s", r.code, r.body)
	}
	if s := c.get("/v1/auth/session"); s.code != 200 {
		t.Fatalf("signed in with the password alone: %d %s", s.code, s.body)
	}
	// A wrong password still fails like any other.
	if r := e.newBrowser().post("/v1/auth/login", loginBody(p.email, "not-the-password-123", goodTurnstile)); r.code != 401 {
		t.Fatalf("wrong password with the code off: %d %s", r.code, r.body)
	}

	// Sensitive actions ask for the password instead of a code.
	if r := c.post("/v1/auth/step-up", map[string]string{"code": e.nextCode(p)}); r.code != 401 {
		t.Fatalf("a code must not confirm while the code is off: %d %s", r.code, r.body)
	}
	if r := c.post("/v1/auth/step-up", map[string]string{"password": "not-the-password-123"}); r.code != 401 {
		t.Fatalf("wrong password step up: %d %s", r.code, r.body)
	}
	if r := c.post("/v1/auth/step-up", map[string]string{"password": testPassword}); r.code != 200 || r.str("step_up_until") == "" {
		t.Fatalf("password step up: %d %s", r.code, r.body)
	}
	// Four wrong tries so far. A good sign in clears the count, as it would for a real person, so the
	// checks below are not cut short by the five try lockout.
	if r := e.newBrowser().post("/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile)); r.code != 200 || r.str("next") != "done" {
		t.Fatalf("second password only sign in: %d %s", r.code, r.body)
	}

	// Turning it on again needs the password again first (the code is off), then: scan a new authenticator,
	// a wrong code is refused, the right one gives new backup codes.
	if r := c.post("/v1/auth/login-code/setup", nil); r.code != 403 || r.errCode() != "STEP_UP_REQUIRED" {
		t.Fatalf("setup without confirming: %d %s", r.code, r.body)
	}
	if r := c.post("/v1/auth/step-up", map[string]string{"password": testPassword}); r.code != 200 {
		t.Fatalf("password step up before setup: %d %s", r.code, r.body)
	}
	setup := c.post("/v1/auth/login-code/setup", nil)
	if setup.code != 200 || setup.str("secret") == "" || setup.str("qr_png") == "" {
		t.Fatalf("setup: %d %s", setup.code, setup.body)
	}
	if r := c.post("/v1/auth/login-code/on", map[string]string{"code": "000000"}); r.code != 401 {
		t.Fatalf("a wrong first code: %d %s", r.code, r.body)
	}
	old := p.secret
	p.secret = setup.str("secret")
	on := c.post("/v1/auth/login-code/on", map[string]string{"code": e.nextCode(p)})
	if on.code != 200 {
		t.Fatalf("turn on: %d %s", on.code, on.body)
	}
	if n := len(on.json["recovery_codes"].([]any)); n != 10 {
		t.Fatalf("want 10 new backup codes, got %d", n)
	}
	if s := c.get("/v1/auth/session"); user(s)["two_factor"] != true {
		t.Fatalf("the session should show the code on: %s", s.body)
	}
	// A new authenticator ends every other session of the person, and is not a fresh confirmation itself.
	if s := b.get("/v1/auth/session"); s.code != 401 {
		t.Fatalf("the first browser should be signed out by the new authenticator: %d %s", s.code, s.body)
	}
	e.clk.Advance(6 * time.Minute)
	if r := c.post("/v1/auth/login-code/setup", nil); r.code != 403 || r.errCode() != "STEP_UP_REQUIRED" {
		t.Fatalf("replacing the new authenticator needs a fresh code: %d %s", r.code, r.body)
	}

	// Now the code is asked for again, and only the new app's code works.
	d := e.newBrowser()
	if r := d.post("/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile)); r.code != 200 || r.str("next") != "2fa" {
		t.Fatalf("sign in should ask for the code again: %d %s", r.code, r.body)
	}
	e.clk.Advance(30 * time.Second)
	oldCode, err := totp.GenerateCodeCustom(old, e.clk.Now(), totpOpts)
	if err != nil {
		t.Fatal(err)
	}
	if r := d.post("/v1/auth/login/2fa", map[string]string{"code": oldCode}); r.code != 401 {
		t.Fatalf("the old authenticator must stop working: %d %s", r.code, r.body)
	}
	if r := d.post("/v1/auth/login/2fa", map[string]string{"code": e.nextCode(p)}); r.code != 200 {
		t.Fatalf("the new authenticator signs in: %d %s", r.code, r.body)
	}

	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action IN ('auth.login_code_off','auth.login_code_on') AND actor_id = $1::uuid`, p.id) != 2 {
		t.Fatal("turning the code off and on should be audited")
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'auth.signed_in' AND actor_id = $1::uuid AND after->>'method' = 'password only, login code off'`, p.id) != 2 {
		t.Fatal("both password only sign ins should be audited as such")
	}
}

// Someone signed out cannot reach the switch.
func TestLoginCodeSwitchNeedsASession(t *testing.T) {
	e := newEnv(t)
	b := e.newBrowser()
	for _, path := range []string{"/v1/auth/login-code/off", "/v1/auth/login-code/setup", "/v1/auth/login-code/on"} {
		if r := b.post(path, map[string]string{"password": testPassword, "code": "123456"}); r.code != 401 {
			t.Fatalf("%s signed out: %d %s", path, r.code, r.body)
		}
	}
}
