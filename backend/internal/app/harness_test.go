package app_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/amazon"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/app"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/config"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/integrations"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/team"
)

// These tests run the real router, wiring and database. They only run with
// NORAVE_DB_TESTS=1, against the Neon dev branch. Every run picks a random run
// prefix and creates only test-<run>-<random>@example.invalid people, from
// addresses inside its own run network, and cleanup removes only the rows of
// that run, so two runs at once never touch each other.

const (
	goodTurnstile = "turnstile-ok"
	badTurnstile  = "turnstile-bad"
	downTurnstile = "turnstile-down"
	// testTurnstile is the integration the tests save Turnstile keys under, so they never write the real ones.
	testTurnstile = "test_turnstile"
	// testRazorpay is the Razorpay copy the payments switch tests save keys and move the switch under.
	testRazorpay = "test_razorpay"
	testPassword = "Correct-Horse-Battery-9"
)

// fakeTurnstile stands in for Cloudflare.
type fakeTurnstile struct{}

func (fakeTurnstile) Verify(_ context.Context, token, _ string) (bool, error) {
	switch token {
	case goodTurnstile:
		return true, nil
	case downTurnstile:
		return false, context.DeadlineExceeded
	}
	return false, nil
}

// clock is a controllable time source, so TOTP steps, idle time and expiry can
// be moved without waiting.
type clock struct {
	mu     sync.Mutex
	offset time.Duration
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().Add(c.offset)
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	c.offset += d
	c.mu.Unlock()
}

// env is the shared test environment.
type env struct {
	t       *testing.T
	h       http.Handler
	cfg     config.Config
	clk     *clock
	pool    auth.DB
	pg      *pgxpool.Pool
	mig     *pgx.Conn
	team    *team.Service
	store   media.Store
	r2Seen  *[]string // R2 tests: objects to check are gone at the end
	media   *media.Service
	baseURL string
	ids     []string
	fake    *fakeStore         // the store the signed calls go to
	amz     *fakeAmazonLister  // the Amazon the "Check now" path reads
	disp    *outbox.Dispatcher // sends the rows the tests queue, like the tick job
	mailer  *fakeMailer        // where invoice emails go

	run    string // random per run, 8 hex characters
	prefix string // test-<run>-, the start of every email this run creates
	net    string // the run's own address network, fd00:xxxx:xxxx::/48
	nextIP atomic.Uint32

	reqMu      sync.Mutex
	requestIDs []string // every request this run sent, to find the audit rows they wrote
}

func needDB(t *testing.T) {
	t.Helper()
	if os.Getenv("NORAVE_DB_TESTS") != "1" {
		// .env may set it for local runs, so load it before deciding.
		_ = godotenv.Load("../../.env")
		if os.Getenv("NORAVE_DB_TESTS") != "1" {
			t.Skip("set NORAVE_DB_TESTS=1 to run the database tests (they use the dev branch)")
		}
	}
}

func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// newEnv builds the real router on the dev database and registers cleanup.
// Media storage is an in memory fake, so most tests never touch R2.
func newEnv(t *testing.T) *env {
	t.Helper()
	return newEnvWith(t, newMemStore())
}

