package logging

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
)

func TestPrettyRequestLineUsesRoutePatternAndHidesQuery(t *testing.T) {
	buf := prettySetup(t, false)
	r := chi.NewRouter()
	r.Use(Middleware)
	r.Get("/v1/products/{slug}", func(w http.ResponseWriter, r *http.Request) {
		AddField(r.Context(), "user_name", "Aman")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":"NOT_FOUND","message":"Product not found"}}`))
	})
	req := httptest.NewRequest(http.MethodGet, "/v1/products/brown-belt?token=SECRET", nil)
	req.Header.Set("X-Request-ID", "req-abcdef123")
	r.ServeHTTP(httptest.NewRecorder(), req)

	out := buf.raw()
	for _, want := range []string{"WARN", "MC", "⚠️", "GET /v1/products/{slug} → 404 Not Found", "👤 Aman", "🔖 req-abcdef123", " PM ", " AM "} {
		if want == " PM " || want == " AM " {
			continue // checked below, one of them must appear
		}
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if !strings.Contains(out, " AM ") && !strings.Contains(out, " PM ") {
		t.Errorf("time is not 12 hour with AM or PM:\n%s", out)
	}
	if strings.Contains(out, "SECRET") || strings.Contains(out, "\x1b[") {
		t.Errorf("leaked query or colour codes:\n%s", out)
	}
}

func TestPrettyErrorMessageComesFromEnvelope(t *testing.T) {
	buf := prettySetup(t, false)
	h := Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"error":{"code":"OUT_OF_STOCK","message":"Only 2 left"}}`))
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/cart", nil))
	if out := buf.raw(); !strings.Contains(out, "└ Only 2 left") {
		t.Errorf("error sentence missing:\n%s", out)
	}
}

func TestPrettyServiceBadgeColourOnlyWhenEnabled(t *testing.T) {
	buf := prettySetup(t, true)
	slog.Info("hello")
	if !strings.Contains(buf.raw(), "\x1b[1;35mMC   \x1b[0m") {
		t.Fatalf("expected coloured MC badge: %q", buf.raw())
	}
}

func TestPrettyLifecycleAndJobLines(t *testing.T) {
	buf := prettySetup(t, false)
	ctx := context.Background()
	slog.InfoContext(ctx, "server started", "name", "Mission Control API", "addr", "http://localhost:8200", "env", "development")
	slog.InfoContext(ctx, "database ready", "database", "norave_dev", "duration_ms", 12)
	slog.WarnContext(ctx, "database unreachable", "error", "connection refused")
	slog.InfoContext(ctx, "server stopping")
	slog.InfoContext(ctx, "server stopped", "duration_ms", 1200)
	Job("expire_reservations", func(context.Context) {})
	slog.WarnContext(ctx, "outbound request", "service", "api.razorpay.com", "method", "POST",
		"path", "/v1/orders", "status", 500, "duration_ms", 80)
	slog.WarnContext(ctx, "db query failed", "sql", "SELECT 1", "error", errors.New("relation missing"), "duration_ms", 3)
	Job("explode", func(context.Context) { panic("nil map") })

	out := buf.raw()
	for _, want := range []string{
		"🚀 Mission Control API is ready on http://localhost:8200  ·  development",
		"🗄️  Database connected  ·  norave_dev  ·  12ms",
		"🔌 Database not reachable yet: connection refused",
		"🛑 Shutting down, finishing open requests first",
		"👋 Stopped cleanly after 1.2s",
		"Job expire_reservations done in",
		"🌐 Razorpay  ·  POST /v1/orders → 500 Internal Server Error",
		"Database query failed: relation missing", "└ SQL: SELECT 1",
		"💥 Job explode crashed: nil map",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "run_id=") {
		t.Errorf("internal fields shown:\n%s", out)
	}
}

func TestHumanDuration(t *testing.T) {
	for in, want := range map[string]string{"34": "34ms", "1234": "1.2s", "125000": "2m 5s", "x": "x"} {
		if got := humanDuration(in); got != want {
			t.Errorf("%s: got %s want %s", in, got, want)
		}
	}
}

func TestPrettyNoForgedLinesOrTerminalCodes(t *testing.T) {
	buf := prettySetup(t, false)
	h := Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("bad\nJan 01 00:00:00 AM  INFO   ✅ forged line\x1b[2J"))
	}))
	req := httptest.NewRequest(http.MethodGet, "/v1/x", nil)
	req.URL.Path = "/v1/x\r\nJan 01 FAKE\x1b]0;pwned\x07"
	h.ServeHTTP(httptest.NewRecorder(), req)

	out := buf.raw()
	if strings.ContainsAny(out, "\x1b\r\x07") {
		t.Fatalf("control characters reached the output: %q", out)
	}
	month := time.Now().Format("Jan")
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if !strings.HasPrefix(l, month) && !strings.HasPrefix(strings.TrimSpace(l), "└") {
			t.Errorf("forged or broken line %q in:\n%s", l, out)
		}
	}
}

func TestPanicIsRecoveredWithEnvelopeAndStack(t *testing.T) {
	buf := prettySetup(t, false)
	h := Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/boom", nil))
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), `"code":"INTERNAL"`) {
		t.Fatalf("want 500 envelope, got %d %s", rec.Code, rec.Body.String())
	}
	out := buf.raw()
	if strings.Contains(out, "internal/platform/logging/middleware.go") {
		t.Errorf("middleware frames shown:\n%s", out)
	}
	if !strings.Contains(out, "💥") || !strings.Contains(out, "boom") {
		t.Errorf("panic line missing:\n%s", out)
	}
}

func TestHealthChecksAreQuiet(t *testing.T) {
	buf := &syncBuf{}
	InitWriter(buf, Options{Service: "MC", Level: slog.LevelInfo, Pretty: true})
	t.Cleanup(func() { InitWriter(&syncBuf{}, Options{Level: slog.LevelInfo, JSON: true}) })
	h := Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if out := buf.raw(); out != "" {
		t.Errorf("health check logged at info: %q", out)
	}
}
