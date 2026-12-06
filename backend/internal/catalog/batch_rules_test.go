package catalog

import (
	"testing"
	"time"
)

// 16 Nov 2026, 10:00 PM IST: late in the day, so a mistake with time zones shows.
var batchNow = time.Date(2026, 11, 16, 16, 30, 0, 0, time.UTC)

func TestBatchCan(t *testing.T) {
	cases := []struct {
		state, action  string
		extended, want bool
	}{
		{BatchPlanned, BatchActOpen, false, true},
		{BatchPlanned, BatchActEdit, false, true},
		{BatchPlanned, BatchActArrive, false, false},
		{BatchOpen, BatchActEdit, false, false},
		{BatchOpen, BatchActClose, false, true},
		{BatchOpen, BatchActExtend, false, true},
		{BatchOpen, BatchActExtend, true, false},
		{BatchOpen, BatchActArrive, false, false},
		{BatchClosed, BatchActArrive, false, true},
		{BatchClosed, BatchActOpen, false, false},
		{BatchBeingMade, BatchActGoAhead, false, false},
		{BatchBeingMade, BatchActCallOff, false, true},
		{BatchReady, BatchActCallOff, false, false},
		{BatchReady, BatchActDispatch, false, true},
		{BatchDispatched, BatchActCallOff, false, false},
		{BatchCalledOff, BatchActOpen, false, false},
		{"made_up", BatchActOpen, false, false},
	}
	for _, c := range cases {
		if got := BatchCan(c.state, c.action, c.extended); got != c.want {
			t.Errorf("BatchCan(%s, %s, %v) = %v, want %v", c.state, c.action, c.extended, got, c.want)
		}
	}
	if got := BatchActionsFor(BatchOpen, true); len(got) != 3 {
		t.Errorf("an extended open batch offers %v, want close, go ahead, call off", got)
	}
}

func TestBatchLabel(t *testing.T) {
	if BatchLabel(1) != "Batch 01" || BatchLabel(12) != "Batch 12" {
		t.Errorf("labels %q %q", BatchLabel(1), BatchLabel(12))
	}
}

func TestCheckBatch(t *testing.T) {
	good := BatchInput{Pieces: 30, GoAhead: 20, OpensOn: "2026-11-16", ClosesOn: "2026-11-30", DispatchBy: "2027-01-15", Notes: "First run"}
	p, bad := checkBatch(good, batchNow)
	if bad != nil {
		t.Fatalf("a good batch was refused: %v", bad)
	}
	// Reservations close at the end of the closing day in IST.
	if want := time.Date(2026, 12, 1, 0, 0, 0, 0, batchDay); !p.ClosesAt.Equal(want) {
		t.Errorf("closes at %v, want %v", p.ClosesAt, want)
	}
	if p.DispatchBy.Format(batchDateLayout) != "2027-01-15" || p.Notes != "First run" {
		t.Errorf("plan %+v", p)
	}

	cases := []struct {
		name  string
		edit  func(*BatchInput)
		field string
	}{
		{"no pieces", func(b *BatchInput) { b.Pieces = 0 }, "pieces"},
		{"too many pieces", func(b *BatchInput) { b.Pieces = 501 }, "pieces"},
		{"go ahead above pieces", func(b *BatchInput) { b.GoAhead = 31 }, "go_ahead"},
		{"go ahead zero", func(b *BatchInput) { b.GoAhead = 0 }, "go_ahead"},
		{"bad opening day", func(b *BatchInput) { b.OpensOn = "16 Nov" }, "opens_on"},
		{"closing day yesterday", func(b *BatchInput) { b.ClosesOn = "2026-11-15" }, "closes_on"},
		{"closing before opening", func(b *BatchInput) { b.OpensOn = "2026-11-25"; b.ClosesOn = "2026-11-20" }, "closes_on"},
		{"closing in two years", func(b *BatchInput) { b.ClosesOn = "2028-11-30"; b.DispatchBy = "2028-12-30" }, "closes_on"},
		{"dispatch on the closing day", func(b *BatchInput) { b.DispatchBy = "2026-11-30" }, "dispatch_by"},
		{"no dispatch day", func(b *BatchInput) { b.DispatchBy = "" }, "dispatch_by"},
		{"notes too long", func(b *BatchInput) { b.Notes = string(make([]rune, 1001)) }, "notes"},
	}
	for _, c := range cases {
		in := good
		c.edit(&in)
		if _, bad := checkBatch(in, batchNow); bad[c.field] == "" {
			t.Errorf("%s: want a message on %s, got %v", c.name, c.field, bad)
		}
	}
	// Closing today is fine, even late in the evening.
	today := good
	today.ClosesOn = "2026-11-16"
	today.DispatchBy = "2026-12-20"
	if _, bad := checkBatch(today, batchNow); bad != nil {
		t.Errorf("closing today was refused: %v", bad)
	}
}

