package googlesearch

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const email = "reader@example.iam.gserviceaccount.com"

// testKey is a key file made on the spot, never a real one.
func testKey(t *testing.T) string {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	file, _ := json.Marshal(map[string]string{"type": "service_account", "client_email": email, "token_uri": "https://elsewhere.example/token",
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))})
	return string(file)
}

func fake(t *testing.T, token int, answer func(w http.ResponseWriter, ask map[string]any)) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			if token != http.StatusOK {
				w.WriteHeader(token)
				_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
				return
			}
			parts := strings.Split(r.FormValue("assertion"), ".")
			claims, err := base64.RawURLEncoding.DecodeString(parts[1])
			if err != nil || len(parts) != 3 || !strings.Contains(string(claims), email) || !strings.Contains(string(claims), "webmasters.readonly") {
				t.Errorf("claims %s", claims)
			}
			_, _ = w.Write([]byte(`{"access_token":"pass"}`))
			return
		}
		if r.Header.Get("Authorization") != "Bearer pass" || !strings.Contains(r.URL.EscapedPath(), "sc-domain:norave.in/searchAnalytics/query") {
			t.Errorf("asked %s", r.URL.EscapedPath())
		}
		var ask map[string]any
		_ = json.NewDecoder(r.Body).Decode(&ask)
		answer(w, ask)
	}))
	t.Cleanup(srv.Close)
	key, err := ParseKey(testKey(t))
	if err != nil {
		t.Fatal(err)
	}
	return &Client{Key: key, TokenURL: srv.URL + "/token", BaseURL: srv.URL}
}

func TestQuery(t *testing.T) {
	c := fake(t, 200, func(w http.ResponseWriter, ask map[string]any) {
		if ask["dataState"] != "final" || ask["scope"] != nil {
			t.Errorf("ask %v", ask)
		}
		_, _ = w.Write([]byte(`{"rows":[{"keys":["2026-12-20"],"clicks":2,"impressions":40,"position":3.5},{"keys":[],"clicks":9}]}`))
	})
	rows, err := c.Query(context.Background(), "2026-12-01", "2026-12-20", "", "date")
	if err != nil || len(rows) != 1 || rows[0].Shown != 40 || rows[0].Place != 3.5 {
		t.Fatalf("rows %+v %v", rows, err)
	}
	quiet := fake(t, 200, func(w http.ResponseWriter, _ map[string]any) {
		_, _ = w.Write([]byte(`{"responseAggregationType":"byProperty"}`))
	})
	if rows, err := quiet.Query(context.Background(), "2026-12-01", "2026-12-20", "", "date"); err != nil || len(rows) != 0 {
		t.Fatalf("no rows is an answer: %v %v", rows, err)
	}
}

func TestProblems(t *testing.T) {
	for name, c := range map[string]struct {
		token, status int
		body          string
		want          error
		settled       bool
	}{
		"key refused": {token: 400, want: ErrRefused, settled: true},
		"google down": {token: 503, want: ErrUnreachable},
		"api off":     {token: 200, status: 403, body: `{"error":{"errors":[{"reason":"accessNotConfigured"}]}}`, want: ErrNotOn, settled: true},
		"not a user":  {token: 200, status: 403, body: `{"error":{"errors":[{"reason":"forbidden"}]}}`, want: ErrNoAccess, settled: true},
		"slow down":   {token: 200, status: 429, want: ErrQuota},
		"day's share": {token: 200, status: 403, body: `{"error":{"errors":[{"reason":"quotaExceeded"}]}}`, want: ErrQuota},
		"odd answer":  {token: 200, status: 200, body: `<html>`, want: ErrUnreachable},
	} {
		t.Run(name, func(t *testing.T) {
			cl := fake(t, c.token, func(w http.ResponseWriter, _ map[string]any) {
				w.WriteHeader(c.status)
				_, _ = w.Write([]byte(c.body))
			})
			_, err := cl.Query(context.Background(), "2026-12-01", "2026-12-02", "", "date")
			if !errors.Is(err, c.want) || Settled(err) != c.settled {
				t.Fatalf("got %v", err)
			}
			words, ok := Explain(err, email)
			if !ok || words == "" || len([]rune(words)) > 400 || strings.Contains(words, "PRIVATE") {
				t.Errorf("words %q", words)
			}
		})
	}
	if words, _ := Explain(ErrNoAccess, email); !strings.Contains(words, email) {
		t.Error("the missing step names the account to add")
	}
	if _, ok := Explain(errors.New("db"), email); ok {
		t.Error("our own trouble is not Google's")
	}
}

