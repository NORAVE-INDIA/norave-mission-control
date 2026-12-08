package campaigns

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
)

func TestFoldKeepsLinesShortAndLettersWhole(t *testing.T) {
	long := "SUMMARY:" + strings.Repeat("NORAVÉ ", 30)
	out := fold(long)
	if !strings.HasSuffix(out, "\r\n") {
		t.Fatalf("line does not end with CRLF: %q", out)
	}
	parts := strings.Split(strings.TrimSuffix(out, "\r\n"), "\r\n")
	if len(parts) < 3 {
		t.Fatalf("want the line folded, got %d parts", len(parts))
	}
	joined := parts[0]
	for i, p := range parts {
		if len(p) > 75 {
			t.Errorf("part %d is %d bytes", i, len(p))
		}
		if !utf8.ValidString(p) {
			t.Errorf("part %d splits a letter: %q", i, p)
		}
		if i > 0 {
			if p[0] != ' ' {
				t.Errorf("part %d does not start with a space", i)
			}
			joined += p[1:]
		}
	}
	if joined != long {
		t.Errorf("unfolded text changed:\n%q\n%q", joined, long)
	}
	if got := fold("SHORT"); got != "SHORT\r\n" {
		t.Errorf("short line = %q", got)
	}
}

func TestICSText(t *testing.T) {
	for in, want := range map[string]string{
		"Diwali, 10% off; now": `Diwali\, 10% off\; now`,
		`back\slash`:           `back\\slash`,
		"two\nlines\r\nthree":  `two\nlines\nthree`,
	} {
		if got := icsText(in); got != want {
			t.Errorf("icsText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestICSCalendarEvents(t *testing.T) {
	stamp := time.Date(2026, 12, 1, 6, 0, 0, 0, time.UTC)
	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
	out := icsCalendar("NORAVÉ campaigns", []icsEvent{
		{UID: "campaign-a@norave", Stamp: stamp, Day: day(5), Last: day(7), Summary: "Winter, boots", Text: "Code winter", URL: "https://mc/campaigns/a"},
		{UID: "email-b@norave", Stamp: stamp, At: time.Date(2026, 12, 6, 10, 30, 0, 0, gst.IST), Minutes: 30, Summary: "Email: Hi", Cancelled: true},
	})
	for _, want := range []string{
		"BEGIN:VCALENDAR\r\n", "X-WR-CALNAME:NORAVÉ campaigns\r\n",
		"DTSTART;VALUE=DATE:20261205\r\n", "DTEND;VALUE=DATE:20261208\r\n", // the last day is included
		"SUMMARY:Winter\\, boots\r\n", "URL:https://mc/campaigns/a\r\n",
		"DTSTART:20261206T050000Z\r\n", "DTEND:20261206T053000Z\r\n", // 10:30 AM IST
		"STATUS:CANCELLED\r\n", "END:VCALENDAR\r\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Count(out, "BEGIN:VEVENT") != 2 || strings.Count(out, "STATUS:CANCELLED") != 1 {
		t.Errorf("wrong events:\n%s", out)
	}
	if strings.Contains(strings.ReplaceAll(out, "\r\n", ""), "\n") {
		t.Errorf("a bare line feed slipped in")
	}
}

func TestMonthStart(t *testing.T) {
	// 31 Dec 2026 at 8:00 PM UTC is already 1 Jan 2027 in IST.
	now := time.Date(2026, 12, 31, 20, 0, 0, 0, time.UTC)
	got, err := monthStart("", now)
	if err != nil || got.Format("2006-01-02") != "2027-01-01" || got.Location() != gst.IST {
		t.Fatalf("this month = %v, %v", got, err)
	}
	if got, err := monthStart("2026-02", now); err != nil || got.Format(time.RFC3339) != "2026-02-01T00:00:00+05:30" {
		t.Fatalf("2026-02 = %v, %v", got, err)
	}
	for _, bad := range []string{"2026-13", "2026-1", "26-01", "2026-01-01", "x", "1800-01"} {
		if _, err := monthStart(bad, now); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
