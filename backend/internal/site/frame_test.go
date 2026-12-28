package site

import (
	"strings"
	"testing"
)

func TestCheckFrame(t *testing.T) {
	v, bad := checkFrame(Frame{DockBag: " Basket ", SearchPlaceholder: "Find a piece"})
	got, _ := v.(map[string]any)
	if len(bad) != 0 || got["dock_bag"] != "Basket" || got["search_placeholder"] != "Find a piece" || len(got) != 2 {
		t.Errorf("frame = %v, bad %v", v, bad)
	}
	// Nothing written: nil, so the store uses its own words.
	if v, bad := checkFrame(Frame{}); v != nil || len(bad) != 0 {
		t.Errorf("empty frame = %v, bad %v", v, bad)
	}
	// The promise row (19d) is kept, read back and listed like the rest.
	v, _ = checkFrame(Frame{Promise2: " Two free size exchanges "})
	if got, _ := v.(map[string]any); got["promise_2"] != "Two free size exchanges" {
		t.Errorf("promise = %v", v)
	}
	if f := frameOf(map[string]any{"frame": v}); f.Promise2 != "Two free size exchanges" {
		t.Errorf("promise read back = %+v", f)
	}
	_, bad = checkFrame(Frame{DockHome: strings.Repeat("a", maxFrameWord+1), SearchLabel: "Find\x00", Promise3: strings.Repeat("b", maxFrameWord+1)})
	if bad["frame.dock_home"] == "" || bad["frame.search_label"] == "" || bad["frame.promise_3"] == "" {
		t.Errorf("refusals = %v", bad)
	}
}

func TestCheckFrameSearchNames(t *testing.T) {
	for text, ok := range map[string]bool{
		"hat: topi, cap; wallet: purse": true, "hat: topi": true, "hat: topi, cap;": true, SiteDefaults.Frame.SearchNames: true,
		"hat topi": false, "hat:": false, "hat: ,": false, "topi, hat: cap": false, "hat: topi;; wallet: purse": false,
	} {
		v, bad := checkFrame(Frame{SearchNames: text})
		if (bad["frame.search_names"] == "") != ok || (v != nil) != ok {
			t.Errorf("%q: %v, bad %v", text, v, bad)
		}
	}
}

func TestFrameOfAndFlat(t *testing.T) {
	if got := frameOf(map[string]any{}); got != (Frame{}) {
		t.Errorf("no frame = %+v", got)
	}
	f := frameOf(map[string]any{"frame": map[string]any{"dock_offers": "Sale", "search_label": "Find"}})
	if f != (Frame{DockOffers: "Sale", SearchLabel: "Find"}) {
		t.Errorf("frame = %+v", f)
	}
	out := map[string]any{}
	frameFlat(f, out)
	if out["frame_dock_offers"] != "Sale" || out["frame_search_label"] != "Find" || len(out) != len(frameKeys) {
		t.Errorf("flat = %v", out)
	}
}

func TestRestoreKeepsFrameAndCheckParts(t *testing.T) {
	old := map[string]any{"frame": map[string]any{"dock_bag": "Basket"}}
	if got := frameOf(restoredPayload(map[string]any{}, nil, old)); got.DockBag != "Basket" {
		t.Errorf("restore frame = %+v", got)
	}
	parts, bad := checkParts(DraftInput{Frame: &Frame{DockBag: "Basket"}})
	if len(bad) != 0 || parts["frame"] == nil {
		t.Errorf("parts = %v, bad %v", parts, bad)
	}
	if (DraftInput{Frame: &Frame{}}).empty() {
		t.Error("a save with only the frame words is not empty")
	}
}

// The piece notes (store issue #2): kept like the rest, and the blank the store fills in must stay in the words.
func TestFrameNoteBlanks(t *testing.T) {
	v, bad := checkFrame(Frame{StockLow: "A rare few remain", StockLeft: "{count} remain", OfferEnds: "Yours at this price until {date}"})
	got, _ := v.(map[string]any)
	if len(bad) != 0 || got["stock_left"] != "{count} remain" || got["offer_ends"] != "Yours at this price until {date}" || got["stock_low"] != "A rare few remain" {
		t.Errorf("notes = %v, bad %v", v, bad)
	}
	if f := frameOf(map[string]any{"frame": v}); f.StockLeft != "{count} remain" || f.OfferEnds != "Yours at this price until {date}" {
		t.Errorf("notes read back = %+v", f)
	}
	_, bad = checkFrame(Frame{StockLeft: "Only a handful left", OfferEnds: "Ends soon"})
	if !strings.Contains(bad["frame.stock_left"], "{count}") || !strings.Contains(bad["frame.offer_ends"], "{date}") {
		t.Errorf("missing blanks = %v", bad)
	}
}

