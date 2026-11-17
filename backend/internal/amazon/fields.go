package amazon

import (
	"strconv"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
)

// Field is one line of the comparison. Show returns the text people read and false when the side did not say.
// Lines that do not count are shown side by side but never make a size "differs".
type Field struct {
	Key    string
	Label  string
	Counts bool
	Show   func(Snapshot) (string, bool)
}

// Fields is the one table of what is compared, in the order the screen shows it. A new check is one line here.
var Fields = []Field{
	{Key: "price", Label: "Price a shopper pays", Counts: true, Show: func(s Snapshot) (string, bool) { return money(s.PricePaise) }},
	{Key: "mrp", Label: "MRP", Counts: true, Show: func(s Snapshot) (string, bool) { return money(s.MRPPaise) }},
	{Key: "discount", Label: "Discount", Counts: true, Show: discount},
	{Key: "sale", Label: "Sale price", Counts: true, Show: sale},
	// Amazon keeps sale dates as plain days and the store as exact times, so the end is shown, not counted.
	{Key: "sale_ends", Label: "Sale ends", Counts: false, Show: saleEnds},
	{Key: "in_stock", Label: "Stock", Counts: true, Show: func(s Snapshot) (string, bool) {
		return yesNo(s.InStock, "In stock", "Out of stock")
	}},
	{Key: "listed", Label: "Live and buyable", Counts: true, Show: func(s Snapshot) (string, bool) {
		return yesNo(s.Listed, "Live", "Not buyable")
	}},
	// Amazon titles are long on purpose (search words), so the title is shown but never counted.
	{Key: "title", Label: "Title", Counts: false, Show: func(s Snapshot) (string, bool) { return text(s.Title) }},
	{Key: "asin", Label: "ASIN", Counts: false, Show: func(s Snapshot) (string, bool) { return text(s.ASIN) }},
}

// FieldByKey returns the field with this key.
func FieldByKey(key string) (Field, bool) {
	for _, f := range Fields {
		if f.Key == key {
			return f, true
		}
	}
	return Field{}, false
}

// Differences lists the counting fields both sides report and show differently.
func Differences(store, amz Snapshot) []string {
	out := []string{}
	for _, f := range Fields {
		if !f.Counts {
			continue
		}
		a, aok := f.Show(store)
		b, bok := f.Show(amz)
		if aok && bok && a != b {
			out = append(out, f.Key)
		}
	}
	return out
}

func money(p *int64) (string, bool) {
	if p == nil {
		return "", false
	}
	return catalog.FormatRupees(*p), true
}

func text(p *string) (string, bool) {
	if p == nil {
		return "", false
	}
	return *p, true
}

func yesNo(p *bool, yes, no string) (string, bool) {
	if p == nil {
		return "", false
	}
	if *p {
		return yes, true
	}
	return no, true
}

// discount is the saving on the MRP in whole percent, the way a shopper sees it.
func discount(s Snapshot) (string, bool) {
	if s.PricePaise == nil || s.MRPPaise == nil || *s.MRPPaise <= 0 {
		return "", false
	}
	off := *s.MRPPaise - *s.PricePaise
	if off <= 0 {
		return "No discount", true
	}
	pct := (off*100 + *s.MRPPaise/2) / *s.MRPPaise
	return strconv.FormatInt(pct, 10) + "% off", true
}

// sale reads "₹1,299", or "No sale" when the source reports sales and none is on.
func sale(s Snapshot) (string, bool) {
	if !s.SaleKnown {
		return "", false
	}
	if s.Sale == nil {
		return "No sale", true
	}
	return catalog.FormatRupees(s.Sale.PricePaise), true
}

func saleEnds(s Snapshot) (string, bool) {
	if !s.SaleKnown || s.Sale == nil {
		return "", false
	}
	if s.Sale.End == nil {
		return "No end date", true
	}
	return day(*s.Sale.End), true
}

// ist is IST (UTC+5:30), which every date on the screen uses.
var ist = time.FixedZone("IST", 5*3600+1800)

func day(t time.Time) string { return t.In(ist).Format("2 Jan 2006") }