// newEnvWith is newEnv with a chosen media store (the real R2 client for the
// gated R2 tests).
func newEnvWith(t *testing.T, store media.Store) *env {
	t.Helper()
	needDB(t)
	_ = godotenv.Load("../../.env")
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		t.Fatalf("settings: %v", err)
	}
	cfg.DevSkip2FA = false        // tests always run the real two step sign in, whatever the local .env says
	cfg.LooseSignInLimits = false // and the production sign in limits
	if cfg.DevGroqKey == "" {
		cfg.DevGroqKey = "test-groq-key" // the fake Groq (groqFake) takes any key
	}
	if !cfg.IsDev() || os.Getenv("APP_ENV") != config.EnvDevelopment {
		t.Fatal("database tests only run with APP_ENV=development against the dev branch")
	}
	pool, err := db.Open(cfg.DatabaseURL, "norave-mc-test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	ctx := context.Background()
	var role string
	if err := pool.QueryRow(ctx, "SELECT current_user::text").Scan(&role); err != nil || role != "mc_api" {
		t.Fatalf("DATABASE_URL must connect as mc_api, got %q (%v)", role, err)
	}
	mig, err := pgx.Connect(ctx, os.Getenv("MIGRATION_DATABASE_URL"))
	if err != nil {
		t.Fatalf("connect as migrator: %v", err)
	}
	t.Cleanup(func() { _ = mig.Close(context.Background()) })

	clk := &clock{}
	deps := httpapi.Deps{
		Env: cfg.Env, Version: "test", CORSOrigins: cfg.CORSOrigins, RateLimitPerMin: 100000,
		RequestTimeout: 20 * time.Second, DB: pool, Started: time.Now(),
	}
	ms := media.NewService(pool, store, mediaSettings(cfg, store), clk.Now)
	amz := &fakeAmazonLister{}
	fm := &fakeMailer{}
	fake := newFakeStore(t)
	client, err := outbox.NewClient(fake.srv.URL, []outbox.Key{{ID: "k1", Key: []byte(testHMACKey)}}, nil, clk.Now)
	if err != nil {
		t.Fatal(err)
	}
	app.Wire(&deps, app.Params{Config: cfg, Pool: pool, Pinger: pool, Started: time.Now(), Version: "test", Turnstile: fakeTurnstile{}, Now: clk.Now, Media: ms, Store: client, MediaBaseURL: mediaSettings(cfg, store).PublicBaseURL,
		TestTurnstileKey: testTurnstile, TestRazorpayKey: testRazorpay, Testers: map[string]integrations.Tester{testTurnstile: fakeTester{}},
		InvoiceMailer: fm.mailer, PayoutsBaseURL: rzpFake.url(), PayoutsKeys: rzpFake.keys, BillReader: billFake, GroqURL: groqFake.url(),
		AuthMailer: func(ctx context.Context) (auth.Mailer, error) {
			m, err := fm.mailer(ctx)
			return auth.Mailer{Sender: m.Sender, From: m.From}, err
		},
		TeamMailer: func(ctx context.Context) (team.Mailer, error) {
			m, err := fm.mailer(ctx)
			return team.Mailer{Sender: m.Sender, From: m.From}, err
		},
		Shiprocket: srFake.client,
		MCPFetch:   mcpClientFiles, MCPUpload: uploadClient(store), AmazonLister: func(amazon.Credentials) amazon.Lister { return amz },
		AmazonCreds: func(context.Context) (amazon.Credentials, error) {
			return amazon.Credentials{ClientID: "test", ClientSecret: "test", RefreshToken: "test", SellerID: "test"}, nil
		}})
	run := randHex(4)
	e := &env{
		store: store, media: ms, fake: fake, amz: amz, mailer: fm, disp: outbox.NewDispatcher(pool, client),
		t: t, h: httpapi.NewRouter(deps), cfg: cfg, clk: clk, pool: pool, pg: pool, mig: mig,
		team: team.NewService(pool, cfg.PublicBaseURL, false, clk.Now), baseURL: cfg.PublicBaseURL,
		run: run, prefix: "test-" + run + "-", net: "fd00:" + run[:4] + ":" + run[4:] + "::",
	}
	t.Cleanup(e.cleanup)
	e.mediaCleanup() // registered after, so it runs first and can still read the rows
	return e
}

// testEmail is a new unique email of this run.
func (e *env) testEmail() string { return e.prefix + randHex(5) + "@example.invalid" }

// ghostEmail is an email nobody has. It starts with another letter than
// testEmail, so its masked form in the audit log differs from a test person's.
func (e *env) ghostEmail() string { return "ghost-" + randHex(5) + "@example.invalid" }

// cmdActor is the command line actor of this run's tests. Its label carries
// the run prefix so cleanup finds its audit rows.
func (e *env) cmdActor() team.Actor {
	return team.Actor{Name: "command line (" + e.prefix + ")", System: true}
}

