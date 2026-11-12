package catalog

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }
func ptr(t time.Time) *time.Time   { return &t }

func regular(id string, price, mrp int64, from time.Time, to *time.Time) PriceRow {
	return PriceRow{ID: id, Kind: KindRegular, Price: price, MRP: mrp, Starts: from, Ends: to}
}

func sale(id string, price int64, from, to time.Time) PriceRow {
	return PriceRow{ID: id, Kind: KindSale, Price: price, MRP: 179900, Starts: from, Ends: ptr(to)}
}

func TestEffectivePrice(t *testing.T) {
	day := 24 * time.Hour
	tests := []struct {
		name string
		rows []PriceRow
		when time.Time
		want string // id, or "" for no price
	}{
		{"no rows", nil, t0, ""},
		{"regular only", []PriceRow{regular("r1", 149900, 179900, at(-day), nil)}, t0, "r1"},
		{"regular not started yet", []PriceRow{regular("r1", 149900, 179900, at(day), nil)}, t0, ""},
		{"scheduled change not yet in force", []PriceRow{
			regular("r1", 149900, 179900, at(-day), ptr(at(day))), regular("r2", 129900, 179900, at(day), nil)}, t0, "r1"},
		{"scheduled change in force later", []PriceRow{
			regular("r1", 149900, 179900, at(-day), ptr(at(day))), regular("r2", 129900, 179900, at(day), nil)}, at(2 * day), "r2"},
		{"sale over regular", []PriceRow{
			regular("r1", 149900, 179900, at(-day), nil), sale("s1", 99900, at(-time.Hour), at(time.Hour))}, t0, "s1"},
		{"sale ended", []PriceRow{
			regular("r1", 149900, 179900, at(-day), nil), sale("s1", 99900, at(-2*time.Hour), at(-time.Hour))}, t0, "r1"},
		{"sale ends exactly now", []PriceRow{
			regular("r1", 149900, 179900, at(-day), nil), sale("s1", 99900, at(-2*time.Hour), t0)}, t0, "r1"},
		{"sale starts exactly now", []PriceRow{
			regular("r1", 149900, 179900, at(-day), nil), sale("s1", 99900, t0, at(time.Hour))}, t0, "s1"},
		{"gap after an ended regular row", []PriceRow{regular("r1", 149900, 179900, at(-2*day), ptr(at(-day)))}, t0, ""},
		{"two sales, the later start wins", []PriceRow{
			regular("r1", 149900, 179900, at(-day), nil), sale("s1", 99900, at(-time.Hour), at(time.Hour)), sale("s2", 89900, at(-time.Minute), at(time.Hour))}, t0, "s2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := EffectivePrice(tt.rows, tt.when)
			switch {
			case tt.want == "" && got != nil:
				t.Errorf("got %s, want no price", got.ID)
			case tt.want != "" && (got == nil || got.ID != tt.want):
				t.Errorf("got %v, want %s", got, tt.want)
			}
		})
	}
}

func TestNextChange(t *testing.T) {
	rows := []PriceRow{regular("r1", 1, 1, at(-time.Hour), ptr(at(2*time.Hour))), regular("r2", 1, 1, at(2*time.Hour), nil), sale("s1", 1, at(time.Hour), at(90*time.Minute))}
	if got := NextChange(rows, t0); got == nil || got.ID != "s1" {
		t.Errorf("next change = %v, want s1", got)
	}
	if got := NextChange(rows, at(3*time.Hour)); got != nil {
		t.Errorf("next change = %v, want none", got)
	}
}

