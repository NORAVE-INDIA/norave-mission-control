package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

const (
	testBase   = "https://mc.example.com"
	testSecret = "0123456789abcdef0123456789abcdef0123"
)

type fakeSessions struct {
	people map[string]*Principal
	calls  int
}

func (f *fakeSessions) Lookup(_ context.Context, token string) (*Principal, error) {
	f.calls++
	return f.people[token], nil
}

func newChainRouter(t *testing.T, sessions *fakeSessions, now func() time.Time) http.Handler {
	t.Helper()
	chain := NewChain(sessions, testSecret, testBase)
	r := chi.NewRouter()
	ok := func(w http.ResponseWriter, _ *http.Request) {
		httpapi.JSON(w, http.StatusOK, map[string]string{"ok": "yes"})
	}
	r.Group(func(r chi.Router) {
		for _, mw := range chain.Middlewares() {
			r.Use(mw)
		}
		r.Post("/public", ok)
		r.Group(func(r chi.Router) {
			r.Use(RequireAuth)
			r.Get("/me", func(w http.ResponseWriter, r *http.Request) {
				p, _ := FromContext(r.Context())
				httpapi.JSON(w, http.StatusOK, map[string]string{"name": p.FullName})
			})
			r.Post("/change", ok)
			r.With(Require(PermTeamManage)).Post("/team", ok)
			r.With(Require(PermTeamManage), RequireStepUp(now)).Post("/team/role", ok)
		})
	})
	return r
}

func person(role string, stepUp *time.Time) *Principal {
	return &Principal{SessionID: "sess-" + role, StaffID: "id-" + role, FullName: "Test " + role, Role: role, StepUpAt: stepUp}
}