func TestParseKeyNeverRepeatsIt(t *testing.T) {
	good := testKey(t)
	for _, bad := range []string{"", "secret-text", `{"type":"service_account","client_email":"a@b","private_key":"secret-text"}`, strings.Replace(good, "service_account", "authorized_user", 1), good[:len(good)/2]} {
		_, err := ParseKey(bad)
		if !errors.Is(err, ErrBadKey) || strings.Contains(err.Error(), "secret-text") {
			t.Errorf("ParseKey: %v", err)
		}
	}
}

func TestDue(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	ago := func(h int) *time.Time { t := now.Add(-time.Duration(h) * time.Hour); return &t }
	old := now.Add(-1000 * time.Hour)
	for name, c := range map[string]struct {
		ok, try *time.Time
		changed time.Time
		want    bool
	}{
		"never read":              {want: true, changed: old},
		"read this morning":       {ok: ago(5), try: ago(5), changed: old},
		"read yesterday":          {ok: ago(21), try: ago(21), changed: old, want: true},
		"failed just now":         {try: ago(1), changed: old},
		"failed a while ago":      {ok: ago(30), try: ago(3), changed: old, want: true},
		"a new key after failing": {try: ago(1), changed: now.Add(-time.Minute), want: true},
	} {
		if got := due(now, c.ok, c.try, c.changed); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestSpan(t *testing.T) {
	// 3 AM UTC on the 24th is still the 23rd for Google.
	now := time.Date(2026, 12, 24, 3, 0, 0, 0, time.UTC)
	from, to, settled, err := span(now, "")
	if err != nil || from != "2026-08-25" || to != "2026-12-22" || settled != "2026-12-20" {
		t.Errorf("first read %s %s %s %v", from, to, settled, err)
	}
	if from, _, _, _ := span(now, "2026-12-19"); from != "2026-12-13" {
		t.Errorf("seven days again, got %s", from)
	}
}

func TestPagesAndRows(t *testing.T) {
	for in, want := range map[string]string{
		"https://norave.in/":                "/",
		"https://www.norave.in":             "/",
		"https://norave.in/products/a/?x=1": "/products/a",
		"https://help.norave.in/sizes":      "help.norave.in/sizes",
	} {
		if got := pageKey(in); got != want {
			t.Errorf("pageKey(%q) = %q", in, got)
		}
	}
	got := rowsOf("page", []Row{
		{Keys: []string{"2026-12-20", "https://norave.in/"}, Clicks: 1, Shown: 10, Place: 2},
		{Keys: []string{"2026-12-20", "https://www.norave.in/"}, Clicks: 1, Shown: 30, Place: 6},
		{Keys: []string{"2026-12-21", "https://norave.in/"}, Shown: 5, Place: 1},
	}, pageKey)
	if len(got.Keys) != 2 || got.Clicks[0] != 2 || got.Shown[0] != 40 || got.Places[0] != 5 || got.Places[1] != 1 {
		t.Errorf("folded %+v", got)
	}
	long := rowsOf("search", []Row{{Keys: []string{"2026-12-20", strings.Repeat("ਪ", 900) + "\x00"}}, {Keys: []string{"2026-12-20", " "}}}, strings.TrimSpace)
	if len(long.Keys) != 1 || len([]rune(long.Keys[0])) != keyRunes {
		t.Errorf("odd searches %d", len(long.Keys))
	}
}
