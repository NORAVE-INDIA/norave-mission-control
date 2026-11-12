package logging

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestJSONHasServiceRequestIDAndNoSecrets(t *testing.T) {
	buf := jsonSetup(t)
	h := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slog.InfoContext(r.Context(), "calling", "url", "postgres://u:hunter2@db/x")
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/v1/site", nil)
	req.Header.Set("X-Request-ID", "req-12345678")
	h.ServeHTTP(httptest.NewRecorder(), req)

	lines := buf.lines(t)
	if len(lines) != 2 {
		t.Fatalf("want 2 lines, got %d: %v", len(lines), lines)
	}
	for _, l := range lines {
		if l["service"] != "mc" || l["request_id"] != "req-12345678" {
			t.Errorf("missing service or request id: %v", l)
		}
	}
	if lines[0]["url"] != "postgres://u:[redacted]@db/x" {
		t.Errorf("secret not scrubbed: %v", lines[0]["url"])
	}
	if lines[1]["msg"] != "request" || lines[1]["status"] != float64(200) {
		t.Errorf("bad access line: %v", lines[1])
	}
}

func TestClientIPPrefersCloudflareHeader(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "10.0.0.1:5000"
	r.Header.Set("X-Forwarded-For", "2.2.2.2, 10.0.0.1")
	if got := ClientIP(r); got != "2.2.2.2" {
		t.Errorf("xff: got %s", got)
	}
	r.Header.Set("CF-Connecting-IP", "1.1.1.1")
	if got := ClientIP(r); got != "1.1.1.1" {
		t.Errorf("cf: got %s", got)
	}
	r.Header.Set(EdgeClientIPHeader, "3.3.3.3")
	if got := ClientIP(r); got != "3.3.3.3" {
		t.Errorf("edge: got %s", got)
	}
}
