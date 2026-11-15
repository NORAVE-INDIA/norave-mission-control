package app_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/app"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// QA accounts (@qa.invalid) work on development and staging, never on production.
// These tests run the same database through routers built for each environment.
// A QA account must work on development and staging and look like a person who
// does not exist on production, while real accounts behave the same on all.

// envBrowser is a browser that talks to a router built for the named
// environment over the same database.
func (e *env) envBrowser(name string) *browser {
	e.t.Helper()
	cfg := e.cfg
	cfg.Env = name
	deps := httpapi.Deps{
		Env: cfg.Env, Version: "test", RateLimitPerMin: 100000, RequestTimeout: 20 * time.Second, DB: e.pg, Started: time.Now(),
	}
	app.Wire(&deps, app.Params{Config: cfg, Pool: e.pg, Pinger: e.pg, Started: time.Now(), Version: "test",
		Turnstile: fakeTurnstile{}, Now: e.clk.Now, TestTurnstileKey: testTurnstile,
		AuthMailer: func(ctx context.Context) (auth.Mailer, error) {
			m, err := e.mailer.mailer(ctx)
			return auth.Mailer{Sender: m.Sender, From: m.From}, err
		}})
	b := e.newBrowser()
	b.h = httpapi.NewRouter(deps)
	return b
}

// qaMember is a QA person who has finished joining on the development run.
func (e *env) qaJoin(role string) *person {
	e.t.Helper()
	email := e.prefix + randHex(5) + "@qa.invalid"
	name := "QA Test " + randHex(2)
	var id string
	err := e.pool.QueryRow(context.Background(),
		`INSERT INTO admin.staff_users (email, full_name, role) VALUES ($1::text, $2::text, $3::text) RETURNING id::text`,
		email, name, role).Scan(&id)
	if err != nil {
		e.t.Fatalf("create QA member: %v", err)
	}
	link, err := e.team.RenewInvite(context.Background(), e.cmdActor(), id)
	if err != nil {
		e.t.Fatalf("invite QA member: %v", err)
	}
	token := strings.TrimPrefix(link.URL, e.baseURL+"/invite/")
	p := &person{id: id, email: email, name: name, role: role, b: e.newBrowser()}
	acc := p.b.post("/v1/auth/invites/"+token+"/accept", map[string]string{"password": testPassword})
	if acc.code != 200 {
		e.t.Fatalf("QA accept on development: %d %s", acc.code, acc.body)
	}
	p.secret = acc.str("secret")
	if r := p.b.post("/v1/auth/invites/"+token+"/2fa", map[string]string{"code": e.codeNow(p)}); r.code != 200 {
		e.t.Fatalf("QA enrolment on development: %d %s", r.code, r.body)
	}
	return p
}