func TestPlanPriceRegular(t *testing.T) {
	day := 24 * time.Hour
	base := []PriceRow{regular("r1", 149900, 179900, at(-day), nil)}
	tests := []struct {
		name string
		rows []PriceRow
		in   PriceInput
		code string
		cls  string // CloseID wanted
	}{
		{"first price", nil, PriceInput{KindRegular, 149900, 179900, t0, nil}, "", ""},
		{"price equals MRP", nil, PriceInput{KindRegular, 179900, 179900, t0, nil}, "", ""},
		{"price one paise above MRP", nil, PriceInput{KindRegular, 179901, 179900, t0, nil}, "PRICE_ABOVE_MRP", ""},
		{"replaces the open price now", base, PriceInput{KindRegular, 139900, 179900, t0, nil}, "", "r1"},
		{"scheduled for the future", base, PriceInput{KindRegular, 139900, 179900, at(day), nil}, "", "r1"},
		{"past by 59 seconds is fine", base, PriceInput{KindRegular, 139900, 179900, at(-59 * time.Second), nil}, "", "r1"},
		{"past by 61 seconds is refused", base, PriceInput{KindRegular, 139900, 179900, at(-61 * time.Second), nil}, "PRICE_IN_PAST", ""},
		{"highest price", nil, PriceInput{KindRegular, MaxPriceInPaise, MaxPriceInPaise, t0, nil}, "", ""},
		{"one paise above the highest", nil, PriceInput{KindRegular, MaxPriceInPaise + 1, MaxPriceInPaise + 1, t0, nil}, "PRICE_TOO_HIGH", ""},
		{"overlaps a pending change", []PriceRow{
			regular("r1", 149900, 179900, at(-day), ptr(at(2*day))), regular("r2", 129900, 179900, at(2*day), nil)},
			PriceInput{KindRegular, 139900, 179900, at(day), nil}, "PRICE_OVERLAP", ""},
		{"starts exactly where the pending change starts", []PriceRow{
			regular("r1", 149900, 179900, at(-day), ptr(at(day))), regular("r2", 129900, 179900, at(day), nil)},
			PriceInput{KindRegular, 139900, 179900, at(day), nil}, "PRICE_OVERLAP", ""},
		{"after the pending change closes it", []PriceRow{
			regular("r1", 149900, 179900, at(-day), ptr(at(day))), regular("r2", 129900, 179900, at(day), nil)},
			PriceInput{KindRegular, 119900, 179900, at(2 * day), nil}, "", "r2"},
		{"a running sale at the new price is refused", append(slicesClone(base), sale("s1", 99900, at(-time.Hour), at(time.Hour))),
			PriceInput{KindRegular, 99900, 179900, t0, nil}, "SALE_NOT_BELOW_PRICE", ""},
		{"a running sale below the new price is fine", append(slicesClone(base), sale("s1", 99900, at(-time.Hour), at(time.Hour))),
			PriceInput{KindRegular, 99901, 179900, t0, nil}, "", "r1"},
		{"a sale that already ended does not matter", append(slicesClone(base), sale("s1", 199900, at(-3*time.Hour), at(-time.Hour))),
			PriceInput{KindRegular, 99900, 179900, t0, nil}, "", "r1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, err := PlanPrice(tt.rows, tt.in, t0)
			if tt.code == "" {
				if err != nil {
					t.Fatalf("unexpected %s", err.Code)
				}
				if plan.CloseID != tt.cls {
					t.Errorf("CloseID = %q, want %q", plan.CloseID, tt.cls)
				}
				return
			}
			if err == nil || err.Code != tt.code {
				t.Fatalf("got %v, want %s", err, tt.code)
			}
		})
	}
}

func slicesClone(r []PriceRow) []PriceRow { return append([]PriceRow(nil), r...) }

func TestPlanPriceSale(t *testing.T) {
	day := 24 * time.Hour
	base := []PriceRow{regular("r1", 149900, 179900, at(-day), nil)}
	tests := []struct {
		name string
		rows []PriceRow
		in   PriceInput
		code string
	}{
		{"sale below price", base, PriceInput{Kind: KindSale, Price: 99900, Start: t0, End: ptr(at(day))}, ""},
		{"sale equals price", base, PriceInput{Kind: KindSale, Price: 149900, Start: t0, End: ptr(at(day))}, "SALE_NOT_BELOW_PRICE"},
		{"sale one paise below price", base, PriceInput{Kind: KindSale, Price: 149899, Start: t0, End: ptr(at(day))}, ""},
		{"sale above price", base, PriceInput{Kind: KindSale, Price: 159900, Start: t0, End: ptr(at(day))}, "SALE_NOT_BELOW_PRICE"},
		{"no regular price yet", nil, PriceInput{Kind: KindSale, Price: 99900, Start: t0, End: ptr(at(day))}, "NO_REGULAR_PRICE"},
		{"sale ends in the past", base, PriceInput{Kind: KindSale, Price: 99900, Start: at(-time.Hour), End: ptr(at(-time.Minute))}, "PRICE_IN_PAST"},
		{"sale ends before it starts", base, PriceInput{Kind: KindSale, Price: 99900, Start: at(2 * time.Hour), End: ptr(at(time.Hour))}, "PRICE_IN_PAST"},
		{"sale starts 61 seconds ago", base, PriceInput{Kind: KindSale, Price: 99900, Start: at(-61 * time.Second), End: ptr(at(day))}, "PRICE_IN_PAST"},
		{"sale starts 59 seconds ago", base, PriceInput{Kind: KindSale, Price: 99900, Start: at(-59 * time.Second), End: ptr(at(day))}, ""},
		{"sale without an end", base, PriceInput{Kind: KindSale, Price: 99900, Start: t0}, "PRICE_IN_PAST"},
		{"two sales overlapping", append(slicesClone(base), sale("s1", 99900, at(time.Hour), at(3*time.Hour))),
			PriceInput{Kind: KindSale, Price: 89900, Start: at(2 * time.Hour), End: ptr(at(4 * time.Hour))}, "SALE_OVERLAP"},
		{"two sales back to back", append(slicesClone(base), sale("s1", 99900, at(time.Hour), at(3*time.Hour))),
			PriceInput{Kind: KindSale, Price: 89900, Start: at(3 * time.Hour), End: ptr(at(4 * time.Hour))}, ""},
		{"sale before the first regular starts", []PriceRow{regular("r1", 149900, 179900, at(day), nil)},
			PriceInput{Kind: KindSale, Price: 99900, Start: t0, End: ptr(at(2 * day))}, "NO_REGULAR_PRICE"},
		{"sale above the highest price", base, PriceInput{Kind: KindSale, Price: MaxPriceInPaise + 1, Start: t0, End: ptr(at(day))}, "PRICE_TOO_HIGH"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, err := PlanPrice(tt.rows, tt.in, t0)
			if tt.code == "" {
				if err != nil {
					t.Fatalf("unexpected %s", err.Code)
				}
				if plan.MRP != 179900 {
					t.Errorf("sale MRP = %d, want the regular price's 179900", plan.MRP)
				}
				return
			}
			if err == nil || err.Code != tt.code {
				t.Fatalf("got %v, want %s", err, tt.code)
			}
		})
	}
}

