package app_test

import (
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

var resetLink = regexp.MustCompile(`/reset/([A-Za-z0-9_-]+)`)

// waitForEmails waits for the background sender to hand over n more emails than before.
func (e *env) waitForEmails(before, n int) bool {
	e.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if e.mailer.count() >= before+n {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return false
}

func TestForgotPasswordEmailsALinkThatWorksOnce(t *testing.T) {
	e := newEnv(t)
	p := e.join(auth.RoleViewer)
	e.mailer.set(true, nil)
	t.Cleanup(func() { e.mailer.set(false, nil) })
	visitor := e.newBrowser()
	ask := func(email string) *resp {
		return visitor.post("/v1/auth/password/forgot", map[string]string{"email": email, "turnstile_token": goodTurnstile})
	}

	// An address nobody uses gets the same answer and no email.
	before := e.mailer.count()
	if r := ask(e.ghostEmail()); r.code != 202 {
		t.Fatalf("unknown email: %d %s", r.code, r.body)
	}
	if e.waitForEmails(before, 1) {
		t.Fatal("no email may go to an address that is not on the team")
	}

	// A team member gets one email with a link.
	if r := ask(p.email); r.code != 202 {
		t.Fatalf("ask: %d %s", r.code, r.body)
	}
	if !e.waitForEmails(before, 1) {
		t.Fatal("the reset email never went out")
	}
	m := e.mailer.sent[len(e.mailer.sent)-1]
	match := resetLink.FindStringSubmatch(m.Text)
	if m.To != p.email || match == nil || !strings.Contains(m.HTML, "Choose a new password") || !strings.Contains(m.Subject, "Reset your NORAVE Mission Control password") {
		t.Fatalf("reset email: to %s subject %q text %q", m.To, m.Subject, m.Text)
	}
	token := match[1]

	// Asking again straight away is held back, so nobody can flood an inbox.
	count := e.mailer.count()
	if r := ask(p.email); r.code != 202 {
		t.Fatalf("second ask: %d", r.code)
	}
	if e.waitForEmails(count, 1) {
		t.Fatal("a second link within a minute must be held back")
	}

	// The link says whose it is, refuses a weak password, then takes a good one.
	if r := visitor.get("/v1/auth/password/reset/" + token); r.code != 200 || r.str("email") != p.email {
		t.Fatalf("reset info: %d %s", r.code, r.body)
	}
	if r := visitor.post("/v1/auth/password/reset/"+token, map[string]string{"password": "short"}); r.code != 400 || r.errCode() != "VALIDATION" {
		t.Fatalf("weak password: %d %s", r.code, r.body)
	}
	newPassword := "Saddle-Leather-Ridge-42"
	if r := visitor.post("/v1/auth/password/reset/"+token, map[string]string{"password": newPassword}); r.code != 204 {
		t.Fatalf("reset: %d %s", r.code, r.body)
	}

	// Signed out everywhere, the old password is dead, the new one signs in.
	if r := p.b.get("/v1/auth/session"); r.code != 401 {
		t.Fatalf("the old session must end: %d", r.code)
	}
	if r := e.newBrowser().post("/v1/auth/login", loginBody(p.email, testPassword, goodTurnstile)); r.code != 401 {
		t.Fatalf("the old password must stop working: %d %s", r.code, r.body)
	}
	if r := e.newBrowser().post("/v1/auth/login", loginBody(p.email, newPassword, goodTurnstile)); r.code != 200 {
		t.Fatalf("the new password signs in: %d %s", r.code, r.body)
	}

	// The link works once.
	if r := visitor.get("/v1/auth/password/reset/" + token); r.code != 404 || r.errCode() != "RESET_EXPIRED" {
		t.Fatalf("a used link: %d %s", r.code, r.body)
	}
	if r := visitor.post("/v1/auth/password/reset/"+token, map[string]string{"password": "Another-Strong-Pass-77"}); r.code != 404 {
		t.Fatalf("a used link cannot set a password: %d %s", r.code, r.body)
	}
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action IN ('auth.password_reset_asked','auth.password_reset') AND entity_id = $1`, p.id) != 2 {
		t.Fatal("asking and resetting should both be audited")
	}
}

func TestResetLinkExpiresAndAnUnknownOneIsRefused(t *testing.T) {
	e := newEnv(t)
	p := e.join(auth.RoleViewer)
	e.mailer.set(true, nil)
	t.Cleanup(func() { e.mailer.set(false, nil) })
	b := e.newBrowser()
	before := e.mailer.count()
	if r := b.post("/v1/auth/password/forgot", map[string]string{"email": p.email, "turnstile_token": goodTurnstile}); r.code != 202 {
		t.Fatalf("ask: %d", r.code)
	}
	if !e.waitForEmails(before, 1) {
		t.Fatal("no email")
	}
	token := resetLink.FindStringSubmatch(e.mailer.sent[len(e.mailer.sent)-1].Text)[1]
	e.clk.Advance(31 * time.Minute)
	if r := b.get("/v1/auth/password/reset/" + token); r.code != 404 || r.errCode() != "RESET_EXPIRED" {
		t.Fatalf("an expired link: %d %s", r.code, r.body)
	}
	if r := b.get("/v1/auth/password/reset/not-a-real-token"); r.code != 404 {
		t.Fatalf("an unknown link: %d", r.code)
	}
	if r := b.post("/v1/auth/password/forgot", map[string]string{"email": p.email, "turnstile_token": "bad"}); r.code == 202 {
		t.Fatal("a failed security check must be refused")
	}
}

func TestInvitingSomeoneAlreadyThereSaysWhatToDo(t *testing.T) {
	e := newEnv(t)
	owner := e.join(auth.RoleOwner)
	e.stepUp(owner, owner.b)
	email := e.testEmail()
	r := owner.b.post("/v1/team/invites", inviteBody(email, "Test Waiting", "viewer"))
	if r.code != 201 {
		t.Fatalf("invite: %d %s", r.code, r.body)
	}
	id := r.str("member", "id")
	e.ids = append(e.ids, id)
	if r := owner.b.post("/v1/team/invites", inviteBody(email, "Again", "viewer")); r.code != 409 || r.errCode() != "ALREADY_INVITED" || !strings.Contains(r.str("error", "message"), "Test Waiting is already invited") {
		t.Fatalf("inviting an invited person again: %d %s", r.code, r.body)
	}
	if r := owner.b.post("/v1/team/invites", inviteBody(owner.email, "Me", "viewer")); r.code != 409 || r.errCode() != "ALREADY_IN_TEAM" || !strings.Contains(r.str("error", "message"), "has already joined") {
		t.Fatalf("inviting someone who joined: %d %s", r.code, r.body)
	}

	// With email on, a second link within a minute is held back so the first one keeps working.
	e.mailer.set(true, nil)
	t.Cleanup(func() { e.mailer.set(false, nil) })
	if r := owner.b.post("/v1/team/"+id+"/invite", nil); r.code != 200 || r.json["emailed"] != true {
		t.Fatalf("first emailed link: %d %s", r.code, r.body)
	}
	if r := owner.b.post("/v1/team/"+id+"/invite", nil); r.code != 429 || r.errCode() != "INVITE_JUST_SENT" {
		t.Fatalf("a second link within a minute: %d %s", r.code, r.body)
	}

}

func TestParallelForgotRequestsMakeOneLink(t *testing.T) {
	e := newEnv(t)
	p := e.join(auth.RoleViewer)
	e.mailer.set(true, nil)
	t.Cleanup(func() { e.mailer.set(false, nil) })
	before := e.mailer.count()
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			e.newBrowser().post("/v1/auth/password/forgot", map[string]string{"email": p.email, "turnstile_token": goodTurnstile})
		}()
	}
	wg.Wait()
	if n := e.queryInt(`SELECT count(*) FROM admin.password_resets WHERE staff_id = $1`, p.id); n != 1 || e.mailer.count() != before+1 {
		t.Fatalf("four requests at once made %d links and %d emails, want 1 and 1", n, e.mailer.count()-before)
	}
}

func TestForgotAnswersTakeTheSameTime(t *testing.T) {
	e := newEnv(t)
	p := e.join(auth.RoleViewer)
	timed := func(email string) time.Duration {
		start := time.Now()
		if r := e.newBrowser().post("/v1/auth/password/forgot", map[string]string{"email": email, "turnstile_token": goodTurnstile}); r.code != 202 {
			t.Fatalf("ask: %d %s", r.code, r.body)
		}
		return time.Since(start)
	}
	if d := timed(e.ghostEmail()); d < 3*time.Second {
		t.Fatalf("an unknown email answered in %v, before the floor", d)
	}
	if d := timed(p.email); d < 3*time.Second {
		t.Fatalf("a known email answered in %v, before the floor", d)
	}
}

func TestDisablingSomeoneClosesTheirResetLink(t *testing.T) {
	e := newEnv(t)
	owner := e.join(auth.RoleOwner)
	p := e.join(auth.RoleViewer)
	e.mailer.set(true, nil)
	t.Cleanup(func() { e.mailer.set(false, nil) })
	before := e.mailer.count()
	b := e.newBrowser()
	if r := b.post("/v1/auth/password/forgot", map[string]string{"email": p.email, "turnstile_token": goodTurnstile}); r.code != 202 || !e.waitForEmails(before, 1) {
		t.Fatalf("ask: %d", r.code)
	}
	token := resetLink.FindStringSubmatch(e.mailer.sent[len(e.mailer.sent)-1].Text)[1]
	e.stepUp(owner, owner.b)
	if r := owner.b.patch("/v1/team/"+p.id, map[string]string{"status": "disabled"}); r.code != 200 {
		t.Fatalf("disable: %d %s", r.code, r.body)
	}
	if r := b.get("/v1/auth/password/reset/" + token); r.code != 404 {
		t.Fatalf("a disabled person's reset link must close: %d %s", r.code, r.body)
	}
	if e.queryInt(`SELECT count(*) FROM admin.password_resets WHERE staff_id = $1 AND used_at IS NULL`, p.id) != 0 {
		t.Fatal("no reset link may stay open after disabling")
	}
}
