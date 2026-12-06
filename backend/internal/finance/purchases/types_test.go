package purchases

import (
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
)

const (
	vendor = "0193a1b2-0000-7000-8000-000000000001"
	sizeA  = "0193a1b2-0000-7000-8000-00000000000a"
	sizeB  = "0193a1b2-0000-7000-8000-00000000000b"
)

func TestNumbers(t *testing.T) {
	if Number(7) != "PO-0007" || Number(12345) != "PO-12345" {
		t.Errorf("numbers: %s %s", Number(7), Number(12345))
	}
	for q, want := range map[string]int32{"PO-0007": 7, "po 7": 7, "7": 7, " PO7 ": 7, "PO-": 0, "hats": 0, "12345678": 0, "": 0} {
		if got := numberOf(q); got != want {
			t.Errorf("numberOf(%q) = %d, want %d", q, got, want)
		}
	}
}

func TestLate(t *testing.T) {
	now := time.Date(2026, 12, 6, 20, 0, 0, 0, time.UTC) // 7 Dec, 1:30 AM IST
	for _, c := range []struct {
		state, on string
		want      bool
	}{
		{StateOrdered, "2026-12-06", true},
		{StateOrdered, "2026-12-07", false},
		{StateDraft, "2026-12-01", false},
		{StateReceived, "2026-12-01", false},
		{StateOrdered, "", false},
	} {
		if got := late(c.state, c.on, now); got != c.want {
			t.Errorf("%s by %s: late %v, want %v", c.state, c.on, got, c.want)
		}
	}
}

func TestClean(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, gst.IST)
	ok := Input{VendorID: vendor, ExpectedOn: "2026-12-20", Note: "  first run  ", Lines: []LineInput{{VariantID: sizeA, Quantity: 24, PricePaise: 45000}}}
	if out, bad := clean(ok, "", now); len(bad) > 0 || out.Note != "first run" {
		t.Fatalf("a good PO: %v %q", bad, out.Note)
	}
	for _, c := range []struct {
		name  string
		in    Input
		field string
	}{
		{"no vendor", Input{Lines: ok.Lines}, "vendor_id"},
		{"no sizes", Input{VendorID: vendor}, "lines"},
		{"a day gone by", Input{VendorID: vendor, ExpectedOn: "2026-12-05", Lines: ok.Lines}, "expected_on"},
		{"a size twice", Input{VendorID: vendor, Lines: []LineInput{{VariantID: sizeA, Quantity: 1}, {VariantID: sizeA, Quantity: 2}}}, "lines.1"},
		{"no pieces", Input{VendorID: vendor, Lines: []LineInput{{VariantID: sizeB, Quantity: 0}}}, "lines.0"},
		{"a price below zero", Input{VendorID: vendor, Lines: []LineInput{{VariantID: sizeB, Quantity: 1, PricePaise: -1}}}, "lines.0"},
		{"a bad batch", Input{VendorID: vendor, BatchID: "batch-3", Lines: ok.Lines}, "batch_id"},
	} {
		if _, bad := clean(c.in, "", now); bad[c.field] == "" {
			t.Errorf("%s: no problem on %s (%v)", c.name, c.field, bad)
		}
	}
	// A draft's own day, gone by since, still saves.
	if _, bad := clean(Input{VendorID: vendor, ExpectedOn: "2026-12-01", Lines: ok.Lines}, "2026-12-01", now); len(bad) > 0 {
		t.Errorf("a draft's own past day refused: %v", bad)
	}
	// Today is fine: the maker may say it is ready today.
	if _, bad := clean(Input{VendorID: vendor, ExpectedOn: "2026-12-06", Lines: ok.Lines}, "", now); len(bad) > 0 {
		t.Errorf("today refused: %v", bad)
	}
}

func TestLandedCost(t *testing.T) {
	for _, c := range []struct {
		name   string
		prices []int64
		pieces []int
		extras int64
		want   []int64
	}{
		{"no freight", []int64{50000, 40000}, []int{10, 5}, 0, []int64{50000, 40000}},
		// ₹1,000 freight over ₹5,000 and ₹2,000 of goods: ₹714.28 and ₹285.72, a piece ₹71.43 and ₹57.14 more.
		{"by value", []int64{50000, 40000}, []int{10, 5}, 100000, []int64{57143, 45714}},
		{"no prices, by pieces", []int64{0, 0}, []int{3, 1}, 4000, []int64{1000, 1000}},
		{"a size not in yet takes none", []int64{50000, 40000}, []int{10, 0}, 100000, []int64{60000, 40000}},
	} {
		got := landedCost(c.prices, c.pieces, c.extras)
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s: got %v, want %v", c.name, got, c.want)
				break
			}
		}
	}
}

func TestSuggest(t *testing.T) {
	for _, c := range []struct{ available, line, onOrder, want int }{
		{0, 0, 0, 1},  // sold out with no line: one brings it back
		{2, 5, 0, 4},  // two left under a line of five: four more make six
		{2, 5, 3, 1},  // three on order: one more
		{2, 5, 10, 0}, // what is on order already covers it
		{5, 5, 0, 1},  // at the line exactly
	} {
		if got := suggest(c.available, c.line, c.onOrder); got != c.want {
			t.Errorf("suggest(%d, %d, %d) = %d, want %d", c.available, c.line, c.onOrder, got, c.want)
		}
	}
}
