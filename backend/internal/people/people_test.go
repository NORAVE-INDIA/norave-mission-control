package people

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

func TestFormatPhone(t *testing.T) {
	for in, want := range map[string]string{"+919876543210": "+91 98765 43210", "": "", "12345": "12345", "+9198": "+9198"} {
		if got := FormatPhone(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestSourceLabel(t *testing.T) {
	for _, c := range []struct{ source, campaign, want string }{
		{"instagram", "", "Instagram"}, {"IG", "", "Instagram"}, {"", "", "A typed address"}, {"direct", "", "A typed address"},
		{"newsletter", "Diwali", "Diwali"}, {"example.com", "", "example.com"},
		{"ai", "", "AI assistants"}, {"pinterest", "", "Pinterest"}, {"duckduckgo", "", "DuckDuckGo"}, {"other", "", "Another site"},
	} {
		if got := sourceLabel(c.source, c.campaign); got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
}

func TestSlugOf(t *testing.T) {
	for in, want := range map[string]string{"Ranch Hat": "ranch-hat", "  ": "list", "Belt & Wallet!": "belt-wallet"} {
		if got := slugOf(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestListRef(t *testing.T) {
	id := "01a1de53-7c23-7321-9dbe-cc9b8284f22a"
	if listRef("product", id) != nil || listRef("collection", id) != nil {
		t.Error("a product and a collection are lists")
	}
	if listRef(kindBatch, idBatch) != nil {
		t.Error("every new batch is a list")
	}
	for _, c := range [][2]string{{"shoe", id}, {"product", "x"}, {"", ""}, {kindBatch, id}, {"product", idBatch}} {
		var p *httpapi.Problem
		if err := listRef(c[0], c[1]); !errors.As(err, &p) || p.Status != 404 {
			t.Errorf("%v must be a 404", c)
		}
	}
}

func TestDayRange(t *testing.T) {
	now := time.Date(2026, 11, 15, 20, 0, 0, 0, time.UTC) // 1:30 AM on the 16th in IST
	s := &Service{now: func() time.Time { return now }}
	f, to, err := s.dayRange("", "")
	if err != nil || f.Format("2006-01-02") != "2026-11-16" || to.Sub(f) != 24*time.Hour {
		t.Errorf("today in IST: %v %v %v", f, to, err)
	}
	if _, _, err := s.dayRange("2026-11-10", "2026-11-05"); err == nil {
		t.Error("an end before the start must be refused")
	}
	if _, _, err := s.dayRange("2026-01-01", "2026-11-05"); err == nil {
		t.Error("more than 90 days must be refused")
	}
	if _, _, err := s.dayRange("2026-08-17", "2026-11-14"); err != nil {
		t.Errorf("exactly 90 days is fine: %v", err)
	}
	if _, _, err := s.dayRange("nope", ""); err == nil {
		t.Error("a bad day must be refused")
	}
}

func TestStartOfDay(t *testing.T) {
	now := time.Date(2026, 11, 15, 20, 0, 0, 0, time.UTC)
	if got := startOfDay(now, 0).UTC().Format(time.RFC3339); got != "2026-11-15T18:30:00Z" {
		t.Errorf("start of the IST day: %s", got)
	}
	if got := startOfDay(now, 6).UTC().Format(time.RFC3339); got != "2026-11-09T18:30:00Z" {
		t.Errorf("six days back: %s", got)
	}
}

func TestBlockedByOrders(t *testing.T) {
	if !blockedByOrders(fmt.Errorf("delete: %w", &pgconn.PgError{Code: "23503"})) {
		t.Error("a foreign key error means the person has orders")
	}
	if blockedByOrders(&pgconn.PgError{Code: "42501"}) || blockedByOrders(errors.New("x")) || blockedByOrders(nil) {
		t.Error("any other error is not about orders")
	}
}

func TestMaskPhone(t *testing.T) {
	for in, want := range map[string]string{"+919876543210": "+91 98••• ••210", "": "", "12345": "•••", "0123456789": "•••789"} {
		if got := MaskPhone(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestMaskEmail(t *testing.T) {
	for in, want := range map[string]string{"sana@gmail.com": "s•••@gmail.com", "": "", "nope": "•••", "@x.com": "•••", "élan@x.com": "é•••@x.com"} {
		if got := MaskEmail(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestDefaultFrom(t *testing.T) {
	now := time.Date(2026, 11, 15, 10, 0, 0, 0, ist)
	for to, want := range map[string]string{"": "2026-10-17", "2026-09-01": "2026-08-03", "bad": "2026-10-17"} {
		if got := defaultFrom(now, to); got != want {
			t.Errorf("to %q: %q, want %q", to, got, want)
		}
	}
	// The range that comes out must pass the day range check when only to is given.
	s := &Service{now: func() time.Time { return now }}
	if _, _, err := s.dayRange(defaultFrom(now, "2026-09-01"), "2026-09-01"); err != nil {
		t.Errorf("to alone must be a valid range: %v", err)
	}
}

func TestGooglePhoto(t *testing.T) {
	for in, want := range map[string]string{
		"https://lh3.googleusercontent.com/a/x=s96":        "https://lh3.googleusercontent.com/a/x=s96",
		"https://googleusercontent.com/a":                  "https://googleusercontent.com/a",
		"http://lh3.googleusercontent.com/a":               "",
		"https://evil.example/googleusercontent.com":       "",
		"https://lh3.googleusercontent.com.evil.example/a": "",
		"https://user@lh3.googleusercontent.com/a":         "",
		"https://lh3.googleusercontent.com:8443/a":         "",
		"": "",
	} {
		if got := googlePhoto(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

// A photo is asked for by id: anything that is not an id is "not found" before the database is reached (the service
// here has no database, so a query would panic).
func TestPhotoRefusesBadID(t *testing.T) {
	s := &Service{}
	for _, id := range []string{"", "abc", "1 OR 1=1", "00000000-0000-0000-0000-00000000000"} {
		var p *httpapi.Problem
		if _, err := s.Photo(t.Context(), id); !errors.As(err, &p) || p.Status != 404 || p.Code != "PERSON_NOT_FOUND" {
			t.Errorf("Photo(%q) = %v, want 404 PERSON_NOT_FOUND", id, err)
		}
	}
}
