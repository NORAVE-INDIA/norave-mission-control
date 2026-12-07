package costs

import (
	"testing"
	"time"
)

func TestClean(t *testing.T) {
	// 11:30 PM UTC on 5 Dec is already 6 Dec in IST.
	now := time.Date(2026, 12, 5, 23, 30, 0, 0, time.UTC)
	a, b := "0193a4b2-0000-7000-8000-000000000001", "0193a4b2-0000-7000-8000-000000000002"
	for _, tc := range []struct {
		name string
		in   Input
		bad  string // the field refused, or "" for none
		day  string
	}{
		{"today in IST when empty", Input{VariantIDs: []string{b, a, b}, CostPaise: 85000}, "", "2026-12-06"},
		{"an earlier day", Input{VariantIDs: []string{a}, CostPaise: 1, StartsOn: "2026-11-01"}, "", "2026-11-01"},
		{"tomorrow in IST", Input{VariantIDs: []string{a}, CostPaise: 85000, StartsOn: "2026-12-07"}, "starts_on", ""},
		{"not a day", Input{VariantIDs: []string{a}, CostPaise: 85000, StartsOn: "06-12-2026"}, "starts_on", ""},
		{"no sizes", Input{CostPaise: 85000}, "variant_ids", ""},
		{"a bad size", Input{VariantIDs: []string{"x"}, CostPaise: 85000}, "variant_ids", ""},
		{"zero", Input{VariantIDs: []string{a}}, "cost_paise", ""},
		{"too much", Input{VariantIDs: []string{a}, CostPaise: MaxCostPaise + 1}, "cost_paise", ""},
		{"a bad vendor", Input{VariantIDs: []string{a}, CostPaise: 85000, VendorID: "nope"}, "vendor_id", ""},
		{"a long note", Input{VariantIDs: []string{a}, CostPaise: 85000, Note: string(make([]rune, 201))}, "note", ""},
	} {
		out, bad := clean(tc.in, now)
		if tc.bad == "" && len(bad) > 0 || tc.bad != "" && bad[tc.bad] == "" {
			t.Errorf("%s: problems %v, want %q", tc.name, bad, tc.bad)
		}
		if tc.day != "" && out.StartsOn != tc.day {
			t.Errorf("%s: day %q, want %q", tc.name, out.StartsOn, tc.day)
		}
	}
	if out, _ := clean(Input{VariantIDs: []string{b, a, b}, CostPaise: 1}, now); len(out.VariantIDs) != 2 || out.VariantIDs[0] != a {
		t.Errorf("sizes deduplicated and sorted: %v", out.VariantIDs)
	}
}
