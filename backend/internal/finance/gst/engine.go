package gst

import (
	"errors"
	"fmt"
	"sort"
)

// The GST engine (S6d): works out the tax on each invoice line from a price that already includes GST. Pure Go,
// no database. Amounts are whole paise and rates are basis points (500 is 5 percent).

// Rates GST allows on goods, in basis points.
var allowedRates = map[int]bool{0: true, 300: true, 500: true, 1200: true, 1800: true, 2800: true}

// ValidRate reports whether bp is a GST rate.
func ValidRate(bp int) bool { return allowedRates[bp] }

// RateRule is a product's GST rate: one rate, or a lower rate up to a price limit per piece and a higher rate
// above it (footwear and clothing: 5 percent up to ₹2,500 a piece, 18 percent over).
type RateRule struct {
	BaseBP         int    `json:"base_bp"`
	OverBP         *int   `json:"over_bp,omitempty"`
	BandLimitPaise *int64 `json:"band_limit_paise,omitempty"`
}

// Line is one row of an invoice as the engine sees it.
type Line struct {
	PricePaise    int64    // one piece, GST included, before the discount
	Quantity      int      // pieces
	DiscountPaise int64    // off the whole line, GST included
	Rate          RateRule // the product's rate rule
}

// LineTax is what the engine works out for one line.
type LineTax struct {
	GrossPaise   int64 `json:"gross_paise"`   // price x quantity minus discount, GST included
	RateBP       int   `json:"rate_bp"`       // the rate that applied
	TaxablePaise int64 `json:"taxable_paise"` // the value before GST
	CGSTPaise    int64 `json:"cgst_paise"`
	SGSTPaise    int64 `json:"sgst_paise"`
	IGSTPaise    int64 `json:"igst_paise"`
}

// Totals adds up the lines.
type Totals struct {
	TaxablePaise int64 `json:"taxable_paise"`
	CGSTPaise    int64 `json:"cgst_paise"`
	SGSTPaise    int64 `json:"sgst_paise"`
	IGSTPaise    int64 `json:"igst_paise"`
	TotalPaise   int64 `json:"total_paise"`
}

// Result is the whole invoice worked out.
type Result struct {
	Interstate bool      `json:"interstate"` // IGST (another state) instead of CGST plus SGST
	Lines      []LineTax `json:"lines"`
	Totals     Totals    `json:"totals"`
}

// Limits that keep every sum far inside int64.
const (
	MaxQuantity   = 10000
	MaxPricePaise = 100_000_000 // ₹10,00,000 a piece
)

// Engine errors, worded for the person filling the invoice.
var (
	ErrQuantity = errors.New("enter a quantity from 1 to 10,000")
	ErrPrice    = errors.New("enter a price above zero, up to ₹10,00,000")
	ErrDiscount = errors.New("the discount cannot be more than the line")
	ErrRate     = errors.New("choose the GST rate for this line")
)

// LineError says which line is wrong.
type LineError struct {
	Index int
	Err   error
}

func (e *LineError) Error() string { return fmt.Sprintf("line %d: %v", e.Index+1, e.Err) }
func (e *LineError) Unwrap() error { return e.Err }

// Interstate reports whether a sale from sellerState to placeOfSupply is between states (IGST).
func Interstate(sellerState, placeOfSupply string) bool { return sellerState != placeOfSupply }

// pickRate chooses the rate for a line: the higher rate applies when the value before GST, per piece, is over the
// limit. The check uses whole line totals so nothing is rounded before the comparison.
func pickRate(r RateRule, gross int64, qty int) int {
	if r.OverBP == nil || r.BandLimitPaise == nil {
		return r.BaseBP
	}
	// taxable at the base rate > limit x qty, without division: gross x 10000 > limit x qty x (10000 + base)
	if gross*10000 > *r.BandLimitPaise*int64(qty)*int64(10000+r.BaseBP) {
		return *r.OverBP
	}
	return r.BaseBP
}