func send(h http.Handler, method, path string, headers map[string]string, cookie string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(""))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: SessionCookie, Value: cookie})
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestRequireAuthAndPermissions(t *testing.T) {
	now := time.Now()
	s := &fakeSessions{people: map[string]*Principal{
		"owner-tok": person("owner", nil), "viewer-tok": person("viewer", nil), "ghost-tok": person("ghost", nil),
	}}
	h := newChainRouter(t, s, func() time.Time { return now })
	csrf := func(role string) map[string]string {
		return map[string]string{"Origin": testBase, CSRFHeader: CSRFToken(testSecret, "sess-"+role)}
	}

	tests := []struct {
		name    string
		method  string
		path    string
		hdr     map[string]string
		cookie  string
		want    int
		wantErr string
	}{
		{"signed out gets 401", "GET", "/me", nil, "", 401, "UNAUTHENTICATED"},
		{"unknown cookie is signed out", "GET", "/me", nil, "nope", 401, "UNAUTHENTICATED"},
		{"valid session passes", "GET", "/me", nil, "viewer-tok", 200, ""},
		{"viewer refused team manage", "POST", "/team", csrf("viewer"), "viewer-tok", 403, "FORBIDDEN"},
		{"owner allowed team manage", "POST", "/team", csrf("owner"), "owner-tok", 200, ""},
		{"unknown role refused everything", "POST", "/team", csrf("ghost"), "ghost-tok", 403, "FORBIDDEN"},
		{"signed out refused team manage", "POST", "/team", map[string]string{"Origin": testBase}, "", 401, "UNAUTHENTICATED"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := send(h, tt.method, tt.path, tt.hdr, tt.cookie)
			if rec.Code != tt.want || (tt.wantErr != "" && !strings.Contains(rec.Body.String(), `"code":"`+tt.wantErr+`"`)) {
				t.Fatalf("got %d %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestOriginAndCSRFChecks(t *testing.T) {
	s := &fakeSessions{people: map[string]*Principal{"tok": person("owner", nil)}}
	h := newChainRouter(t, s, time.Now)
	good := CSRFToken(testSecret, "sess-owner")

	tests := []struct {
		name    string
		method  string
		path    string
		hdr     map[string]string
		cookie  string
		want    int
		wantErr string
	}{
		{"post without origin refused", "POST", "/change", map[string]string{CSRFHeader: good}, "tok", 403, "BAD_ORIGIN"},
		{"post with other origin refused", "POST", "/change", map[string]string{"Origin": "https://evil.example", CSRFHeader: good}, "tok", 403, "BAD_ORIGIN"},
		{"origin with extra path char refused", "POST", "/change", map[string]string{"Origin": testBase + "/", CSRFHeader: good}, "tok", 403, "BAD_ORIGIN"},
		{"missing csrf refused", "POST", "/change", map[string]string{"Origin": testBase}, "tok", 403, "CSRF_FAILED"},
		{"wrong csrf refused", "POST", "/change", map[string]string{"Origin": testBase, CSRFHeader: "bad"}, "tok", 403, "CSRF_FAILED"},
		{"another sessions csrf refused", "POST", "/change", map[string]string{"Origin": testBase, CSRFHeader: CSRFToken(testSecret, "other")}, "tok", 403, "CSRF_FAILED"},
		{"good origin and csrf pass", "POST", "/change", map[string]string{"Origin": testBase, CSRFHeader: good}, "tok", 200, ""},
		{"public post still needs the origin", "POST", "/public", nil, "", 403, "BAD_ORIGIN"},
		{"public post with origin and no session passes", "POST", "/public", map[string]string{"Origin": testBase}, "", 200, ""},
		{"get needs neither origin nor csrf", "GET", "/me", nil, "tok", 200, ""},
		{"DELETE counts as state changing", "DELETE", "/change", map[string]string{"Origin": "https://evil.example"}, "tok", 405, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := send(h, tt.method, tt.path, tt.hdr, tt.cookie)
			if rec.Code != tt.want || (tt.wantErr != "" && !strings.Contains(rec.Body.String(), `"code":"`+tt.wantErr+`"`)) {
				t.Fatalf("got %d %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestStateChangingMethods(t *testing.T) {
	for m, want := range map[string]bool{"GET": false, "HEAD": false, "OPTIONS": false, "POST": true, "PUT": true, "PATCH": true, "DELETE": true} {
		if stateChanging(m) != want {
			t.Errorf("stateChanging(%s) = %v, want %v", m, !want, want)
		}
	}
}

func TestStepUpWindow(t *testing.T) {
	now := time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC)
	fresh := now.Add(-4 * time.Minute)
	stale := now.Add(-6 * time.Minute)
	edge := now.Add(-StepUpWindow)
	for name, tc := range map[string]struct {
		at   *time.Time
		want int
	}{
		"never":        {nil, 403},
		"four minutes": {&fresh, 200},
		"six minutes":  {&stale, 403},
		"exactly five": {&edge, 403},
		"just now":     {&now, 200},
	} {
		t.Run(name, func(t *testing.T) {
			s := &fakeSessions{people: map[string]*Principal{"tok": person("owner", tc.at)}}
			h := newChainRouter(t, s, func() time.Time { return now })
			rec := send(h, "POST", "/team/role", map[string]string{"Origin": testBase, CSRFHeader: CSRFToken(testSecret, "sess-owner")}, "tok")
			if rec.Code != tc.want {
				t.Fatalf("got %d %s", rec.Code, rec.Body.String())
			}
			if tc.want == 403 && !strings.Contains(rec.Body.String(), `"STEP_UP_REQUIRED"`) {
				t.Fatalf("want STEP_UP_REQUIRED, got %s", rec.Body.String())
			}
		})
	}
}

func TestStepUpMessageAsksForWhatConfirmsThePerson(t *testing.T) {
	if got := stepUpMessage(true); got != "Please enter a fresh code from your authenticator app." {
		t.Errorf("login code on: %q", got)
	}
	if got := stepUpMessage(false); got != "Please confirm with your password." {
		t.Errorf("login code off: %q", got)
	}
}

func TestStepUpUntil(t *testing.T) {
	now := time.Now()
	p := &Principal{}
	if p.StepUpUntil(now) != nil {
		t.Fatal("no step up yet")
	}
	at := now.Add(-time.Minute)
	p.StepUpAt = &at
	until := p.StepUpUntil(now)
	if until == nil || !until.Equal(at.Add(StepUpWindow)) {
		t.Fatalf("until = %v", until)
	}
}

func TestSessionMiddlewareIgnoresOversizedCookies(t *testing.T) {
	s := &fakeSessions{people: map[string]*Principal{}}
	h := newChainRouter(t, s, time.Now)
	rec := send(h, "GET", "/me", nil, strings.Repeat("a", 500))
	if rec.Code != 401 || s.calls != 0 {
		t.Fatalf("an oversized cookie must not reach the database: %d, %d lookups", rec.Code, s.calls)
	}
}
