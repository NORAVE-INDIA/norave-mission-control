package app_test

import (
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

func TestChangingYourPasswordKeepsThisDeviceAndSignsOutTheRest(t *testing.T) {
	e := newEnv(t)
	p := e.join(auth.RoleViewer)
	phone := e.signIn(p) // a second device that must be signed out
	change := func(current, next string) *resp {
		return p.b.post("/v1/auth/password/change", map[string]string{"current_password": current, "new_password": next})
	}
	newPassword := "Brass-Buckle-Canyon-58"

	// Signed out, nobody can change a password.
	if r := e.newBrowser().post("/v1/auth/password/change", map[string]string{"current_password": testPassword, "new_password": newPassword}); r.code != 401 {
		t.Fatalf("signed out: %d %s", r.code, r.body)
	}
	// A wrong current password is refused and counts as a failed try.
	if r := change("not-my-password-at-all", newPassword); r.code != 401 || r.errCode() != "INVALID_PASSWORD" {
		t.Fatalf("wrong current password: %d %s", r.code, r.body)
	}
	if e.queryInt(`SELECT failed_logins FROM admin.staff_users WHERE id = $1`, p.id) != 1 {
		t.Fatal("a wrong current password must count toward the lockout")
	}
	// A weak new one and the same one again are refused before anything changes.
	if r := change(testPassword, "short"); r.code != 400 || r.errCode() != "VALIDATION" {
		t.Fatalf("weak password: %d %s", r.code, r.body)
	}
	if r := change(testPassword, testPassword); r.code != 400 || r.errCode() != "VALIDATION" {
		t.Fatalf("same password: %d %s", r.code, r.body)
	}
	if r := phone.get("/v1/auth/session"); r.code != 200 {
		t.Fatalf("refused changes must not sign anyone out: %d", r.code)
	}

	// The real change keeps this device, ends the other one and swaps the password.
	r := change(testPassword, newPassword)
	if r.code != 200 || !strings.Contains(string(r.body), `"sessions_ended":1`) {
		t.Fatalf("change: %d %s", r.code, r.body)
	}
	if r := p.b.get("/v1/auth/session"); r.code != 200 {
		t.Fatalf("this device stays signed in: %d", r.code)
	}
	if r := phone.get("/v1/auth/session"); r.code != 401 {
		t.Fatalf("the other device must be signed out: %d", r.code)
	}
	if e.queryInt(`SELECT failed_logins FROM admin.staff_users WHERE id = $1`, p.id) != 0 {
		t.Fatal("a good change clears the failed tries")
	}
	if r := e.newBrowser().post("/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile)); r.code != 401 {
		t.Fatalf("the old password must stop working: %d %s", r.code, r.body)
	}
	if r := e.newBrowser().post("/v1/auth/login", loginBody(p.email, newPassword, goodTurnstile)); r.code != 200 {
		t.Fatalf("the new password signs in: %d %s", r.code, r.body)
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'auth.password_changed' AND entity_id = $1`, p.id) != 1 {
		t.Fatal("the change should be audited once")
	}
}

func TestChangingYourPasswordEndsAHalfFinishedSignIn(t *testing.T) {
	e := newEnv(t)
	p := e.join(auth.RoleViewer)
	// Someone who knows the old password gets past the first step and waits at the code step.
	intruder := e.newBrowser()
	if r := intruder.post("/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile)); r.code != 200 {
		t.Fatalf("first step: %d %s", r.code, r.body)
	}
	if r := p.b.post("/v1/auth/password/change", map[string]string{"current_password": testPassword, "new_password": "Brass-Buckle-Canyon-58"}); r.code != 200 {
		t.Fatalf("change: %d %s", r.code, r.body)
	}
	if r := intruder.post("/v1/auth/login/2fa", map[string]string{"code": e.nextCode(p)}); r.code == 200 {
		t.Fatal("a sign in started with the old password must not finish after the change")
	}
}
