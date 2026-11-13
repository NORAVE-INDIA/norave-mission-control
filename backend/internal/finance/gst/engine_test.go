package gst

import (
	"errors"
	"testing"
)

func ip(v int) *int       { return &v }
func i64p(v int64) *int64 { return &v }

// band is footwear and clothing: 5 percent up to ₹2,500 a piece before GST, 18 percent over.
var band = RateRule{BaseBP: 500, OverBP: ip(1800), BandLimitPaise: i64p(250000)}

func TestComputeLines(t *testing.T) {
	tests := []struct {
		name      string
		line      Line
		pos       string // place of supply; the seller is in 03
		wantRate  int
		wantTax   int64 // taxable value
		wantC     int64
		wantS     int64
		wantI     int64
		wantGross int64
	}{
		{"one rate, same state", Line{PricePaise: 249900, Quantity: 1, Rate: RateRule{BaseBP: 500}}, "03", 500, 238000, 5950, 5950, 0, 249900},
		{"one rate, another state", Line{PricePaise: 249900, Quantity: 1, Rate: RateRule{BaseBP: 500}}, "27", 500, 238000, 0, 0, 11900, 249900},
		{"band: exactly at the limit stays low", Line{PricePaise: 262500, Quantity: 1, Rate: band}, "03", 500, 250000, 6250, 6250, 0, 262500},
		{"band: one paisa under the limit", Line{PricePaise: 262499, Quantity: 1, Rate: band}, "03", 500, 249999, 6250, 6250, 0, 262499},
		{"band: one paisa over the limit goes high", Line{PricePaise: 262501, Quantity: 1, Rate: band}, "03", 1800, 222458, 20021, 20022, 0, 262501},
		{"band: a coupon brings it under", Line{PricePaise: 280000, Quantity: 1, DiscountPaise: 20000, Rate: band}, "03", 500, 247619, 6190, 6191, 0, 260000},
		{"band: no coupon stays over", Line{PricePaise: 280000, Quantity: 1, Rate: band}, "27", 1800, 237288, 0, 0, 42712, 280000},
		{"band: judged per piece, not per line", Line{PricePaise: 99900, Quantity: 3, Rate: band}, "03", 500, 285429, 7135, 7136, 0, 299700},
		{"odd paisa goes to SGST", Line{PricePaise: 10000, Quantity: 1, Rate: RateRule{BaseBP: 1800}}, "03", 1800, 8475, 762, 763, 0, 10000},
		{"zero rate", Line{PricePaise: 50000, Quantity: 2, Rate: RateRule{BaseBP: 0}}, "03", 0, 100000, 0, 0, 0, 100000},
		{"full discount", Line{PricePaise: 50000, Quantity: 1, DiscountPaise: 50000, Rate: RateRule{BaseBP: 500}}, "03", 500, 0, 0, 0, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Compute([]Line{tt.line}, "03", tt.pos)
			if err != nil {
				t.Fatalf("Compute: %v", err)
			}
			l := got.Lines[0]
			if l.RateBP != tt.wantRate || l.TaxablePaise != tt.wantTax || l.CGSTPaise != tt.wantC || l.SGSTPaise != tt.wantS || l.IGSTPaise != tt.wantI || l.GrossPaise != tt.wantGross {
				t.Errorf("got rate %d taxable %d cgst %d sgst %d igst %d gross %d; want %d %d %d %d %d %d",
					l.RateBP, l.TaxablePaise, l.CGSTPaise, l.SGSTPaise, l.IGSTPaise, l.GrossPaise,
					tt.wantRate, tt.wantTax, tt.wantC, tt.wantS, tt.wantI, tt.wantGross)
			}
			if got.Interstate != (tt.pos != "03") {
				t.Errorf("interstate = %v", got.Interstate)
			}
		})
	}
}

func TestComputeTotals(t *testing.T) {
	got, err := Compute([]Line{
		{PricePaise: 249900, Quantity: 1, Rate: RateRule{BaseBP: 500}},
		{PricePaise: 10000, Quantity: 1, Rate: RateRule{BaseBP: 1800}},
		{PricePaise: 99900, Quantity: 3, Rate: band},
	}, "03", "03")
	if err != nil {
		t.Fatal(err)
	}
	want := Totals{TaxablePaise: 238000 + 8475 + 285429, CGSTPaise: 5950 + 762 + 7135, SGSTPaise: 5950 + 763 + 7136, TotalPaise: 249900 + 10000 + 299700}
	if got.Totals != want {
		t.Errorf("totals = %+v; want %+v", got.Totals, want)
	}
	if empty, _ := Compute(nil, "03", "03"); empty.Totals != (Totals{}) || len(empty.Lines) != 0 {
		t.Errorf("no lines should give zero totals, got %+v", empty)
	}
}