func TestQAInviteIsARealLinkOnDevelopmentAndABadOneProduction(t *testing.T) {
	e := newEnv(t)
	email := e.prefix + randHex(5) + "@qa.invalid"
	var id string
	if err := e.pool.QueryRow(context.Background(),
		`INSERT INTO admin.staff_users (email, full_name, role) VALUES ($1::text, 'QA Test', 'viewer') RETURNING id::text`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	link, err := e.team.RenewInvite(context.Background(), e.cmdActor(), id)
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimPrefix(link.URL, e.baseURL+"/invite/")
	live := e.envBrowser("production")
	unknown := live.get("/v1/auth/invites/not-a-real-token")
	if r := live.get("/v1/auth/invites/" + token); r.code != unknown.code || r.errCode() != unknown.errCode() || r.str("error", "message") != unknown.str("error", "message") {
		t.Fatalf("on production a QA invite must look like a bad link: %d %s", r.code, r.body)
	}
	if r := live.post("/v1/auth/invites/"+token+"/accept", map[string]string{"password": testPassword}); r.code != 404 || r.errCode() != "INVITE_NOT_FOUND" {
		t.Fatalf("on production a QA invite cannot be accepted: %d %s", r.code, r.body)
	}
	if r := live.post("/v1/auth/invites/"+token+"/2fa", map[string]string{"code": "123456"}); r.code != 404 || r.errCode() != "INVITE_NOT_FOUND" {
		t.Fatalf("on production a QA invite cannot finish enrolment: %d %s", r.code, r.body)
	}
	if r := live.post("/v1/auth/invites/"+token+"/skip-code", nil); r.code != 404 || r.errCode() != "INVITE_NOT_FOUND" {
		t.Fatalf("on production a QA invite cannot skip the code: %d %s", r.code, r.body)
	}
	dev := e.newBrowser()
	if r := dev.get("/v1/auth/invites/" + token); r.code != 200 || r.str("email") != email {
		t.Fatalf("development opens a QA invite: %d %s", r.code, r.body)
	}
}

func TestQASignInAndSessionWorkOnDevelopmentAndStagingNotProduction(t *testing.T) {
	e := newEnv(t)
	qa := e.qaJoin(auth.RoleViewer)
	real := e.join(auth.RoleViewer)
	live := func() *browser { return e.envBrowser("production") }

	// Development: the QA account signs in and its session is a session.
	dev := e.signIn(qa)
	if r := dev.get("/v1/auth/session"); r.code != 200 || r.str("user", "email") != qa.email {
		t.Fatalf("QA session on development: %d %s", r.code, r.body)
	}

	// Production: that same cookie is no session at all.
	cookie := dev.cookie(auth.SessionCookie)
	other := live()
	other.cookies[auth.SessionCookie] = cookie
	anon := live().get("/v1/auth/session")
	if r := other.get("/v1/auth/session"); r.code != anon.code || r.errCode() != anon.errCode() {
		t.Fatalf("on production a QA session must be no session: %d %s (a visitor gets %d)", r.code, r.body, anon.code)
	}

	// Production: sign in with the right password answers like an email nobody has.
	ghost := live().post("/v1/auth/login", loginBody(e.ghostEmail(), testPassword, goodTurnstile))
	if ghost.code != 401 {
		t.Fatalf("unknown email: %d %s", ghost.code, ghost.body)
	}
	r := live().post("/v1/auth/login", loginBody(qa.email, testPassword, goodTurnstile))
	if r.code != ghost.code || r.errCode() != ghost.errCode() || r.str("error", "message") != ghost.str("error", "message") {
		t.Fatalf("a QA sign in on production must look like an unknown email: %d %s vs %d %s", r.code, r.body, ghost.code, ghost.body)
	}
	if got := r.header.Get("Set-Cookie"); got != "" {
		t.Fatalf("no challenge cookie may be set for a QA sign in on production: %q", got)
	}
	// It is still audited as a failed sign in, like any unknown email.
	if e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'auth.sign_in_failed' AND actor_label = 'unknown visitor' AND after->>'email' = $1`, auth.MaskEmail(qa.email)) < 1 {
		t.Fatal("a refused QA sign in must still be recorded as a failed sign in")
	}

	// A challenge opened on development cannot be finished elsewhere.
	devB := e.newBrowser()
	if r := devB.post("/v1/auth/login", loginBody(qa.email, testPassword, goodTurnstile)); r.code != 200 {
		t.Fatalf("QA password step on development: %d %s", r.code, r.body)
	}
	stolen := live()
	stolen.cookies[auth.MFACookie] = devB.cookie(auth.MFACookie)
	if r := stolen.post("/v1/auth/login/2fa", map[string]string{"code": e.nextCode(qa)}); r.code != 401 || r.errCode() != "CHALLENGE_EXPIRED" {
		t.Fatalf("a QA challenge must not finish on production: %d %s", r.code, r.body)
	}

	// A real account is the same on both: it signs in on the staging router too.
	b := live()
	if r := b.post("/v1/auth/login", loginBody(real.email, testPassword, goodTurnstile)); r.code != 200 {
		t.Fatalf("a real account must sign in on production: %d %s", r.code, r.body)
	}
	if r := b.post("/v1/auth/login/2fa", map[string]string{"code": e.nextCode(real)}); r.code != 200 {
		t.Fatalf("a real account 2fa on production: %d %s", r.code, r.body)
	}
	if r := b.get("/v1/auth/session"); r.code != 200 || r.str("user", "email") != real.email {
		t.Fatalf("a real session on production: %d %s", r.code, r.body)
	}
	if r := real.b.get("/v1/auth/session"); r.code != 200 {
		t.Fatalf("a real session on development: %d %s", r.code, r.body)
	}
}

func TestQAPasswordResetIsRefusedOnProduction(t *testing.T) {
	e := newEnv(t)
	qa := e.qaJoin(auth.RoleViewer)
	real := e.join(auth.RoleViewer)
	e.mailer.set(true, nil)
	t.Cleanup(func() { e.mailer.set(false, nil) })

	// Development: a QA person can ask for a link and use it.
	before := e.mailer.count()
	devB := e.newBrowser()
	if r := devB.post("/v1/auth/password/forgot", map[string]string{"email": qa.email, "turnstile_token": goodTurnstile}); r.code != 202 {
		t.Fatalf("forgot on development: %d", r.code)
	}
	if !e.waitForEmails(before, 1) {
		t.Fatal("development sends the QA reset link")
	}
	qaToken := resetLink.FindStringSubmatch(e.mailer.sent[len(e.mailer.sent)-1].Text)[1]
	if r := devB.get("/v1/auth/password/reset/" + qaToken); r.code != 200 || r.str("email") != qa.email {
		t.Fatalf("QA reset info on development: %d %s", r.code, r.body)
	}

	// Production: the same link is a bad link, and cannot set a password.
	live := e.envBrowser("production")
	bad := live.get("/v1/auth/password/reset/not-a-real-token")
	if r := live.get("/v1/auth/password/reset/" + qaToken); r.code != bad.code || r.errCode() != bad.errCode() || r.errCode() != "RESET_EXPIRED" {
		t.Fatalf("a QA reset link on production: %d %s", r.code, r.body)
	}
	if r := live.post("/v1/auth/password/reset/"+qaToken, map[string]string{"password": "Another-Strong-Pass-77"}); r.code != 404 || r.errCode() != "RESET_EXPIRED" {
		t.Fatalf("a QA reset link cannot set a password on production: %d %s", r.code, r.body)
	}

	// Production: asking for a QA link answers the same and sends and stores nothing.
	e.exec(`UPDATE admin.password_resets SET created_at = created_at - interval '2 hours' WHERE staff_id = $1::uuid`, qa.id)
	rows := e.queryInt(`SELECT count(*) FROM admin.password_resets WHERE staff_id = $1::uuid`, qa.id)
	count := e.mailer.count()
	if r := live.post("/v1/auth/password/forgot", map[string]string{"email": qa.email, "turnstile_token": goodTurnstile}); r.code != 202 {
		t.Fatalf("forgot on production: %d", r.code)
	}
	if e.waitForEmails(count, 1) {
		t.Fatal("no reset email may go to a QA address on production")
	}
	if got := e.queryInt(`SELECT count(*) FROM admin.password_resets WHERE staff_id = $1::uuid`, qa.id); got != rows {
		t.Fatalf("no reset link may be made for a QA address on production: %d rows became %d", rows, got)
	}

	// A real account is the same on both: the link is made, emailed and works.
	count = e.mailer.count()
	if r := live.post("/v1/auth/password/forgot", map[string]string{"email": real.email, "turnstile_token": goodTurnstile}); r.code != 202 {
		t.Fatalf("real forgot on production: %d", r.code)
	}
	if !e.waitForEmails(count, 1) {
		t.Fatal("a real account still gets its reset link on production")
	}
	realToken := resetLink.FindStringSubmatch(e.mailer.sent[len(e.mailer.sent)-1].Text)[1]
	if r := live.get("/v1/auth/password/reset/" + realToken); r.code != 200 || r.str("email") != real.email {
		t.Fatalf("a real reset link on production: %d %s", r.code, r.body)
	}
}

func TestQAAccountWorksOnStaging(t *testing.T) {
	e := newEnv(t)
	qa := e.qaJoin(auth.RoleOwner)
	b := e.envBrowser("staging")
	if r := b.get("/v1/auth/session"); r.code != 401 {
		t.Fatalf("a visitor on staging: %d", r.code)
	}
	if r := b.post("/v1/auth/login", loginBody(qa.email, testPassword, goodTurnstile)); r.code != 200 {
		t.Fatalf("a QA account must sign in on staging: %d %s", r.code, r.body)
	}
	if r := b.post("/v1/auth/login/2fa", map[string]string{"code": e.nextCode(qa)}); r.code != 200 {
		t.Fatalf("a QA account 2fa on staging: %d %s", r.code, r.body)
	}
	if r := b.get("/v1/auth/session"); r.code != 200 || r.str("user", "email") != qa.email {
		t.Fatalf("a QA session on staging: %d %s", r.code, r.body)
	}
}