// taxableOf takes GST out of an inclusive amount, rounded to the nearest paisa (half up).
func taxableOf(gross int64, rateBP int) int64 {
	den := int64(10000 + rateBP)
	return (gross*10000*2 + den) / (den * 2)
}

func checkLine(l Line) error {
	switch {
	case l.Quantity < 1 || l.Quantity > MaxQuantity:
		return ErrQuantity
	case l.PricePaise <= 0 || l.PricePaise > MaxPricePaise:
		return ErrPrice
	case l.DiscountPaise < 0 || l.DiscountPaise > l.PricePaise*int64(l.Quantity):
		return ErrDiscount
	case !ValidRate(l.Rate.BaseBP):
		return ErrRate
	case (l.Rate.OverBP == nil) != (l.Rate.BandLimitPaise == nil):
		return ErrRate
	case l.Rate.OverBP != nil && (!ValidRate(*l.Rate.OverBP) || *l.Rate.BandLimitPaise <= 0 || *l.Rate.BandLimitPaise > MaxPricePaise):
		return ErrRate
	}
	return nil
}

// Compute works out every line and the totals. Inside one state the tax is split into CGST and SGST, with the odd
// paisa going to SGST; between states it is all IGST.
func Compute(lines []Line, sellerState, placeOfSupply string) (Result, error) {
	out := Result{Interstate: Interstate(sellerState, placeOfSupply), Lines: make([]LineTax, 0, len(lines))}
	for i, l := range lines {
		if err := checkLine(l); err != nil {
			return Result{}, &LineError{Index: i, Err: err}
		}
		gross := l.PricePaise*int64(l.Quantity) - l.DiscountPaise
		rate := pickRate(l.Rate, gross, l.Quantity)
		taxable := taxableOf(gross, rate)
		tax := gross - taxable
		lt := LineTax{GrossPaise: gross, RateBP: rate, TaxablePaise: taxable}
		if out.Interstate {
			lt.IGSTPaise = tax
		} else {
			lt.CGSTPaise = tax / 2
			lt.SGSTPaise = tax - lt.CGSTPaise
		}
		out.Lines = append(out.Lines, lt)
		out.Totals.TaxablePaise += lt.TaxablePaise
		out.Totals.CGSTPaise += lt.CGSTPaise
		out.Totals.SGSTPaise += lt.SGSTPaise
		out.Totals.IGSTPaise += lt.IGSTPaise
		out.Totals.TotalPaise += gross
	}
	return out, nil
}

// HSNRow is one row of the tax summary printed under the lines: all lines with the same HSN code and rate.
type HSNRow struct {
	HSN          string `json:"hsn"`
	RateBP       int    `json:"rate_bp"`
	TaxablePaise int64  `json:"taxable_paise"`
	CGSTPaise    int64  `json:"cgst_paise"`
	SGSTPaise    int64  `json:"sgst_paise"`
	IGSTPaise    int64  `json:"igst_paise"`
}

// SummaryByHSN groups worked out lines by HSN code and rate, in HSN then rate order. hsn[i] belongs to taxes[i].
func SummaryByHSN(hsn []string, taxes []LineTax) []HSNRow {
	type key struct {
		hsn  string
		rate int
	}
	rows := map[key]*HSNRow{}
	for i, t := range taxes {
		k := key{hsn[i], t.RateBP}
		r := rows[k]
		if r == nil {
			r = &HSNRow{HSN: k.hsn, RateBP: k.rate}
			rows[k] = r
		}
		r.TaxablePaise += t.TaxablePaise
		r.CGSTPaise += t.CGSTPaise
		r.SGSTPaise += t.SGSTPaise
		r.IGSTPaise += t.IGSTPaise
	}
	out := make([]HSNRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].HSN != out[j].HSN {
			return out[i].HSN < out[j].HSN
		}
		return out[i].RateBP < out[j].RateBP
	})
	return out
}