func TestComputeRefusals(t *testing.T) {
	tests := []struct {
		name string
		line Line
		want error
	}{
		{"no quantity", Line{PricePaise: 100, Quantity: 0, Rate: RateRule{BaseBP: 500}}, ErrQuantity},
		{"too many", Line{PricePaise: 100, Quantity: MaxQuantity + 1, Rate: RateRule{BaseBP: 500}}, ErrQuantity},
		{"no price", Line{PricePaise: 0, Quantity: 1, Rate: RateRule{BaseBP: 500}}, ErrPrice},
		{"price too high", Line{PricePaise: MaxPricePaise + 1, Quantity: 1, Rate: RateRule{BaseBP: 500}}, ErrPrice},
		{"discount over the line", Line{PricePaise: 100, Quantity: 2, DiscountPaise: 201, Rate: RateRule{BaseBP: 500}}, ErrDiscount},
		{"negative discount", Line{PricePaise: 100, Quantity: 1, DiscountPaise: -1, Rate: RateRule{BaseBP: 500}}, ErrDiscount},
		{"not a GST rate", Line{PricePaise: 100, Quantity: 1, Rate: RateRule{BaseBP: 700}}, ErrRate},
		{"band without a limit", Line{PricePaise: 100, Quantity: 1, Rate: RateRule{BaseBP: 500, OverBP: ip(1800)}}, ErrRate},
		{"band with a bad higher rate", Line{PricePaise: 100, Quantity: 1, Rate: RateRule{BaseBP: 500, OverBP: ip(1700), BandLimitPaise: i64p(100)}}, ErrRate},
		{"band with a zero limit", Line{PricePaise: 100, Quantity: 1, Rate: RateRule{BaseBP: 500, OverBP: ip(1800), BandLimitPaise: i64p(0)}}, ErrRate},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ok := Line{PricePaise: 100, Quantity: 1, Rate: RateRule{BaseBP: 500}}
			_, err := Compute([]Line{ok, tt.line}, "03", "03")
			var le *LineError
			if !errors.As(err, &le) || le.Index != 1 || !errors.Is(err, tt.want) {
				t.Fatalf("got %v; want line 2: %v", err, tt.want)
			}
		})
	}
}

func TestSummaryByHSN(t *testing.T) {
	r, err := Compute([]Line{
		{PricePaise: 249900, Quantity: 1, Rate: band},
		{PricePaise: 99900, Quantity: 3, Rate: band},
		{PricePaise: 300000, Quantity: 1, Rate: band},
		{PricePaise: 10000, Quantity: 1, Rate: RateRule{BaseBP: 1800}},
	}, "03", "27")
	if err != nil {
		t.Fatal(err)
	}
	rows := SummaryByHSN([]string{"6403", "6403", "6403", "4202"}, r.Lines)
	if len(rows) != 3 {
		t.Fatalf("got %d rows: %+v", len(rows), rows)
	}
	if rows[0].HSN != "4202" || rows[1].HSN != "6403" || rows[1].RateBP != 500 || rows[2].RateBP != 1800 {
		t.Errorf("order wrong: %+v", rows)
	}
	if rows[1].TaxablePaise != r.Lines[0].TaxablePaise+r.Lines[1].TaxablePaise || rows[1].IGSTPaise != r.Lines[0].IGSTPaise+r.Lines[1].IGSTPaise {
		t.Errorf("same HSN and rate not added together: %+v", rows[1])
	}
}

func TestAmountInWords(t *testing.T) {
	tests := []struct {
		paise int64
		want  string
	}{
		{0, "Rupees Zero Only"},
		{100, "Rupees One Only"},
		{1, "Rupees Zero and One Paise Only"},
		{249900, "Rupees Two Thousand Four Hundred Ninety Nine Only"},
		{10_000_000, "Rupees One Lakh Only"},
		{123456750, "Rupees Twelve Lakh Thirty Four Thousand Five Hundred Sixty Seven and Fifty Paise Only"},
		{1_000_000_000, "Rupees One Crore Only"},
		{100_000_000_000, "Rupees One Hundred Crore Only"},
		{10_110_110_100, "Rupees Ten Crore Eleven Lakh One Thousand One Hundred One Only"},
		{2000, "Rupees Twenty Only"},
		{-249900, "Rupees Two Thousand Four Hundred Ninety Nine Only"},
	}
	for _, tt := range tests {
		if got := AmountInWords(tt.paise); got != tt.want {
			t.Errorf("AmountInWords(%d) = %q; want %q", tt.paise, got, tt.want)
		}
	}
}

// FuzzCompute checks that whatever the line, nothing is lost or made up: taxable plus tax is the line amount,
// tax is never negative, and CGST and SGST never differ by more than a paisa.
func FuzzCompute(f *testing.F) {
	f.Add(int64(249900), 1, int64(0), 500, true, int64(250000), 1800, true)
	f.Add(int64(262501), 3, int64(100), 500, true, int64(250000), 1800, false)
	f.Add(int64(1), 1, int64(0), 0, false, int64(0), 0, true)
	f.Fuzz(func(t *testing.T, price int64, qty int, disc int64, base int, banded bool, limit int64, over int, same bool) {
		rule := RateRule{BaseBP: base}
		if banded {
			rule.OverBP, rule.BandLimitPaise = &over, &limit
		}
		pos := "27"
		if same {
			pos = "03"
		}
		r, err := Compute([]Line{{PricePaise: price, Quantity: qty, DiscountPaise: disc, Rate: rule}}, "03", pos)
		if err != nil {
			return
		}
		l := r.Lines[0]
		tax := l.CGSTPaise + l.SGSTPaise + l.IGSTPaise
		if l.TaxablePaise+tax != l.GrossPaise || tax < 0 || l.TaxablePaise < 0 {
			t.Fatalf("amounts do not add up: %+v", l)
		}
		if d := l.SGSTPaise - l.CGSTPaise; d < 0 || d > 1 {
			t.Fatalf("CGST and SGST split badly: %+v", l)
		}
		if same && l.IGSTPaise != 0 || !same && (l.CGSTPaise != 0 || l.SGSTPaise != 0) {
			t.Fatalf("wrong kind of tax for the place of supply: %+v", l)
		}
		if r.Totals.TotalPaise != l.GrossPaise {
			t.Fatalf("total %d != line %d", r.Totals.TotalPaise, l.GrossPaise)
		}
	})
}
