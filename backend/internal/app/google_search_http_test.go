package app_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/googlesearch"
)

// TestGoogleSearchHTTP reads a pretend Google twice into the tables, then checks what every role is shown.
func TestGoogleSearchHTTP(t *testing.T) {
	e := newEnv(t)
	if e.queryInt(`SELECT (SELECT count(*) FROM ops.google_search_days) + (SELECT count(*) FROM ops.google_search_sync WHERE last_try_at IS NOT NULL)`) != 0 {
		t.Skip("this database holds real Google numbers, the test would replace them")
	}
	t.Cleanup(func() {
		e.exec(`DELETE FROM ops.google_search_days`)
		e.exec(`DELETE FROM ops.google_search_rows`)
		e.exec(`UPDATE ops.google_search_sync SET through = NULL, last_ok_at = NULL, last_try_at = NULL, last_problem = ''`)
	})
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	key, _ := json.Marshal(map[string]string{"type": "service_account", "client_email": "reader@example.iam.gserviceaccount.com",
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))})

	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	refused := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			_, _ = w.Write([]byte(`{"access_token":"pass"}`))
			return
		}
		var ask struct {
			Dimensions []string `json:"dimensions"`
			Scope      string   `json:"scope"`
		}
		_ = json.NewDecoder(r.Body).Decode(&ask)
		switch what := strings.Join(ask.Dimensions, ","); {
		case refused:
			w.WriteHeader(http.StatusForbidden)
		case ask.Scope != "":
			_, _ = w.Write([]byte(`{"rows":[{"keys":["2026-12-20"],"clicks":0,"impressions":4,"position":1}]}`))
		case what == "date":
			_, _ = w.Write([]byte(`{"rows":[{"keys":["2026-12-18"],"clicks":1,"impressions":10,"position":2},{"keys":["2026-12-20"],"clicks":3,"impressions":30,"position":6}]}`))
		case what == "date,query":
			_, _ = w.Write([]byte(`{"rows":[{"keys":["2026-12-20","norave hats"],"clicks":2,"impressions":12,"position":1},{"keys":["2026-12-20","cowboy hat"],"clicks":0,"impressions":8,"position":9}]}`))
		default:
			_, _ = w.Write([]byte(`{"rows":[{"keys":["2026-12-20","https://norave.in/"],"clicks":3,"impressions":30,"position":6},{"keys":["2026-12-20","https://help.norave.in/returns"],"clicks":0,"impressions":2,"position":8}]}`))
		}
	}))
	defer srv.Close()
	s := googlesearch.NewService(e.pool, func() time.Time { return now })
	s.TokenURL, s.BaseURL = srv.URL+"/token", srv.URL
	saved := googlesearch.Saved{ChangedAt: now.Add(-time.Hour), Open: func(context.Context) (string, error) { return string(key), nil }}
	sync := func() string {
		t.Helper()
		problem, err := s.Sync(context.Background(), saved)
		if err != nil {
			t.Fatalf("sync: %v", err)
		}
		return problem
	}
	if p := sync(); p != "" {
		t.Fatalf("first read: %s", p)
	}
	now = now.Add(21 * time.Hour) // the next day's read brings the same days again
	if p := sync(); p != "" {
		t.Fatalf("second read: %s", p)
	}
	if n := e.queryInt(`SELECT count(*) FROM ops.google_search_rows`); n != 4 {
		t.Fatalf("reading twice keeps each row once, got %d", n)
	}

	const path = "/v1/analytics/google-search?from=2026-12-17&to=2026-12-24"
	for _, role := range []string{auth.RoleOwner, auth.RoleAdmin, auth.RoleEditor, auth.RoleOperations, auth.RoleFinance, auth.RoleViewer} {
		r := e.join(role).b.get(path)
		if r.code != 200 {
			t.Fatalf("%s: %d %s", role, r.code, r.body)
		}
		// 40 shown: 12 by name, 8 by need, 20 Google keeps private. Place is weighted: (2*10 + 6*30) / 40.
		for field, want := range map[string]any{"clicks": 4.0, "shown": 40.0, "place": 5.0, "by_name": 12.0, "by_need": 8.0, "private": 20.0, "since": "2026-12-18", "through": "2026-12-22", "problem": ""} {
			if r.json[field] != want {
				t.Errorf("%s %s = %v, want %v", role, field, r.json[field], want)
			}
		}
		days := r.json["days"].([]any)
		if len(days) != 5 { // the 18th, the first day Google sent, to the 22nd; the 23rd and 24th are not counted yet
			t.Fatalf("%s days: %d", role, len(days))
		}
		if d := days[2].(map[string]any); d["day"] != "2026-12-20" || d["ai_shown"] != 4.0 {
			t.Errorf("%s the 20th: %v", role, d)
		}
		if p := r.json["pages"].([]any)[0].(map[string]any); p["name"] != "The home page" || p["key"] != "/" {
			t.Errorf("%s page: %v", role, p)
		}
		if p := r.json["pages"].([]any)[1].(map[string]any); p["name"] != "help.norave.in/returns" {
			t.Errorf("%s page elsewhere: %v", role, p)
		}
	}
	if r := e.newBrowser().get(path); r.code != 401 {
		t.Errorf("signed out: %d", r.code)
	}

	// Access taken away: the numbers stay, and the screen says which step is missing.
	refused, now = true, now.Add(21*time.Hour)
	if p := sync(); !strings.Contains(p, "restricted user") {
		t.Errorf("problem %q", p)
	}
	r := e.join(auth.RoleViewer).b.get(path)
	if r.json["clicks"] != 4.0 || !strings.Contains(r.json["problem"].(string), "reader@example") {
		t.Errorf("after a refusal: %v %v", r.json["clicks"], r.json["problem"])
	}
}

// TestGoogleSearchKeyIsChecked refuses a pasted value that is not a key file, before anything is saved.
func TestGoogleSearchKeyIsChecked(t *testing.T) {
	e := newEnv(t)
	owner := e.join(auth.RoleOwner)
	e.stepUp(owner, owner.b)
	r := owner.b.call("PUT", "/v1/integrations/google_search", map[string]any{"fields": map[string]string{"service_account_key": "{\n \"type\": \"authorized_user\"\n}"}})
	if r.code != 400 || !strings.Contains(string(r.body), "not a service account key") {
		t.Errorf("wrong file: %d %s", r.code, r.body)
	}
}