// cleanup removes every person this run created and what hangs off them.
// Audit rows are removed through the migrator, which owns the append only
// table: the run's people, the run's command line label, and failed sign ins
// from addresses inside the run's own network (those have no person).
func (e *env) cleanup() {
	ctx := context.Background()
	e.catalogCleanup()
	rows, err := e.mig.Query(ctx, `SELECT id::text FROM admin.staff_users WHERE email LIKE $1`, e.prefix+"%.invalid")
	if err != nil {
		e.t.Errorf("cleanup: list test people: %v", err)
		return
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	steps := []string{
		`DELETE FROM admin.audit_log WHERE actor_id = ANY($1::uuid[]) OR entity_id = ANY($1::text[])
		   OR ip <<= ($2::text || '/48')::inet OR actor_label = ('command line (' || $3::text || ')')
		   OR request_id = ANY($4::text[])`,
		`DELETE FROM catalog.product_looks WHERE asset_id IN (SELECT id FROM catalog.media_assets WHERE uploaded_by = ANY($1::uuid[]))`,
		`DELETE FROM catalog.media_usages WHERE asset_id IN (SELECT id FROM catalog.media_assets WHERE uploaded_by = ANY($1::uuid[]))`,
		`DELETE FROM catalog.media_assets WHERE uploaded_by = ANY($1::uuid[])`,
		`DELETE FROM vault.items WHERE created_by = ANY($1::uuid[]) OR updated_by = ANY($1::uuid[])`,
		`DELETE FROM vault.integration_tests WHERE tested_by = ANY($1::uuid[])`,
		`DELETE FROM vault.store_secrets WHERE updated_by = ANY($1::uuid[])`,
		`DELETE FROM admin.recovery_codes WHERE staff_id = ANY($1::uuid[])`,
		`DELETE FROM admin.mfa_challenges WHERE staff_id = ANY($1::uuid[])`,
		`DELETE FROM admin.sessions WHERE staff_id = ANY($1::uuid[])`,
		`DELETE FROM admin.invites WHERE staff_id = ANY($1::uuid[])`,
		`DELETE FROM admin.staff_users WHERE id = ANY($1::uuid[])`,
		`DELETE FROM admin.mcp_clients WHERE client_id LIKE 'https://claude.ai/oauth/test-%' AND cardinality($1::uuid[]) >= 0`,
	}
	for _, s := range steps {
		args := []any{ids}
		if strings.Contains(s, "$2") {
			e.reqMu.Lock()
			args = append(args, e.net, e.prefix, append([]string{}, e.requestIDs...))
			e.reqMu.Unlock()
		}
		if _, err := e.mig.Exec(ctx, s, args...); err != nil {
			e.t.Errorf("cleanup failed (%s): %v", strings.Fields(s)[2], err)
		}
	}
}

// exec runs SQL as the migrator, for moving timestamps and reading state.
func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.mig.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("sql failed: %v\n%s", err, sql)
	}
}

func (e *env) queryInt(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.mig.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatalf("query failed: %v\n%s", err, sql)
	}
	return n
}

// resp is one answer.
type resp struct {
	code   int
	body   []byte
	header http.Header
	json   map[string]any
}

// errCode is the error envelope's code, or "".
func (r *resp) errCode() string {
	if m, ok := r.json["error"].(map[string]any); ok {
		s, _ := m["code"].(string)
		return s
	}
	return ""
}

func (r *resp) str(path ...string) string {
	var cur any = r.json
	for _, p := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur = m[p]
	}
	s, _ := cur.(string)
	return s
}

// browser is one person's browser: cookies, the CSRF token it learned and an address.
type browser struct {
	e       *env
	mu      sync.Mutex // calls from several goroutines share the cookie jar
	cookies map[string]string
	csrf    string
	ip      string
	h       http.Handler // set to talk to another router, nil means the env's
}

// newBrowser returns a browser with its own address inside the run's network.
func (e *env) newBrowser() *browser {
	return &browser{e: e, cookies: map[string]string{}, ip: fmt.Sprintf("%s%x", e.net, e.nextIP.Add(1))}
}

// call sends a request the way the website does: same origin, cookies, CSRF header.
func (b *browser) call(method, path string, body any, mods ...func(*http.Request)) *resp {
	b.e.t.Helper()
	var rdr *bytes.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rdr = bytes.NewReader(raw)
	} else {
		rdr = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rdr)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Norave-Client-IP", b.ip)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 Chrome/126.0 Safari/537.36")
	if method != http.MethodGet && method != http.MethodHead {
		req.Header.Set("Origin", b.e.baseURL)
	}
	b.mu.Lock()
	csrf := b.csrf
	b.mu.Unlock()
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	b.mu.Lock()
	for k, v := range b.cookies {
		req.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	b.mu.Unlock()
	for _, m := range mods {
		m(req)
	}
	rec := httptest.NewRecorder()
	h := b.h
	if h == nil {
		h = b.e.h
	}
	h.ServeHTTP(rec, req)

	b.mu.Lock()
	defer b.mu.Unlock()
	for _, c := range rec.Result().Cookies() {
		if c.MaxAge < 0 || c.Value == "" {
			delete(b.cookies, c.Name)
		} else {
			b.cookies[c.Name] = c.Value
		}
	}
	if id := rec.Header().Get("X-Request-ID"); id != "" {
		b.e.reqMu.Lock()
		b.e.requestIDs = append(b.e.requestIDs, id)
		b.e.reqMu.Unlock()
	}
	out := &resp{code: rec.Code, body: rec.Body.Bytes(), header: rec.Header()}
	_ = json.Unmarshal(out.body, &out.json)
	if tok := out.str("csrf_token"); tok != "" {
		b.csrf = tok
	} else if tok := out.str("session", "csrf_token"); tok != "" {
		b.csrf = tok
	}
	return out
}

