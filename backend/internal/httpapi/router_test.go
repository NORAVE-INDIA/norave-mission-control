package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

type echoBody struct {
	Email string `json:"email" validate:"required,email"`
	Qty   int    `json:"qty" validate:"min=1,max=10"`
}

func newTestRouter(db Pinger, perMin int) http.Handler {
	return NewRouter(Deps{
		Env: "production", Version: "test", CORSOrigins: []string{"https://norave.in"},
		RateLimitPerMin: perMin, RequestTimeout: time.Second, DB: db, Started: time.Now(),
		// These tests are about the HTTP layer, so the guard lets everything through.
		RequireAuth: func(next http.Handler) http.Handler { return next },
		Mount: func(r chi.Router) {
			r.Post("/echo", func(w http.ResponseWriter, r *http.Request) {
				var b echoBody
				if !Decode(w, r, &b) {
					return
				}
				JSON(w, http.StatusOK, b)
			})
			r.Get("/boom", func(http.ResponseWriter, *http.Request) { panic("boom") })
		},
	})
}

func do(h http.Handler, method, path, body string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHealthAndReadiness(t *testing.T) {
	cases := []struct {
		name string
		db   Pinger
		path string
		want int
		body string
	}{
		{"live without db", nil, "/health", 200, `"status":"ok"`},
		{"live answers HEAD", nil, "HEAD /health", 200, ``},
		{"ready without db", nil, "/ready", 503, `"not_configured"`},
		{"ready db down", fakeDB{errors.New("down")}, "/ready", 503, `"unreachable"`},
		{"ready db up", fakeDB{}, "/ready", 200, `"ready"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			method, path := "GET", tc.path
			if m, p, ok := strings.Cut(tc.path, " "); ok {
				method, path = m, p
			}
			rec := do(newTestRouter(tc.db, 100), method, path, "", nil)
			if rec.Code != tc.want || !strings.Contains(rec.Body.String(), tc.body) {
				t.Fatalf("got %d %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestSecurityHeadersAndRequestID(t *testing.T) {
	rec := do(newTestRouter(nil, 100), "GET", "/health", "", nil)
	for k, want := range map[string]string{
		"X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY",
		"Cache-Control": "no-store", "Strict-Transport-Security": "max-age=63072000; includeSubDomains; preload",
	} {
		if got := rec.Header().Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Error("missing X-Request-ID")
	}
}

func TestDecodeValidation(t *testing.T) {
	h := newTestRouter(nil, 100)
	cases := []struct {
		name, body string
		want       int
		code       string
	}{
		{"ok", `{"email":"a@b.in","qty":2}`, 200, ""},
		{"empty", ``, 400, "BODY_REQUIRED"},
		{"bad json", `{"email":`, 400, "BAD_JSON"},
		{"unknown field", `{"email":"a@b.in","qty":2,"admin":true}`, 400, "BAD_JSON"},
		{"trailing data", `{"email":"a@b.in","qty":2}{}`, 400, "BAD_JSON"},
		{"invalid", `{"email":"nope","qty":0}`, 422, "VALIDATION"},
		{"too big", `{"email":"` + strings.Repeat("a", MaxBodyBytes) + `"}`, 413, "BODY_TOO_LARGE"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(h, "POST", "/v1/echo", tc.body, map[string]string{"Content-Type": "application/json"})
			if rec.Code != tc.want || (tc.code != "" && !strings.Contains(rec.Body.String(), `"code":"`+tc.code+`"`)) {
				t.Fatalf("got %d %s", rec.Code, rec.Body.String())
			}
		})
	}
	rec := do(h, "POST", "/v1/echo", `{"email":"nope","qty":0}`, nil)
	if !strings.Contains(rec.Body.String(), `"email":"Enter a valid email address."`) {
		t.Errorf("field messages should use json names: %s", rec.Body.String())
	}
}

func TestNotFoundMethodAndPanicUseEnvelope(t *testing.T) {
	h := newTestRouter(nil, 100)
	if rec := do(h, "GET", "/v1/nothing", "", nil); rec.Code != 404 || !strings.Contains(rec.Body.String(), `"NOT_FOUND"`) {
		t.Errorf("404: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "DELETE", "/health", "", nil); rec.Code != 405 || !strings.Contains(rec.Body.String(), `"METHOD_NOT_ALLOWED"`) {
		t.Errorf("405: %d %s", rec.Code, rec.Body.String())
	}
	rec := do(h, "GET", "/v1/boom", "", nil)
	if rec.Code != 500 || !strings.Contains(rec.Body.String(), `"INTERNAL"`) || strings.Contains(rec.Body.String(), "boom") {
		t.Errorf("panic: %d %s", rec.Code, rec.Body.String())
	}
}

func TestRateLimitAnswers429ButHealthIsExempt(t *testing.T) {
	h := newTestRouter(nil, 2)
	hdr := map[string]string{"CF-Connecting-IP": "9.9.9.9"}
	for range 2 {
		do(h, "GET", "/v1/nothing", "", hdr)
	}
	rec := do(h, "GET", "/v1/nothing", "", hdr)
	if rec.Code != 429 || rec.Header().Get("Retry-After") == "" || !strings.Contains(rec.Body.String(), `"RATE_LIMITED"`) {
		t.Fatalf("want 429 with Retry-After, got %d %v %s", rec.Code, rec.Header(), rec.Body.String())
	}
	if rec := do(h, "GET", "/health", "", hdr); rec.Code != 200 {
		t.Fatalf("health must not be rate limited, got %d", rec.Code)
	}
	if rec := do(h, "GET", "/v1/nothing", "", map[string]string{"CF-Connecting-IP": "8.8.8.8"}); rec.Code == 429 {
		t.Fatal("limit must be per IP")
	}
}

func TestCORSAllowsOnlyConfiguredOrigin(t *testing.T) {
	h := newTestRouter(nil, 100)
	pre := map[string]string{"Origin": "https://norave.in", "Access-Control-Request-Method": "POST"}
	if rec := do(h, "OPTIONS", "/v1/echo", "", pre); rec.Header().Get("Access-Control-Allow-Origin") != "https://norave.in" {
		t.Errorf("allowed origin refused: %v", rec.Header())
	}
	pre["Origin"] = "https://evil.example"
	if rec := do(h, "OPTIONS", "/v1/echo", "", pre); rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("other origin allowed: %v", rec.Header())
	}
}

func TestOriginLockRefusesDirectTraffic(t *testing.T) {
	secret := strings.Repeat("s", 40)
	h := NewRouter(Deps{Env: "staging", RequestTimeout: time.Second, RateLimitPerMin: 100, Started: time.Now(), OriginSecret: secret})
	cases := []struct {
		name string
		hdr  map[string]string
		want int
	}{
		{"no header", nil, http.StatusForbidden},
		{"wrong secret", map[string]string{OriginHeader: "nope"}, http.StatusForbidden},
		{"secret with extra", map[string]string{OriginHeader: secret + "x"}, http.StatusForbidden},
		{"right secret", map[string]string{OriginHeader: secret}, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(h, "GET", "/health", "", tc.hdr)
			if rec.Code != tc.want {
				t.Fatalf("got %d %s", rec.Code, rec.Body.String())
			}
			if tc.want == http.StatusForbidden && !strings.Contains(rec.Body.String(), `"DIRECT_ACCESS_REFUSED"`) {
				t.Fatalf("want envelope, got %s", rec.Body.String())
			}
		})
	}
}

func TestOriginLockOffWhenNoSecret(t *testing.T) {
	if rec := do(newTestRouter(nil, 100), "GET", "/health", "", nil); rec.Code != http.StatusOK {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestV1RoutesNeedASessionUnlessPublic(t *testing.T) {
	var order []string
	mark := func(name string) func(http.Handler) http.Handler {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				order = append(order, name)
				next.ServeHTTP(w, r)
			})
		}
	}
	ok := func(w http.ResponseWriter, _ *http.Request) { JSON(w, http.StatusOK, map[string]string{"ok": "yes"}) }
	build := func(guard func(http.Handler) http.Handler) http.Handler {
		return NewRouter(Deps{
			Env: "production", RequestTimeout: time.Second, RateLimitPerMin: 100, Started: time.Now(),
			V1Chain:     []func(http.Handler) http.Handler{mark("origin"), mark("session"), mark("csrf")},
			RequireAuth: guard,
			MountPublic: func(r chi.Router) { r.Get("/open", ok) },
			Mount:       func(r chi.Router) { r.Get("/closed", ok) },
		})
	}

	t.Run("no guard configured refuses protected routes", func(t *testing.T) {
		rec := do(build(nil), "GET", "/v1/closed", "", nil)
		if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), `"UNAUTHENTICATED"`) {
			t.Fatalf("got %d %s", rec.Code, rec.Body.String())
		}
	})
	t.Run("public route needs no guard", func(t *testing.T) {
		if rec := do(build(nil), "GET", "/v1/open", "", nil); rec.Code != http.StatusOK {
			t.Fatalf("got %d", rec.Code)
		}
	})
	t.Run("guard decides protected routes and the chain runs first, in order", func(t *testing.T) {
		order = nil
		deny := func(http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				Error(w, r, http.StatusUnauthorized, "UNAUTHENTICATED", "Please sign in.", nil)
			})
		}
		if rec := do(build(deny), "GET", "/v1/closed", "", nil); rec.Code != http.StatusUnauthorized {
			t.Fatalf("got %d", rec.Code)
		}
		if got := strings.Join(order, ","); got != "origin,session,csrf" {
			t.Fatalf("chain order = %s", got)
		}
		pass := func(next http.Handler) http.Handler { return next }
		if rec := do(build(pass), "GET", "/v1/closed", "", nil); rec.Code != http.StatusOK {
			t.Fatalf("got %d", rec.Code)
		}
	})
	t.Run("an unknown /v1 path is still a plain 404, not a login redirect", func(t *testing.T) {
		pass := func(next http.Handler) http.Handler { return next }
		if rec := do(build(pass), "GET", "/v1/nothing", "", nil); rec.Code != http.StatusNotFound {
			t.Fatalf("got %d", rec.Code)
		}
	})
}

func TestDecodeStatusUsesTheChosenValidationStatus(t *testing.T) {
	h := NewRouter(Deps{
		Env: "production", RequestTimeout: time.Second, RateLimitPerMin: 100, Started: time.Now(),
		RequireAuth: func(next http.Handler) http.Handler { return next },
		Mount: func(r chi.Router) {
			r.Post("/echo", func(w http.ResponseWriter, r *http.Request) {
				var b echoBody
				if !DecodeStatus(w, r, &b, http.StatusBadRequest) {
					return
				}
				JSON(w, http.StatusOK, b)
			})
		},
	})
	rec := do(h, "POST", "/v1/echo", `{"email":"nope","qty":0}`, nil)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"VALIDATION"`) {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
}

func TestFailWritesProblemsAndHidesOtherErrors(t *testing.T) {
	h := NewRouter(Deps{
		Env: "production", RequestTimeout: time.Second, RateLimitPerMin: 100, Started: time.Now(),
		RequireAuth: func(next http.Handler) http.Handler { return next },
		Mount: func(r chi.Router) {
			r.Get("/problem", func(w http.ResponseWriter, r *http.Request) {
				Fail(w, r, &Problem{Status: 429, Code: "ACCOUNT_LOCKED", Message: "Try later.", RetryAfter: 90 * time.Second})
			})
			r.Get("/other", func(w http.ResponseWriter, r *http.Request) { Fail(w, r, errors.New("secret sql text")) })
		},
	})
	rec := do(h, "GET", "/v1/problem", "", nil)
	if rec.Code != 429 || rec.Header().Get("Retry-After") != "90" || !strings.Contains(rec.Body.String(), `"ACCOUNT_LOCKED"`) {
		t.Fatalf("problem: %d %v %s", rec.Code, rec.Header(), rec.Body.String())
	}
	rec = do(h, "GET", "/v1/other", "", nil)
	if rec.Code != 500 || strings.Contains(rec.Body.String(), "secret sql text") {
		t.Fatalf("other errors must be a plain 500: %d %s", rec.Code, rec.Body.String())
	}
}

func TestRequestTimeoutLongRoutes(t *testing.T) {
	slow := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(300 * time.Millisecond):
			w.WriteHeader(http.StatusOK)
		case <-r.Context().Done():
		}
	})
	isLong := func(r *http.Request) bool { return r.URL.Path == "/long" }
	h := requestTimeout(50*time.Millisecond, 2*time.Second, isLong)(slow)
	for path, want := range map[string]int{"/short": http.StatusGatewayTimeout, "/long": http.StatusOK} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != want {
			t.Errorf("%s: status %d, want %d", path, rec.Code, want)
		}
	}
	// Without a long route everything gets the short deadline.
	plain := requestTimeout(50*time.Millisecond, 0, nil)(slow)
	rec := httptest.NewRecorder()
	plain.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/long", nil))
	if rec.Code != http.StatusGatewayTimeout {
		t.Errorf("no long routes configured: status %d", rec.Code)
	}
}

// A request the browser gave up on is answered 499 and is not reported as a fault; a real failure still is.
func TestCancelledRequestIsNotAFault(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := httptest.NewRequest(http.MethodGet, "/v1/auth/session", nil).WithContext(ctx)
	w := httptest.NewRecorder()
	Internal(w, r, fmt.Errorf("look up session: %w", context.Canceled))
	if w.Code != StatusClientClosed || w.Body.Len() != 0 {
		t.Fatalf("cancelled request: %d %q", w.Code, w.Body.String())
	}

	// The same error while the browser is still waiting is a real fault.
	live := httptest.NewRequest(http.MethodGet, "/v1/auth/session", nil)
	w = httptest.NewRecorder()
	Internal(w, live, fmt.Errorf("look up session: %w", context.Canceled))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("live request: %d", w.Code)
	}
	w = httptest.NewRecorder()
	Internal(w, live, errors.New("database is down"))
	if w.Code != http.StatusInternalServerError || !strings.Contains(w.Body.String(), "INTERNAL") {
		t.Fatalf("real failure: %d %s", w.Code, w.Body.String())
	}
}
