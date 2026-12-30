package analytics

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

func TestDayRange(t *testing.T) {
	now := time.Date(2026, 11, 15, 20, 0, 0, 0, time.UTC) // 1:30 AM on the 16th in IST
	s := &Service{now: func() time.Time { return now }}
	from, to, err := s.dayRange("", "")
	if err != nil || from.Format("2006-01-02 15:04 -0700") != "2026-11-16 00:00 +0530" || to.Sub(from) != 24*time.Hour {
		t.Fatalf("today: %v %v %v", from, to, err)
	}
	from, to, err = s.dayRange("2026-11-01", "2026-11-03")
	if err != nil || to.Sub(from) != 72*time.Hour || from.UTC().Format(time.RFC3339) != "2026-10-31T18:30:00Z" {
		t.Fatalf("range: %v %v %v", from, to, err)
	}
	for _, bad := range [][2]string{{"2026-11-03", "2026-11-01"}, {"nope", ""}, {"2026-13-01", ""}, {"2024-01-01", "2026-11-01"}} {
		if _, _, err := s.dayRange(bad[0], bad[1]); err == nil {
			t.Errorf("%v should be refused", bad)
		}
	}
}

func TestVisitSeconds(t *testing.T) {
	var r visitRow
	r.StartedAt.Time = time.Date(2026, 11, 15, 10, 0, 0, 0, time.UTC)
	r.LastAt.Time = r.StartedAt.Time.Add(80 * time.Second)
	if got := visitOf(r).Seconds; got != 80 {
		t.Fatalf("seconds = %d", got)
	}
	r.LastAt.Time = r.StartedAt.Time.Add(-time.Second)
	if got := visitOf(r).Seconds; got != 0 {
		t.Fatalf("negative seconds = %d", got)
	}
}

func TestFunnelRangeLimit(t *testing.T) {
	now := time.Date(2026, 11, 15, 20, 0, 0, 0, time.UTC)
	s := &Service{now: func() time.Time { return now }}
	_, err := s.Funnel(context.Background(), "2026-05-01", "2026-11-15", "") // 199 days
	var p *httpapi.Problem
	if !errors.As(err, &p) || p.Status != http.StatusBadRequest || p.Fields["to"] != tooLong {
		t.Fatalf("a range over six months should be refused: %v", err)
	}
	// Over a year it still says six months, the screen's own limit, not the year every other list allows.
	if _, err = s.Funnel(context.Background(), "2024-01-01", "2026-11-15", ""); !errors.As(err, &p) || p.Fields["to"] != tooLong {
		t.Fatalf("a range over a year should be refused as over six months: %v", err)
	}
	// 187 days is refused too; 186 days passes the check (it then needs the database, which is not set up here).
	if _, err = s.Funnel(context.Background(), "2026-05-12", "2026-11-14", ""); err == nil || !errors.As(err, &p) {
		t.Fatalf("187 days should be refused: %v", err)
	}
}

func TestListRefusesAnUnknownDeed(t *testing.T) {
	s := &Service{now: time.Now}
	_, err := s.List(context.Background(), Filter{Did: "sang"})
	var p *httpapi.Problem
	if !errors.As(err, &p) || p.Fields["did"] == "" {
		t.Fatalf("an unknown deed should be refused: %v", err)
	}
}

func TestAnUnknownSideIsRefused(t *testing.T) {
	s := &Service{now: time.Now}
	_, list := s.List(context.Background(), Filter{Side: "kids"})
	_, funnel := s.Funnel(context.Background(), "", "", "kids")
	for name, err := range map[string]error{"visits": list, "funnel": funnel} {
		var p *httpapi.Problem
		if !errors.As(err, &p) || p.Fields["side"] != badSide {
			t.Errorf("%s: an unknown side should be refused: %v", name, err)
		}
	}
}

func TestAudienceNamesTheSides(t *testing.T) {
	for key, want := range map[string]string{"men": "Men only", "women": "Women only", "both": "Both sides", "none": "Neither side"} {
		if got := audienceLabel("side", key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}
