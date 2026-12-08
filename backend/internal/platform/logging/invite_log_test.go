package logging

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

const inviteToken = "Zk3vQ9xT2mLpR7wYaB4nC8dEfG1hJ5kN6oP0qS_uVxA"

// The access line must never hold an invite token, whether the route matched
// or not.
func TestAccessLogNeverHoldsInviteTokens(t *testing.T) {
	cases := []struct {
		name, method, path, wantPath string
	}{
		{"matched info route", http.MethodGet, "/v1/auth/invites/" + inviteToken, "/v1/auth/invites/{token}"},
		{"matched accept route", http.MethodPost, "/v1/auth/invites/" + inviteToken + "/accept", "/v1/auth/invites/{token}/accept"},
		{"unmatched route under invites", http.MethodGet, "/v1/auth/invites/" + inviteToken + "/nothing/here", "/v1/auth/invites/[redacted]/nothing/here"},
		{"unmatched with a query", http.MethodGet, "/v1/auth/invites/" + inviteToken + "/x?a=b", "/v1/auth/invites/[redacted]/x"},
		{"unmatched route under a reset link", http.MethodGet, "/v1/auth/password/reset/" + inviteToken + "/x", "/v1/auth/password/reset/[redacted]/x"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			buf := jsonSetup(t)
			r := chi.NewRouter()
			r.Use(Middleware)
			r.Get("/v1/auth/invites/{token}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
			r.Post("/v1/auth/invites/{token}/accept", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
			r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(tt.method, tt.path, nil))

			if strings.Contains(buf.raw(), inviteToken) {
				t.Fatalf("the token reached the log:\n%s", buf.raw())
			}
			lines := buf.lines(t)
			if len(lines) != 1 || lines[0]["path"] != tt.wantPath {
				t.Fatalf("path = %v, want %q (%v)", lines[0]["path"], tt.wantPath, lines)
			}
		})
	}
}

func TestPanicLogNeverHoldsInviteTokens(t *testing.T) {
	buf := jsonSetup(t)
	h := Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/auth/invites/"+inviteToken, nil))
	if strings.Contains(buf.raw(), inviteToken) {
		t.Fatalf("the token reached the panic log:\n%s", buf.raw())
	}
}

func TestScrubRedactsInviteTokensInText(t *testing.T) {
	in := `Get "http://api/v1/auth/invites/` + inviteToken + `/accept": dial tcp: refused`
	out := Scrub(in)
	if strings.Contains(out, inviteToken) || !strings.Contains(out, "/invites/[redacted]/accept") {
		t.Fatalf("got %q", out)
	}
	if out := Scrub(`Get "https://mc/v1/calendar/` + inviteToken + `.ics": refused`); strings.Contains(out, inviteToken) {
		t.Fatalf("calendar link kept: %q", out)
	}
	for _, keep := range []string{"/v1/campaigns/calendar/link", "/v1/auth/invites/{token}", "/v1/auth/invites/short", "GET /v1/team/invites 201"} {
		if Scrub(keep) != keep {
			t.Errorf("changed harmless text %q -> %q", keep, Scrub(keep))
		}
	}
}

func TestSafePath(t *testing.T) {
	for in, want := range map[string]string{
		"/v1/team":                  "/v1/team",
		"/v1/auth/invites/abc":      "/v1/auth/invites/[redacted]",
		"/v1/auth/invites/abc/2fa":  "/v1/auth/invites/[redacted]/2fa",
		"/invite/abc":               "/invite/[redacted]",
		"/v1/team/invites":          "/v1/team/invites",
		"/v1/auth/invites/%2e%2e/x": "/v1/auth/invites/[redacted]/x",
		"/v1/calendar/abc.ics":      "/v1/calendar/[redacted]",
		"/v1/calendar/abc.ics/x":    "/v1/calendar/[redacted]/x",
		"/v1/campaigns/calendar":    "/v1/campaigns/calendar",
	} {
		if got := safePath(in); got != want {
			t.Errorf("safePath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestClientIPIgnoresNonAddresses(t *testing.T) {
	tests := []struct {
		name          string
		edge, cf, xff string
		remote        string
		want          string
	}{
		{"valid edge header wins", "3.3.3.3", "1.1.1.1", "2.2.2.2", "10.0.0.1:5000", "3.3.3.3"},
		{"garbage edge falls to cf", "not-an-ip", "1.1.1.1", "2.2.2.2", "10.0.0.1:5000", "1.1.1.1"},
		{"garbage cf falls to xff", "", "'; DROP TABLE x;--", "2.2.2.2, 9.9.9.9", "10.0.0.1:5000", "2.2.2.2"},
		{"garbage everywhere falls to the socket", "x", "y", "z, 2.2.2.2", "10.0.0.1:5000", "10.0.0.1"},
		{"ipv6 socket", "", "", "", "[2001:db8::1]:443", "2001:db8::1"},
		{"mapped ipv4 is shown as ipv4", "::ffff:1.2.3.4", "", "", "10.0.0.1:5000", "1.2.3.4"},
		{"zone is dropped", "fe80::1%eth0", "", "", "10.0.0.1:5000", "fe80::1"},
		{"spaces are trimmed", "  4.4.4.4 ", "", "", "10.0.0.1:5000", "4.4.4.4"},
		{"a host with a port in the header is not an address", "4.4.4.4:99", "", "", "10.0.0.1:5000", "10.0.0.1"},
		{"nothing valid at all", "x", "y", "z", "not-an-address", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.RemoteAddr = tt.remote
			for k, v := range map[string]string{EdgeClientIPHeader: tt.edge, "CF-Connecting-IP": tt.cf, "X-Forwarded-For": tt.xff} {
				if v != "" {
					r.Header.Set(k, v)
				}
			}
			if got := ClientIP(r); got != tt.want {
				t.Errorf("ClientIP = %q, want %q", got, tt.want)
			}
			if got := ClientKey(r); got == "" || (tt.want != "" && got != tt.want) {
				t.Errorf("ClientKey = %q", got)
			}
		})
	}
}
