package margin

import (
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

func row(over func(*dbq.MarginLinesRow)) dbq.MarginLinesRow {
	r := dbq.MarginLinesRow{InvoiceID: "inv1", InvoiceNumber: "NRV/26-27/0001", Day: "2026-12-06", Source: "order",
		InvoiceTaxable: 100000, InvoiceTotal: 118000, LineID: "l1", VariantID: "v1", Description: "Belt, 34", Quantity: 1,
		TaxablePaise: 100000, OrderID: "o1", OrderNumber: "NRV-1001"}
	if over != nil {
		over(&r)
	}
	return r
}

func at(d string) time.Time {
	t, _ := time.ParseInLocation(time.DateOnly, d, ist)
	return t.Add(10 * time.Hour)
}

func emptyFacts() facts {
	return facts{fees: map[string]int64{}, refunds: map[string]int64{}, batches: map[string]dbq.MarginBatchOrdersRow{},
		landed: map[string]map[string]int64{}, sent: map[string][]dbq.MarginSentOrdersRow{}, costs: map[string][]dbq.MarginVariantCostsRow{}}
}

func val(p *int64) int64 {
	if p == nil {
		return -1
	}
	return *p
}

// The cost of a piece: the batch's order for a pre-order, else the last order sent on or before the sale, else the
// purchase cost in force, else the batch's typed cost; never a guess.
func TestUnitCostOrder(t *testing.T) {
	f := emptyFacts()
	f.landed["po-batch"] = map[string]int64{"v1": 40000}
	f.landed["po-old"] = map[string]int64{"v1": 30000}
	f.landed["po-late"] = map[string]int64{"v1": 99999}
	f.batches["b1"] = dbq.MarginBatchOrdersRow{BatchID: "b1", PoID: "po-batch"}
	f.batches["b2"] = dbq.MarginBatchOrdersRow{BatchID: "b2", CostPaise: 90000, Pieces: 3}
	f.sent["v1"] = []dbq.MarginSentOrdersRow{{PoID: "po-old", VariantID: "v1", OrderedAt: at("2026-11-01")}, {PoID: "po-late", VariantID: "v1", OrderedAt: at("2026-12-20")}}
	f.costs["v2"] = []dbq.MarginVariantCostsRow{{VariantID: "v2", CostPaise: 25000, StartsOn: "2026-01-01", EndsOn: "2026-12-01"}, {VariantID: "v2", CostPaise: 27000, StartsOn: "2026-12-01"}}
	for name, c := range map[string]struct {
		r    dbq.MarginLinesRow
		cost int64
		from string
	}{
		"pre-order: the batch's order":            {row(func(r *dbq.MarginLinesRow) { r.BatchID = "b1" }), 40000, "batch_order"},
		"ready stock: the last order before":      {row(nil), 30000, "last_order"},
		"purchase cost in force that day":         {row(func(r *dbq.MarginLinesRow) { r.VariantID = "v2" }), 27000, "purchase_cost"},
		"the old cost the day before it changed":  {row(func(r *dbq.MarginLinesRow) { r.VariantID = "v2"; r.Day = "2026-11-30" }), 25000, "purchase_cost"},
		"batch with no order: typed cost a piece": {row(func(r *dbq.MarginLinesRow) { r.VariantID = "v3"; r.BatchID = "b2" }), 30000, "batch_cost"},
		"nothing known: not known, never free":    {row(func(r *dbq.MarginLinesRow) { r.VariantID = "v9" }), 0, ""},
	} {
		cost, from := unitCost(c.r, f)
		if cost != c.cost || from != c.from {
			t.Errorf("%s: %d %q, want %d %q", name, cost, from, c.cost, c.from)
		}
	}
}

func TestLineMargin(t *testing.T) {
	f := emptyFacts()
	f.costs["v1"] = []dbq.MarginVariantCostsRow{{VariantID: "v1", CostPaise: 40000, StartsOn: "2026-01-01"}}
	f.fees["o1"] = 2000
	sale := map[string]int64{"o1": 100000}

	l := line(row(nil), f, sale)
	if val(l.CM1Paise) != 60000 || val(l.FeePaise) != 2000 || val(l.CM2Paise) != 58000 {
		t.Errorf("plain sale: cm1 %d fee %d cm2 %d", val(l.CM1Paise), val(l.FeePaise), val(l.CM2Paise))
	}

	// Credited in full and the parcel came back: no sale, and the piece is back in stock.
	back := line(row(func(r *dbq.MarginLinesRow) { r.CreditTaxable = 100000; r.WholeCredit = true; r.CameBack = true }), f, sale)
	if back.CreditPaise != 100000 || val(back.CostPaise) != 0 || back.CostFrom != "returned" || val(back.CM1Paise) != 0 {
		t.Errorf("came back: %+v", back)
	}
	// Credited but lost on the way: the piece's cost is a loss.
	lost := line(row(func(r *dbq.MarginLinesRow) { r.CreditTaxable = 100000; r.WholeCredit = true }), f, sale)
	if val(lost.CM1Paise) != -40000 {
		t.Errorf("lost parcel: cm1 %d, want -40000", val(lost.CM1Paise))
	}

	// A return gave back one of two pieces (5b5): its credit comes off the sale and its cost is back in stock.
	two := line(row(func(r *dbq.MarginLinesRow) {
		r.Quantity = 2
		r.TaxablePaise = 200000
		r.CreditTaxable = 100000
		r.ReturnedPieces = 1
	}), f, sale)
	if two.CreditPaise != 100000 || val(two.CostPaise) != 40000 || val(two.CM1Paise) != 60000 {
		t.Errorf("one of two returned: credit %d cost %d cm1 %d", two.CreditPaise, val(two.CostPaise), val(two.CM1Paise))
	}

	// A part refund with no credit note comes off CM2 before its GST; with a credit note it is never taken twice.
	f.refunds["o1"] = 11800
	part := line(row(nil), f, sale)
	if part.RefundPaise != 10000 || val(part.CM2Paise) != 48000 {
		t.Errorf("part refund: refund %d cm2 %d", part.RefundPaise, val(part.CM2Paise))
	}
	if twice := line(row(func(r *dbq.MarginLinesRow) { r.CreditTaxable = 100000; r.WholeCredit = true; r.CameBack = true }), f, sale); twice.RefundPaise != 0 {
		t.Errorf("credit note and refund both taken: %d", twice.RefundPaise)
	}
	delete(f.refunds, "o1")

	// Razorpay has not reported the fee yet: CM2 is not known, never a fee of 0.
	delete(f.fees, "o1")
	if l := line(row(nil), f, sale); l.FeePaise != nil || l.CM2Paise != nil || l.CM1Paise == nil {
		t.Errorf("fee not reported: %+v", l)
	}
	// Amazon: its fees are not read, so CM2 is not known.
	if l := line(row(func(r *dbq.MarginLinesRow) { r.Source = "amazon_order"; r.OrderID = "" }), f, sale); l.CM2Paise != nil {
		t.Errorf("amazon CM2 must be unknown: %+v", l)
	}
}

// The fee of an order with two lines is shared by value, and the totals leave out what is not known, counting it.
func TestBuildTotals(t *testing.T) {
	f := emptyFacts()
	f.costs["v1"] = []dbq.MarginVariantCostsRow{{VariantID: "v1", CostPaise: 40000, StartsOn: "2026-01-01"}}
	f.costs["v2"] = []dbq.MarginVariantCostsRow{{VariantID: "v2", CostPaise: 10000, StartsOn: "2026-01-01"}}
	f.fees["o1"] = 3000
	rows := []dbq.MarginLinesRow{
		row(func(r *dbq.MarginLinesRow) { r.InvoiceTaxable = 150000; r.InvoiceTotal = 177000 }),
		row(func(r *dbq.MarginLinesRow) {
			r.LineID, r.VariantID, r.TaxablePaise, r.InvoiceTaxable, r.InvoiceTotal = "l2", "v2", 50000, 150000, 177000
		}),
		row(func(r *dbq.MarginLinesRow) {
			r.LineID, r.VariantID, r.OrderID, r.OrderNumber = "l3", "v9", "o2", "NRV-1002"
		}),
	}
	r := build(rows, f)
	if r.Totals.SalesPaise != 150000 || r.Totals.CostPaise != 50000 || r.Totals.FeePaise != 3000 || r.Totals.CM2Paise != 97000 {
		t.Errorf("totals: %+v", r.Totals)
	}
	if r.Totals.UnknownCost != 1 || len(r.Unknown) != 1 || r.Unknown[0].VariantID != "v9" {
		t.Errorf("the line with no cost is listed apart: %+v", r.Unknown)
	}
	if len(r.Orders) != 2 || r.Orders[len(r.Orders)-1].Label != "NRV-1002" {
		t.Errorf("orders, the one with no known cost last: %+v", r.Orders)
	}
}

func TestRange(t *testing.T) {
	now := time.Date(2026, time.December, 6, 20, 0, 0, 0, time.UTC) // 7 Dec, 1:30 AM IST
	if f, to, err := Range("", "", now); err != nil || f != "2026-12-01" || to != "2026-12-07" {
		t.Errorf("this month in IST: %s %s %v", f, to, err)
	}
	for _, bad := range [][2]string{{"2026-12-09", "2026-12-01"}, {"2025-01-01", "2026-12-01"}, {"yesterday", "2026-12-01"}} {
		if _, _, err := Range(bad[0], bad[1], now); err == nil {
			t.Errorf("%v must be refused", bad)
		}
	}
}