func (b *browser) get(path string) *resp { b.e.t.Helper(); return b.call("GET", path, nil) }
func (b *browser) post(path string, body any) *resp {
	b.e.t.Helper()
	return b.call("POST", path, body)
}
func (b *browser) patch(path string, body any) *resp {
	b.e.t.Helper()
	return b.call("PATCH", path, body)
}
func (b *browser) del(path string) *resp         { b.e.t.Helper(); return b.call("DELETE", path, nil) }
func noHeader(name string) func(*http.Request)   { return func(r *http.Request) { r.Header.Del(name) } }
func withHeader(k, v string) func(*http.Request) { return func(r *http.Request) { r.Header.Set(k, v) } }
func (b *browser) cookie(name string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.cookies[name]
}

// person is a test team member who has finished joining.
type person struct {
	id, email, name, role string
	secret                string
	recovery              []string
	b                     *browser
}

var totpOpts = totp.ValidateOpts{Period: 30, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1}

// nextCode advances the clock one TOTP step and returns the code for it, so
// every call gives a code newer than any used before.
func (e *env) nextCode(p *person) string {
	e.clk.Advance(30 * time.Second)
	return e.codeNow(p)
}

func (e *env) codeNow(p *person) string {
	c, err := totp.GenerateCodeCustom(p.secret, e.clk.Now(), totpOpts)
	if err != nil {
		e.t.Fatal(err)
	}
	return c
}

// addMember inserts an invited test member and returns their id and invite token.
func (e *env) addMember(role string) (id, email, name, token string) {
	e.t.Helper()
	email = e.testEmail()
	name = "Test Person " + randHex(2)
	err := e.pool.QueryRow(context.Background(),
		`INSERT INTO admin.staff_users (email, full_name, role) VALUES ($1::text, $2::text, $3::text) RETURNING id::text`,
		email, name, role).Scan(&id)
	if err != nil {
		e.t.Fatalf("create test member: %v", err)
	}
	e.ids = append(e.ids, id)
	link, err := e.team.RenewInvite(context.Background(), e.cmdActor(), id)
	if err != nil {
		e.t.Fatalf("invite test member: %v", err)
	}
	return id, email, name, strings.TrimPrefix(link.URL, e.baseURL+"/invite/")
}

// join takes a test member through the real invite pages: open the link,
// choose a password, scan the secret, enter the first code, save the recovery
// codes. The returned person's browser is signed in.
func (e *env) join(role string) *person {
	e.t.Helper()
	id, email, name, token := e.addMember(role)
	p := &person{id: id, email: email, name: name, role: role, b: e.newBrowser()}

	if r := p.b.get("/v1/auth/invites/" + token); r.code != 200 || r.str("email") != email || r.str("full_name") != name {
		e.t.Fatalf("invite info: %d %s", r.code, r.body)
	}
	acc := p.b.post("/v1/auth/invites/"+token+"/accept", map[string]string{"password": testPassword})
	if acc.code != 200 || acc.str("secret") == "" {
		e.t.Fatalf("accept invite: %d %s", acc.code, acc.body)
	}
	p.secret = acc.str("secret")
	fin := p.b.post("/v1/auth/invites/"+token+"/2fa", map[string]string{"code": e.codeNow(p)})
	if fin.code != 200 {
		e.t.Fatalf("finish enrolment: %d %s", fin.code, fin.body)
	}
	for _, c := range fin.json["recovery_codes"].([]any) {
		p.recovery = append(p.recovery, c.(string))
	}
	return p
}

// signIn runs the two sign in steps in a fresh browser and returns it.
func (e *env) signIn(p *person) *browser {
	e.t.Helper()
	b := e.newBrowser()
	if r := b.post("/v1/auth/login", map[string]string{"email": p.email, "password": testPassword, "turnstile_token": goodTurnstile}); r.code != 200 {
		e.t.Fatalf("login: %d %s", r.code, r.body)
	}
	if r := b.post("/v1/auth/login/2fa", map[string]string{"code": e.nextCode(p)}); r.code != 200 {
		e.t.Fatalf("2fa: %d %s", r.code, r.body)
	}
	return b
}

// stepUp opens the five minute window for p's browser.
func (e *env) stepUp(p *person, b *browser) {
	e.t.Helper()
	if r := b.post("/v1/auth/step-up", map[string]string{"code": e.nextCode(p)}); r.code != 200 {
		e.t.Fatalf("step up: %d %s", r.code, r.body)
	}
}
