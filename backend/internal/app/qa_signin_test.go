package app_test

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// The local QA sign in for browser checks: only from this computer, only with a fresh link signed with the run's own
// secret (cmd/qa-link), only for a QA account, a safe next page, and nothing at all where QA accounts are not allowed
// (staging and production).
func TestQASignInForBrowserChecks(t *testing.T) {
	e := newEnv(t)
	if e.queryInt(`SELECT count(*) FROM admin.staff_users WHERE email = 'qa-owner@qa.invalid' AND status = 'active'`) != 1 {
		t.Skip("the QA accounts are not on the dev database; make them with cmd/qa-accounts")
	}
	local := func(r *http.Request) { r.RemoteAddr = "127.0.0.1:50000" }
	link := func(role, next string, exp time.Time, secret string) string {
		n := exp.Unix()
		q := url.Values{"as": {role}, "next": {next}, "exp": {strconv.FormatInt(n, 10)}, "sig": {auth.QALinkSignature(secret, role, n)}}
		return "/v1/auth/qa-sign-in?" + q.Encode()
	}
	now, secret := e.clk.Now(), e.cfg.SessionSecret

	b := e.newBrowser()
	r := b.call("GET", link("owner", "/orders", now.Add(time.Minute), secret), nil, local)
	if r.code != http.StatusSeeOther || r.header.Get("Location") != e.baseURL+"/orders" {
		t.Fatalf("typed here: %d %s", r.code, r.header.Get("Location"))
	}
	if s := b.get("/v1/auth/session"); s.code != 200 || s.str("user", "email") != "qa-owner@qa.invalid" {
		t.Errorf("the browser is signed in as the QA owner: %d %s", s.code, s.body)
	}
	if r := e.newBrowser().call("GET", link("viewer", "//evil.example", now.Add(time.Minute), secret), nil, local); r.code != http.StatusSeeOther || r.header.Get("Location") != e.baseURL+"/" {
		t.Errorf("next never leaves Mission Control: %s", r.header.Get("Location"))
	}

	for name, path := range map[string]string{
		"no signature":        "/v1/auth/qa-sign-in?as=owner",
		"another secret":      link("owner", "/", now.Add(time.Minute), "not-this-runs-secret"),
		"expired":             link("owner", "/", now.Add(-time.Second), secret),
		"set too far ahead":   link("owner", "/", now.Add(time.Hour), secret),
		"role changed in URL": strings.Replace(link("owner", "/", now.Add(time.Minute), secret), "as=owner", "as=admin", 1),
		"role with no QA":     link("superuser", "/", now.Add(time.Minute), secret),
	} {
		if r := e.newBrowser().call("GET", path, nil, local); r.code != http.StatusNotFound {
			t.Errorf("%s: %d", name, r.code)
		}
	}
	if r := e.newBrowser().call("GET", link("owner", "/", now.Add(time.Minute), secret), nil, func(r *http.Request) { r.RemoteAddr = "203.0.113.9:50000" }); r.code != http.StatusNotFound {
		t.Errorf("from another computer: %d", r.code)
	}

	// Where QA accounts are not allowed (staging, production) the service refuses whatever it is asked.
	off := auth.NewService(e.pg, auth.Settings{AllowQA: false}, nil, nil)
	if _, err := off.QASignIn(context.Background(), auth.RoleOwner, auth.Client{}); !errors.Is(err, auth.ErrQASignInOff) {
		t.Errorf("QA sign in where QA is not allowed: %v", err)
	}
}