func TestPreviousRegularAndStatus(t *testing.T) {
	day := 24 * time.Hour
	rows := []PriceRow{regular("r1", 1, 1, at(-day), ptr(at(day))), regular("r2", 1, 1, at(day), nil)}
	if got := PreviousRegular(rows, rows[1]); got != "r1" {
		t.Errorf("previous = %q, want r1", got)
	}
	if got := PreviousRegular(rows[:1], rows[0]); got != "" {
		t.Errorf("previous = %q, want none", got)
	}
	cancelled := t0
	tests := []struct {
		starts          time.Time
		ends, cancelled *time.Time
		want            string
	}{
		{at(day), nil, nil, "scheduled"}, {at(-day), nil, nil, "current"}, {at(-day), ptr(at(day)), nil, "current"},
		{at(-2 * day), ptr(at(-day)), nil, "ended"}, {at(day), nil, &cancelled, "cancelled"},
	}
	for _, tt := range tests {
		if got := PriceStatus(tt.starts, tt.ends, tt.cancelled, t0); got != tt.want {
			t.Errorf("status = %q, want %q", got, tt.want)
		}
	}
}

func TestSaleBelowEveryOverlappingRegular(t *testing.T) {
	day := 24 * time.Hour
	// r1 is 149900 now and a cheaper r2 of 99900 is scheduled for tomorrow.
	rows := []PriceRow{regular("r1", 149900, 179900, at(-day), ptr(at(day))), regular("r2", 99900, 179900, at(day), nil)}
	tests := []struct {
		name string
		in   PriceInput
		code string
	}{
		{"sale runs into the cheaper scheduled price", PriceInput{Kind: KindSale, Price: 99900, Start: t0, End: ptr(at(2 * day))}, "SALE_NOT_BELOW_PRICE"},
		{"sale below both prices", PriceInput{Kind: KindSale, Price: 99899, Start: t0, End: ptr(at(2 * day))}, ""},
		{"sale ends exactly when the cheaper price starts", PriceInput{Kind: KindSale, Price: 99900, Start: t0, End: ptr(at(day))}, ""},
		{"sale starts exactly when the cheaper price starts", PriceInput{Kind: KindSale, Price: 99900, Start: at(day), End: ptr(at(2 * day))}, "SALE_NOT_BELOW_PRICE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := PlanPrice(rows, tt.in, t0)
			if (tt.code == "") != (err == nil) || (err != nil && err.Code != tt.code) {
				t.Fatalf("got %v, want %q", err, tt.code)
			}
		})
	}
}

func TestRegularRefusedBelowAnOverlappingSale(t *testing.T) {
	day := 24 * time.Hour
	rows := []PriceRow{regular("r1", 149900, 179900, at(-day), nil), sale("s1", 120000, at(day), at(2*day))}
	tests := []struct {
		name  string
		price int64
		start time.Time
		code  string
	}{
		{"scheduled regular at the sale price, before the sale", 120000, at(time.Hour), "SALE_NOT_BELOW_PRICE"},
		{"scheduled regular above the sale price", 120001, at(time.Hour), ""},
		{"regular that starts after the sale ended", 100000, at(2 * day), ""},
		{"regular that starts inside the sale", 110000, at(36 * time.Hour), "SALE_NOT_BELOW_PRICE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := PlanPrice(rows, PriceInput{Kind: KindRegular, Price: tt.price, MRP: 179900, Start: tt.start}, t0)
			if (tt.code == "") != (err == nil) || (err != nil && err.Code != tt.code) {
				t.Fatalf("got %v, want %q", err, tt.code)
			}
		})
	}
}

func TestNextRegularStart(t *testing.T) {
	day := 24 * time.Hour
	// r1 now, r2 tomorrow, r3 in two days. Cancelling r2 must end r1 where r3 starts, not leave it open.
	rows := []PriceRow{regular("r1", 1, 1, at(-day), ptr(at(day))), regular("r2", 1, 1, at(day), ptr(at(2*day))), regular("r3", 1, 1, at(2*day), nil)}
	if got := NextRegularStart(rows, rows[1]); got == nil || !got.Equal(at(2*day)) {
		t.Errorf("next start = %v, want %v", got, at(2*day))
	}
	if got := NextRegularStart(rows, rows[2]); got != nil {
		t.Errorf("next start after the last = %v, want none", got)
	}
}
