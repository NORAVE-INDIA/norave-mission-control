package analytics

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

func TestAudienceLabel(t *testing.T) {
	cases := []struct{ by, key, want string }{
		{"source", "instagram", "Instagram"},
		{"source", "direct", "A typed address"},
		{"source", "newsletter", "Newsletter"},
		{"campaign", "", "Not tagged"},
		{"campaign", "reel-ranch-belt", "reel-ranch-belt"},
		{"city", "", "Not known"},
		{"city", "Jaipur", "Jaipur"},
		{"device", "phone", "Phone"},
		{"device", "", "Not known"},
		{"hour", "0", "12 AM"},
		{"hour", "12", "12 PM"},
		{"hour", "19", "7 PM"},
		{"hour", "24", "24"},
		{"weekday", "1", "Monday"},
		{"weekday", "7", "Sunday"},
		{"weekday", "8", "8"},
	}
	for _, c := range cases {
		if got := audienceLabel(c.by, c.key); got != c.want {
			t.Errorf("audienceLabel(%q, %q) = %q, want %q", c.by, c.key, got, c.want)
		}
	}
}

func TestAudienceRows(t *testing.T) {
	names := Names{Products: map[string]string{"ranch-belt": "Ranch Belt"}}
	rows := []dbq.DemandAudienceRow{{Key: "19", Visits: 5, ProductVisits: 3, Joins: 1}, {Key: "8", Visits: 2}}
	tops := []dbq.DemandAudienceTopRow{{Key: "19", Slug: "ranch-belt", Visits: 3}}

	hours := audienceRows("hour", rows, tops, names)
	if len(hours) != 24 || hours[0].Label != "12 AM" || hours[23].Label != "11 PM" {
		t.Fatalf("every hour in order: %+v", hours)
	}
	if h := hours[19]; h.Visits != 5 || h.ProductVisits != 3 || h.Joins != 1 || h.TopProduct == nil || h.TopProduct.Name != "Ranch Belt" {
		t.Fatalf("7 PM: %+v", h)
	}
	if h := hours[3]; h.Visits != 0 || h.TopProduct != nil {
		t.Fatalf("a quiet hour stays zero: %+v", h)
	}
	if days := audienceRows("weekday", nil, nil, names); len(days) != 7 || days[0].Label != "Monday" {
		t.Fatalf("every day in order: %+v", days)
	}

	src := audienceRows("source", []dbq.DemandAudienceRow{{Key: "instagram", Visits: 9}, {Key: "direct", Visits: 4}}, nil, names)
	if len(src) != 2 || src[0].Label != "Instagram" || src[1].Label != "A typed address" {
		t.Fatalf("sources keep the server's order: %+v", src)
	}
	if empty := audienceRows("city", nil, nil, names); empty == nil || len(empty) != 0 {
		t.Fatalf("no visits is an empty list, not null: %#v", empty)
	}
}

func TestAvgSeconds(t *testing.T) {
	cases := []struct {
		ms, visits int64
		want       int
	}{{0, 0, 0}, {5000, 0, 0}, {0, 3, 0}, {90000, 3, 30}, {1999, 1, 1}, {-5, 1, 0}}
	for _, c := range cases {
		if got := avgSeconds(c.ms, c.visits); got != c.want {
			t.Errorf("avgSeconds(%d, %d) = %d, want %d", c.ms, c.visits, got, c.want)
		}
	}
}

func TestDemandRefusals(t *testing.T) {
	now := time.Date(2026, 11, 15, 20, 0, 0, 0, time.UTC)
	s := &Service{now: func() time.Time { return now }}
	var p *httpapi.Problem

	_, err := s.Demand(context.Background(), "2026-05-01", "2026-11-15")
	if !errors.As(err, &p) || p.Status != http.StatusBadRequest || p.Fields["to"] != tooLong {
		t.Fatalf("a range over six months should be refused: %v", err)
	}
	if _, err = s.Demand(context.Background(), "2024-01-01", "2026-11-15"); !errors.As(err, &p) || p.Fields["to"] != tooLong {
		t.Fatalf("a range over a year should be refused as over six months: %v", err)
	}
	if _, err = s.Audience(context.Background(), "2024-01-01", "2026-11-15", "hour"); !errors.As(err, &p) || p.Fields["to"] == "" {
		t.Fatalf("the audience refuses a range over a year: %v", err)
	}
	if _, err = s.Audience(context.Background(), "", "", "postcode"); !errors.As(err, &p) || p.Fields["by"] == "" {
		t.Fatalf("an unknown split should be refused: %v", err)
	}
	if _, err = s.Demand(context.Background(), "nope", ""); !errors.As(err, &p) || p.Fields["from"] == "" {
		t.Fatalf("a bad day should be refused: %v", err)
	}
}

func TestFillMinutes(t *testing.T) {
	start := time.Date(2026, 11, 15, 13, 0, 0, 0, time.UTC)
	got := fillMinutes(start, []dbq.ChartLiveMinutesRow{{At: start.Add(5 * time.Minute), Visits: 3}, {At: start.Add(59 * time.Minute), Visits: 1}})
	if len(got) != 60 || !got[0].At.Equal(start) || got[5].Visits != 3 || got[59].Visits != 1 || got[6].Visits != 0 {
		t.Fatalf("60 minutes with the gaps at zero: %+v", got)
	}
}

func TestFillDays(t *testing.T) {
	from := time.Date(2026, 11, 13, 0, 0, 0, 0, ist)
	got := fillDays(from, from.AddDate(0, 0, 3), []dbq.ChartDaysRow{{Day: "2026-11-14", Visits: 4, ProductVisits: 2, Joins: 1}})
	if len(got) != 3 || got[0].Day != "2026-11-13" || got[0].Visits != 0 || got[1].Visits != 4 || got[1].Joins != 1 || got[2].Day != "2026-11-15" {
		t.Fatalf("every day, quiet days at zero: %+v", got)
	}
}

func TestFillHeat(t *testing.T) {
	h := fillHeat([]dbq.ChartHeatRow{{Weekday: 6, Hour: 19, Visits: 7}, {Weekday: 1, Hour: 0, Visits: 2}, {Weekday: 9, Hour: 3, Visits: 50}})
	if len(h.Cells) != 168 || h.Max != 7 {
		t.Fatalf("168 cells, max 7 (the bad weekday dropped): %d %d", len(h.Cells), h.Max)
	}
	if c := h.Cells[0]; c.Weekday != 1 || c.Hour != 0 || c.Visits != 2 {
		t.Fatalf("Monday 12 AM first: %+v", c)
	}
	if c := h.Cells[5*24+19]; c.Weekday != 6 || c.Hour != 19 || c.Visits != 7 {
		t.Fatalf("Saturday 7 PM: %+v", c)
	}
}

func TestAverageStars(t *testing.T) {
	if got := averageStars(0, 0); got != nil {
		t.Errorf("no reviews = %v, want nil", *got)
	}
	for _, c := range []struct {
		n    int64
		avg  float64
		want float64
	}{{1, 5, 5}, {3, 4.666, 4.7}, {7, 4.4286, 4.4}, {2, 1.05, 1.1}} {
		if got := averageStars(c.n, c.avg); got == nil || *got != c.want {
			t.Errorf("averageStars(%d, %v) = %v, want %v", c.n, c.avg, got, c.want)
		}
	}
}
