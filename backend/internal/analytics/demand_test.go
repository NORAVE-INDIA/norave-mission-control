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

	_, err := s.Demand(context.Background(), "2026-08-01", "2026-11-15")
	if !errors.As(err, &p) || p.Status != http.StatusBadRequest || p.Fields["to"] != "Choose 90 days or less. The steps are kept for 90 days." {
		t.Fatalf("a range over 90 days should be refused: %v", err)
	}
	if _, err = s.Audience(context.Background(), "2026-08-01", "2026-11-15", "hour"); !errors.As(err, &p) || p.Fields["to"] == "" {
		t.Fatalf("the audience refuses a range over 90 days too: %v", err)
	}
	if _, err = s.Audience(context.Background(), "", "", "postcode"); !errors.As(err, &p) || p.Fields["by"] == "" {
		t.Fatalf("an unknown split should be refused: %v", err)
	}
	if _, err = s.Demand(context.Background(), "nope", ""); !errors.As(err, &p) || p.Fields["from"] == "" {
		t.Fatalf("a bad day should be refused: %v", err)
	}
}