// The product page's Delivery and returns lines (19f2) are kept and read back like the other frame words, and the
// defaults are the store's own (store frontend src/lib/frame-words.ts), so a blank box shows what shoppers will read.
func TestFrameDeliveryLines(t *testing.T) {
	v, bad := checkFrame(Frame{Delivery1: "Wrapped by hand", Delivery4: "Refunds go back the way you paid", DeliveryRead: "Read more"})
	if len(bad) != 0 {
		t.Fatalf("bad = %v", bad)
	}
	f := frameOf(map[string]any{"frame": v})
	if f.Delivery1 != "Wrapped by hand" || f.Delivery2 != "" || f.Delivery4 != "Refunds go back the way you paid" || f.DeliveryRead != "Read more" {
		t.Errorf("read back = %+v", f)
	}
	if _, bad = checkFrame(Frame{Delivery3: strings.Repeat("a", maxFrameWord+1)}); bad["frame.delivery_3"] == "" {
		t.Error("a line past the limit is not refused")
	}
	d := SiteDefaults.Frame
	if d.DockOffers != "Deals" || d.Delivery1 != "Packed by hand, sent with care" || d.DeliveryRead != "Read in full" {
		t.Errorf("defaults = %+v", d)
	}
	if len(frameNames) != len(frameKeys) || len(frameNames) != len(d.values()) {
		t.Errorf("names %d, keys %d, values %d", len(frameNames), len(frameKeys), len(d.values()))
	}
}

// The pre-order promise (U6) is a whole sentence, so it takes up to 120 characters while every other word keeps 40,
// and its default says the money comes back.
func TestFramePreorderPromise(t *testing.T) {
	long := strings.Repeat("a", maxPromiseLine)
	got, bad := checkFrame(Frame{PreorderPromise: long})
	if len(bad) != 0 || got.(map[string]any)["preorder_promise"] != long {
		t.Fatalf("a %d character promise: %v %v", maxPromiseLine, got, bad)
	}
	if _, bad = checkFrame(Frame{PreorderPromise: long + "a"}); !strings.Contains(bad["frame.preorder_promise"], "120") {
		t.Fatalf("one too many: %v", bad)
	}
	if _, bad = checkFrame(Frame{StockLow: strings.Repeat("a", maxFrameWord+1)}); bad["frame.stock_low"] == "" {
		t.Fatal("the other words keep their own limit")
	}
	if d := SiteDefaults.Frame.PreorderPromise; !strings.Contains(d, "comes back") || len([]rune(d)) > maxPromiseLine {
		t.Fatalf("default %q", d)
	}
	f := frameOf(map[string]any{"frame": map[string]any{"preorder_promise": "Yours or your money back"}})
	if f.PreorderPromise != "Yours or your money back" {
		t.Fatalf("read back %+v", f)
	}
}

// The Journal's line (R5) is a whole sentence too, with its own longer limit, and has a default of the store's own.
func TestFrameJournalIntro(t *testing.T) {
	long := strings.Repeat("a", maxJournalIntro)
	got, bad := checkFrame(Frame{JournalIntro: long})
	if len(bad) != 0 || frameOf(map[string]any{"frame": got}).JournalIntro != long {
		t.Fatalf("a %d character line: %v %v", maxJournalIntro, got, bad)
	}
	if _, bad = checkFrame(Frame{JournalIntro: long + "a"}); !strings.Contains(bad["frame.journal_intro"], "160") {
		t.Fatalf("one too many: %v", bad)
	}
	if d := SiteDefaults.Frame.JournalIntro; d == "" || len([]rune(d)) > maxJournalIntro {
		t.Fatalf("default %q", d)
	}
}