func TestCheckExtend(t *testing.T) {
	promised := time.Date(2027, 1, 15, 0, 0, 0, 0, batchDay)
	if d, bad := checkExtend(promised, "2027-01-25", batchNow); bad != nil || d.Format(batchDateLayout) != "2027-01-25" {
		t.Errorf("a later date: %v %v", d, bad)
	}
	for _, day := range []string{"2027-01-15", "2027-01-10", "", "2029-01-01"} {
		if _, bad := checkExtend(promised, day, batchNow); bad["dispatch_by"] == "" {
			t.Errorf("%q should be refused", day)
		}
	}
}

func TestDispatchClock(t *testing.T) {
	cases := []struct {
		day   string
		state string
		days  int
		red   bool
	}{
		{"2026-11-26", BatchBeingMade, 10, false},
		{"2026-11-20", BatchBeingMade, 4, false},
		{"2026-11-19", BatchBeingMade, 3, true},
		{"2026-11-16", BatchOpen, 0, true},
		{"2026-11-14", BatchReady, -2, true},
		{"2026-11-14", BatchDispatched, -2, false},
		{"2026-11-18", BatchCalledOff, 2, false},
	}
	for _, c := range cases {
		d, _ := parseBatchDay(c.day)
		days, red := DispatchClock(d, c.state, batchNow)
		if days != c.days || red != c.red {
			t.Errorf("%s %s: %d days red %v, want %d %v", c.day, c.state, days, red, c.days, c.red)
		}
	}
	// A date read from the database comes as midnight UTC; it is still the same day.
	utc := time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC)
	if days, red := DispatchClock(utc, BatchOpen, batchNow); days != 3 || !red {
		t.Errorf("a UTC date: %d %v", days, red)
	}
}

func TestArrivalStock(t *testing.T) {
	sizes := []sizeHeld{{VariantID: "a", Label: "Size 8", Held: 3}, {VariantID: "b", Label: "Size 9", Held: 0}, {VariantID: "c", Label: "Size 10", Held: 2}}
	out, bad := arrivalStock(sizes, []ArrivalSize{{"a", 8}, {"b", 4}, {"c", 2}})
	if bad != nil || out["a"] != 5 || out["b"] != 4 || out["c"] != 0 || len(out) != 2 {
		t.Errorf("stock %v %v, want a 5 and b 4 (c holds all it has)", out, bad)
	}
	if _, bad := arrivalStock(sizes, []ArrivalSize{{"a", 2}, {"c", 2}}); bad["size:a"] == "" {
		t.Errorf("fewer good pieces than reserved should be refused: %v", bad)
	}
	if _, bad := arrivalStock(sizes, []ArrivalSize{{"a", 3}}); bad["size:c"] == "" {
		t.Errorf("a size left out with reserved pieces should be refused: %v", bad)
	}
	if _, bad := arrivalStock(sizes, []ArrivalSize{{"a", 3}, {"c", 2}, {"z", 1}}); bad["sizes"] == "" {
		t.Errorf("a size of another product should be refused: %v", bad)
	}
	if _, bad := arrivalStock(sizes, []ArrivalSize{{"a", -1}}); bad["size:a"] == "" {
		t.Errorf("a negative count should be refused: %v", bad)
	}
}

// A BIS licence's state on a day (12d): ending in its last 30 days, ended the day after its last, IST days.
func TestLicenceState(t *testing.T) {
	d := func(s string) time.Time {
		v, _ := time.ParseInLocation(time.DateOnly, s, batchDay)
		return v
	}
	for _, c := range []struct{ from, until, today, want string }{
		{"2026-01-01", "2027-06-30", "2026-12-06", "valid"},
		{"2026-01-01", "2027-01-05", "2026-12-06", "ending"}, // 30 days ahead exactly
		{"2026-01-01", "2027-01-06", "2026-12-06", "valid"},  // 31 days ahead
		{"2026-01-01", "2026-12-06", "2026-12-06", "ending"}, // its last day
		{"2026-01-01", "2026-12-05", "2026-12-06", "ended"},
		{"2026-12-07", "2027-12-06", "2026-12-06", "not_yet"},
	} {
		if got := LicenceState(d(c.from), d(c.until), d(c.today)); got != c.want {
			t.Errorf("%s to %s on %s: %s, want %s", c.from, c.until, c.today, got, c.want)
		}
	}
	if b := BISOf("", true, d("2026-12-06")); b.State != "ended" {
		t.Errorf("only an ended licence: %v", b)
	}
	if b := BISOf("", false, d("2026-12-06")); b.State != "none" {
		t.Errorf("no licence: %v", b)
	}
	// Late in the evening IST is still that day.
	if got := LicenceState(d("2026-01-01"), d("2026-12-06"), time.Date(2026, 12, 6, 23, 30, 0, 0, batchDay)); got != "ending" {
		t.Errorf("11:30 PM IST on its last day: %s", got)
	}
}
