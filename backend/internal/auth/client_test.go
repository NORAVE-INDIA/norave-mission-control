package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

// Whatever a client sends, what is stored from it must be safe for an inet
// and a text column, so a failed sign in can always be counted and audited.
func TestClientFromSanitisesWhatItStores(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/v1/auth/login", nil)
	r.RemoteAddr = "192.0.2.7:4000"
	r.Header.Set("X-Forwarded-For", "garbage")
	r.Header.Set("CF-Connecting-IP", "also garbage, 1.2.3.4")
	r.Header.Set("User-Agent", "Mozilla/5.0 \xff\xfe broken \x01 agent")
	c := ClientFrom(r)
	if c.IP != "192.0.2.7" {
		t.Errorf("IP = %q, want the socket address", c.IP)
	}
	if !utf8.ValidString(c.UserAgent) || strings.ContainsAny(c.UserAgent, "\x00\x01") {
		t.Errorf("user agent not cleaned: %q", c.UserAgent)
	}

	r.RemoteAddr = "not-an-address"
	if c := ClientFrom(r); c.IP != "" {
		t.Errorf("no valid address must give an empty IP (stored as NULL), got %q", c.IP)
	}
}

func TestCleanUserAgentCutsOnACharacterBoundary(t *testing.T) {
	ua := strings.Repeat("é", maxUserAgentLen) // two bytes each, so the cut falls mid character
	got := cleanUserAgent(ua)
	if !utf8.ValidString(got) || len(got) > maxUserAgentLen {
		t.Fatalf("len %d valid %v", len(got), utf8.ValidString(got))
	}
}
