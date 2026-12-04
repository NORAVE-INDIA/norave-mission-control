package app_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
)

// fakeRazorpay stands in for Razorpay's settlements API (Phase 10), so tests never read or write the real keys or
// call Razorpay. Tests set its keys, rows, payouts and an answer status; one server serves the whole run.
type fakeRazorpay struct {
	once    sync.Once
	srv     *httptest.Server
	mu      sync.Mutex
	keyID   string
	secret  string
	status  int
	rows    []map[string]any
	payouts []map[string]any
}

var rzpFake = &fakeRazorpay{}

func (f *fakeRazorpay) url() string {
	f.once.Do(func() {
		f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			f.mu.Lock()
			defer f.mu.Unlock()
			if user, pass, _ := r.BasicAuth(); f.status == http.StatusUnauthorized || user != f.keyID || pass != f.secret {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if f.status != 0 {
				w.WriteHeader(f.status)
				return
			}
			items := f.payouts
			if strings.HasSuffix(r.URL.Path, "/recon/combined") {
				items = f.rows
				// Every month asked for gets the same rows: the upsert keeps one of each.
			}
			if r.URL.Query().Get("skip") != "0" {
				items = nil
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"entity": "collection", "items": items})
		}))
	})
	return f.srv.URL
}

func (f *fakeRazorpay) keys(context.Context) (string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.keyID, f.secret, nil
}

// set replaces what the fake Razorpay answers.
func (f *fakeRazorpay) set(keyID, secret string, status int, rows, payouts []map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.keyID, f.secret, f.status, f.rows, f.payouts = keyID, secret, status, rows, payouts
}
