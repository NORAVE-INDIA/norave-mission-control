package amazon

import (
	"slices"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC)

func p64(v int64) *int64 { return &v }

func size(sku string, price, mrp int64, available int32) StoreSize {
	return StoreSize{ProductID: "p1", ProductName: "Classic Leather Belt", VariantID: "v-" + sku, Sku: sku, Size: "32",
		PricePaise: p64(price), MrpPaise: p64(mrp), PriceKind: "regular", Available: available}
}

func TestDifferencesTable(t *testing.T) {
	base := func() Snapshot {
		return Snapshot{Title: ptr("Belt"), Listed: ptr(true), PricePaise: p64(149900), MRPPaise: p64(199900), SaleKnown: true, InStock: ptr(true)}
	}
	cases := []struct {
		name string
		amz  func(s *Snapshot)
		want []string
	}{
		{"same", func(*Snapshot) {}, []string{}},
		{"price differs, so does the discount", func(s *Snapshot) { s.PricePaise = p64(144900) }, []string{"price", "discount"}},
		{"mrp differs", func(s *Snapshot) { s.MRPPaise = p64(209900) }, []string{"mrp", "discount"}},
		{"title is never counted", func(s *Snapshot) { s.Title = ptr("NORAVE Men's Genuine Leather Belt, Brown, Size 32") }, []string{}},
		{"a side that did not say is not a difference", func(s *Snapshot) { s.MRPPaise, s.InStock, s.SaleKnown = nil, nil, false }, []string{}},
		{"out of stock and not buyable", func(s *Snapshot) { s.InStock, s.Listed = ptr(false), ptr(false) }, []string{"in_stock", "listed"}},
		{"a sale only on Amazon", func(s *Snapshot) { s.Sale, s.PricePaise = &Sale{PricePaise: 129900}, p64(129900) }, []string{"price", "discount", "sale"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := base()
			tc.amz(&a)
			if got := Differences(base(), a); !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestShownText(t *testing.T) {
	s := Snapshot{PricePaise: p64(149900), MRPPaise: p64(199900), SaleKnown: true, Sale: &Sale{PricePaise: 149900, End: ptr(time.Date(2026, 11, 20, 18, 30, 0, 0, time.UTC))}}
	want := map[string]string{"price": "Rs 1,499", "mrp": "Rs 1,999", "discount": "25% off", "sale": "Rs 1,499", "sale_ends": "21 Nov 2026"}
	for k, w := range want {
		f, _ := FieldByKey(k)
		if got, ok := f.Show(s); !ok || got != w {
			t.Errorf("%s = %q, want %q", k, got, w)
		}
	}
	for _, f := range Fields {
		if strings.Contains(f.Label, "—") || strings.Contains(f.Label, "--") {
			t.Errorf("dash in label %q", f.Label)
		}
	}
}

func TestCompare(t *testing.T) {
	m := size("CLB-32", 149900, 199900, 10)
	l := size("CLB-34", 149900, 199900, 0)
	other := "AMZ-36"
	x := size("CLB-36", 149900, 199900, 3)
	x.AmazonSku = &other
	missing := size("CLB-38", 149900, 199900, 2)
	listings := map[string]Listing{
		"CLB-32": {SKU: "CLB-32", ASIN: "B0TEST0001", Listed: ptr(true), OurPrice: p64(149900), MRP: p64(199900), Quantity: ptr(4)},
		"CLB-34": {SKU: "CLB-34", Listed: ptr(true), OurPrice: p64(139900), MRP: p64(199900), Quantity: ptr(5)},
		"AMZ-36": {SKU: "AMZ-36", Listed: ptr(true), OurPrice: p64(149900)},
	}
	items := Compare([]StoreSize{m, l, x, missing}, listings, now)
	got := map[string]Item{}
	for _, it := range items {
		got[it.SKU] = it
	}
	if got["CLB-32"].State != Match {
		t.Errorf("CLB-32: %v %v", got["CLB-32"].State, got["CLB-32"].Differences)
	}
	if it := got["CLB-34"]; it.State != Differs || !slices.Equal(it.Differences, []string{"price", "discount", "in_stock"}) {
		t.Errorf("CLB-34: %v %v", it.State, it.Differences)
	}
	if it := got["CLB-36"]; it.State != Match || it.AmazonSKU != "AMZ-36" {
		t.Errorf("CLB-36 must be found by its Amazon SKU: %+v", it)
	}
	if it := got["CLB-38"]; it.State != NotOnAmazon || it.Amazon != nil {
		t.Errorf("CLB-38: %+v", it)
	}
	if p, d := tally(items); p != 1 || d != 1 {
		t.Errorf("tally = %d products, %d differing", p, d)
	}
}

func TestStoreSale(t *testing.T) {
	s := size("CLB-32", 129900, 199900, 1)
	s.PriceKind, s.PriceStartsAt, s.PriceEndsAt = "sale", "2026-11-10T00:00:00Z", "2026-11-20T18:30:00Z"
	snap := StoreSnapshot(s)
	if snap.Sale == nil || snap.Sale.PricePaise != 129900 || snap.Sale.End == nil || !snap.SaleKnown {
		t.Fatalf("store sale: %+v", snap.Sale)
	}
	l := Listing{SaleKnown: true, OurPrice: p64(149900), Sale: &Sale{PricePaise: 129900, End: ptr(now.Add(-time.Hour))}}
	if got := l.Snapshot(now); got.Sale != nil || *got.PricePaise != 149900 {
		t.Fatalf("an ended Amazon sale must not count: %+v", got)
	}
}

// The running app builds the service without a clock; it must still tell the time (an upload crashed on this).
func TestNewServiceDefaultsTheClock(t *testing.T) {
	if s := NewService(nil, nil); s.now == nil || s.now().IsZero() {
		t.Fatal("NewService(nil) must fall back to time.Now")
	}
}
