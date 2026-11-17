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
	_, err := s.Funnel(context.Background(), "2026-08-01", "2026-11-15") // 107 days
	var p *httpapi.Problem
	if !errors.As(err, &p) || p.Status != http.StatusBadRequest || p.Fields["to"] != "Choose 90 days or less. The steps are kept for 90 days." {
		t.Fatalf("a range over 90 days should be refused: %v", err)
	}
	// 91 days is refused too; 90 days passes the check (it then needs the database, which is not set up here).
	if _, err = s.Funnel(context.Background(), "2026-08-16", "2026-11-14"); err == nil || !errors.As(err, &p) {
		t.Fatalf("91 days should be refused: %v", err)
	}
}
