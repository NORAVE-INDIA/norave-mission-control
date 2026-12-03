package aiwrite

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

func call(t *testing.T, w Writer, role, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := chi.NewRouter()
	f := func(context.Context, string) (Facts, error) { return hat, nil }
	Routes(r, w, f, f)
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req = req.WithContext(auth.WithPrincipal(req.Context(), &auth.Principal{StaffID: "s-" + role, Role: role}))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestRoutes(t *testing.T) {
	good := Draft{Title: "Ranch Felt Cowboy Hat", Description: "Wool felt, shaped by hand."}
	srv, _ := fakeGroq(t, http.StatusOK, good)
	ready := writer(srv.URL, "k")
	if rec := call(t, ready, "viewer", http.MethodPost, "/products/p/seo-draft", `{"action":"write"}`); rec.Code != http.StatusForbidden {
		t.Errorf("a viewer may not draft: %d", rec.Code)
	}
	if rec := call(t, ready, "editor", http.MethodPost, "/products/p/seo-draft", `{"action":"shout"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("an unknown action is refused: %d", rec.Code)
	}
	rec := call(t, ready, "editor", http.MethodPost, "/products/p/seo-draft", `{"action":"write"}`)
	var d Draft
	_ = json.Unmarshal(rec.Body.Bytes(), &d)
	if rec.Code != http.StatusOK || d.Title != good.Title {
		t.Errorf("an editor drafts: %d %s", rec.Code, rec.Body.String())
	}
	if rec := call(t, ready, "editor", http.MethodPost, "/collections/c/seo-draft", `{"action":"write"}`); rec.Code != http.StatusOK {
		t.Errorf("an editor drafts a collection: %d", rec.Code)
	}
	if !IsLongRoute(httptest.NewRequest(http.MethodPost, "/v1/products/p/seo-draft", nil)) || !IsLongRoute(httptest.NewRequest(http.MethodPost, "/v1/collections/c/seo-draft", nil)) || IsLongRoute(httptest.NewRequest(http.MethodGet, "/v1/ai", nil)) {
		t.Error("only the draft route gets the long deadline")
	}
	off := writer(srv.URL, "")
	if rec := call(t, off, "owner", http.MethodGet, "/ai", ""); !strings.Contains(rec.Body.String(), `"ready":false`) {
		t.Errorf("no key says not ready: %s", rec.Body.String())
	}
	if rec := call(t, off, "owner", http.MethodPost, "/products/p/seo-draft", `{"action":"write"}`); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "The AI button needs the Groq key") {
		t.Errorf("no key: %d %s", rec.Code, rec.Body.String())
	}
}
