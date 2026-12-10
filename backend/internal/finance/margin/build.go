package margin

import (
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// facts are what the lines need besides themselves, read once for the whole report.
type facts struct {
	fees    map[string]int64                       // order: Razorpay's fee before its GST
	refunds map[string]int64                       // order: money given back, GST included
	batches map[string]dbq.MarginBatchOrdersRow    // batch: its purchase order, typed cost and pieces
	landed  map[string]map[string]int64            // purchase order: size: landed cost a piece
	sent    map[string][]dbq.MarginSentOrdersRow   // size: the orders sent that hold it, oldest first
	costs   map[string][]dbq.MarginVariantCostsRow // size: its purchase costs with their days
}

func day(s string) pgtype.Date {
	t, _ := time.ParseInLocation(time.DateOnly, s, ist)
	return pgtype.Date{Time: t, Valid: true}
}

// share is part of whole falling to a line worth `of` out of `total`, in whole paise.
func share(part, of, total int64) int64 {
	if total <= 0 {
		return 0
	}
	return part * of / total
}

// unitCost is what one piece of a sold line cost, and where that came from: the batch's purchase order for a pre-order,
// else the last order sent for that size on or before the sale's day, else the purchase cost in force that day, else
// the batch's cost typed at Go ahead a piece. Not known: 0, "".
func unitCost(r dbq.MarginLinesRow, f facts) (int64, string) {
	if b, ok := f.batches[r.BatchID]; ok {
		if c, ok := f.landed[b.PoID][r.VariantID]; ok && b.PoID != "" {
			return c, "batch_order"
		}
	}
	var last string
	for _, s := range f.sent[r.VariantID] {
		if s.OrderedAt.In(ist).Format(time.DateOnly) <= r.Day {
			last = s.PoID
		}
	}
	if c, ok := f.landed[last][r.VariantID]; ok && last != "" {
		return c, "last_order"
	}
	for _, c := range f.costs[r.VariantID] {
		if c.StartsOn <= r.Day && (c.EndsOn == "" || r.Day < c.EndsOn) {
			return c.CostPaise, "purchase_cost"
		}
	}
	if b, ok := f.batches[r.BatchID]; ok && b.PoID == "" && b.CostPaise > 0 && b.Pieces > 0 {
		return b.CostPaise / int64(b.Pieces), "batch_cost"
	}
	return 0, ""
}

// line works out one sold line. orderSale is the before GST value of every line on the order's invoices in the range,
// which the order's fee and refund are shared over.
func line(r dbq.MarginLinesRow, f facts, orderSale map[string]int64) Line {
	l := Line{InvoiceID: r.InvoiceID, Invoice: r.InvoiceNumber, Day: r.Day, Source: r.Source, OrderID: r.OrderID, OrderNumber: r.OrderNumber,
		BatchID: r.BatchID, VariantID: r.VariantID, ProductID: r.ProductID, Description: r.Description, SKU: r.Sku, Pieces: int(r.Quantity), SalePaise: r.TaxablePaise}
	// What credit notes took back of this line: all of it (a whole invoice credited), or the pieces returns gave back.
	l.CreditPaise = r.CreditTaxable
	if unit, from := unitCost(r, f); from != "" {
		// Pieces a settled return credited came back to us (5b5), so their cost is back in stock too.
		cost := unit * int64(r.Quantity-r.ReturnedPieces)
		// Credited in full and the parcel came back: the pieces are back in stock. Lost on the way, the cost stays.
		if (r.WholeCredit && r.CameBack) || (r.ReturnedPieces > 0 && r.ReturnedPieces >= r.Quantity) {
			cost, from = 0, "returned"
		}
		cm1 := l.SalePaise - l.CreditPaise - cost
		l.CostPaise, l.CostFrom, l.CM1Paise = &cost, from, &cm1
	}
	// A refund after packing with no credit note (part of the money, or goodwill) comes off CM2, before its GST. Never
	// both: a credit note already took the sale back.
	if refund := f.refunds[r.OrderID]; refund > 0 && r.CreditTaxable == 0 {
		before := share(refund, r.InvoiceTaxable, r.InvoiceTotal)
		l.RefundPaise = share(before, r.TaxablePaise, orderSale[r.OrderID])
	}
	switch {
	case r.Source == "amazon_order":
		// Amazon's fees are not read yet: CM2 is not known.
	case r.OrderID == "":
		zero := int64(0) // no order, no payment through Razorpay
		l.FeePaise = &zero
	default:
		if fee, ok := f.fees[r.OrderID]; ok {
			s := share(fee, r.TaxablePaise, orderSale[r.OrderID])
			l.FeePaise = &s
		}
	}
	if l.CM1Paise != nil && l.FeePaise != nil {
		cm2 := *l.CM1Paise - *l.FeePaise - l.RefundPaise
		l.CM2Paise = &cm2
	}
	return l
}

// add counts a line whose cost is known into totals.
func (t *Totals) add(l Line) {
	if l.CM1Paise == nil {
		t.UnknownCost++
		return
	}
	t.Lines++
	t.Pieces += l.Pieces
	t.SalesPaise += l.SalePaise
	t.CreditPaise += l.CreditPaise
	t.CostPaise += *l.CostPaise
	t.CM1Paise += *l.CM1Paise
	if l.CM2Paise == nil {
		t.FeeUnknown++
		return
	}
	t.FeePaise += *l.FeePaise
	t.RefundPaise += l.RefundPaise
	t.CM2Paise += *l.CM2Paise
	t.CM2Sales += l.SalePaise - l.CreditPaise
}

// groups adds lines up by key, in first seen order unless sorted later.
type groups struct {
	order []string
	by    map[string]*Group
}

func (g *groups) add(key, label, link string, l Line) {
	if key == "" {
		return
	}
	if g.by == nil {
		g.by = map[string]*Group{}
	}
	x, ok := g.by[key]
	if !ok {
		x = &Group{Key: key, Label: label, Link: link}
		g.by[key] = x
		g.order = append(g.order, key)
	}
	x.add(l)
}

func (g *groups) list() []Group {
	out := make([]Group, 0, len(g.order))
	for _, k := range g.order {
		out = append(out, *g.by[k])
	}
	return out
}

// byCM1 puts the weakest first (the ones to look at), groups with no known cost last.
func byCM1(list []Group) []Group {
	sort.SliceStable(list, func(i, j int) bool {
		if (list[i].Lines == 0) != (list[j].Lines == 0) {
			return list[j].Lines == 0
		}
		return list[i].CM1Paise < list[j].CM1Paise
	})
	return list
}

// build works the whole report out from the lines and their facts.
func build(rows []dbq.MarginLinesRow, f facts) Report {
	orderSale := map[string]int64{}
	for _, r := range rows {
		if r.OrderID != "" {
			orderSale[r.OrderID] += r.TaxablePaise
		}
	}
	out := Report{Days: []Group{}, Orders: []Group{}, Sizes: []Group{}, Batches: []Group{}, Products: []Group{}, Unknown: []Line{}}
	var days, orders, sizes, batches, products groups
	for _, r := range rows {
		l := line(r, f, orderSale)
		out.Totals.add(l)
		days.add(l.Day, l.Day, "", l)
		if l.OrderID != "" {
			orders.add(l.OrderID, l.OrderNumber, "/orders?open="+l.OrderID, l)
		} else {
			orders.add("invoice:"+l.InvoiceID, l.Invoice, "/invoices/"+l.InvoiceID, l)
		}
		sizes.add(l.VariantID, l.Description, productLink(l.ProductID), l)
		products.add(l.ProductID, r.ProductName, productLink(l.ProductID), l)
		if b, ok := f.batches[l.BatchID]; ok {
			batches.add(l.BatchID, batchLabel(b), "/batches/"+l.BatchID, l)
		}
		if l.CM1Paise == nil {
			out.Unknown = append(out.Unknown, l)
		}
	}
	out.Days = days.list()
	out.Orders = byCM1(orders.list())
	out.Sizes = byCM1(sizes.list())
	out.Batches = byCM1(batches.list())
	out.Products = byCM1(products.list())
	return out
}

// productLink opens the product at its purchase costs, where a missing cost is set.
func productLink(id string) string {
	if id == "" {
		return ""
	}
	return "/products/" + id + "#costs"
}
