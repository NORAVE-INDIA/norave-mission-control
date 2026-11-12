// Package amazon compares what the NORAVE store shows with the Amazon India listing of the same size, from an
// uploaded Seller Central report or the Selling Partner API. It only reads Amazon; it never changes a listing.
package amazon

import "time"

// Sale is a sale price and its window. A nil End means open ended.
type Sale struct {
	PricePaise int64      `json:"price_paise"`
	Start      *time.Time `json:"start,omitempty"`
	End        *time.Time `json:"end,omitempty"`
}

// Snapshot is one side of one size at the moment of a check. A nil field means the source did not say, which
// is never counted as a difference.
type Snapshot struct {
	Title      *string `json:"title,omitempty"`
	ASIN       *string `json:"asin,omitempty"`
	Listed     *bool   `json:"listed,omitempty"`      // live and buyable
	PricePaise *int64  `json:"price_paise,omitempty"` // what a shopper pays now
	MRPPaise   *int64  `json:"mrp_paise,omitempty"`
	SaleKnown  bool    `json:"sale_known"` // false when the source does not report sales
	Sale       *Sale   `json:"sale,omitempty"`
	InStock    *bool   `json:"in_stock,omitempty"`
	Quantity   *int    `json:"quantity,omitempty"`
}

// Listing is one Amazon listing as read from a report or the API, before it becomes a Snapshot.
type Listing struct {
	SKU      string
	ASIN     string
	Title    string
	Listed   *bool
	OurPrice *int64 // the regular price
	MRP      *int64
	// SaleKnown is true when the source reports sales at all; Sale is then the sale it has, or nil for none.
	SaleKnown bool
	Sale      *Sale
	Quantity  *int
}

// Snapshot turns a listing into Amazon's side of the comparison at the moment now.
func (l Listing) Snapshot(now time.Time) Snapshot {
	s := Snapshot{Listed: l.Listed, MRPPaise: l.MRP, SaleKnown: l.SaleKnown, Quantity: l.Quantity}
	if l.Title != "" {
		s.Title = ptr(l.Title)
	}
	if l.ASIN != "" {
		s.ASIN = ptr(l.ASIN)
	}
	price := l.OurPrice
	if l.SaleKnown && l.Sale != nil && active(*l.Sale, now) {
		s.Sale = l.Sale
		price = ptr(l.Sale.PricePaise)
	}
	s.PricePaise = price
	if l.Quantity != nil {
		s.InStock = ptr(*l.Quantity > 0)
	}
	return s
}

// active reports whether a sale is on at now.
func active(s Sale, now time.Time) bool {
	return (s.Start == nil || !now.Before(*s.Start)) && (s.End == nil || now.Before(*s.End))
}

// State is what a check found for one size.
type State string

// The three states of a size.
const (
	Match       State = "match"
	Differs     State = "differs"
	NotOnAmazon State = "not_on_amazon"
)

// Item is the result for one size.
type Item struct {
	ProductID   string
	ProductName string
	VariantID   string
	SKU         string // ours
	AmazonSKU   string // the SKU looked up on Amazon
	SizeLabel   string
	State       State
	Store       Snapshot
	Amazon      *Snapshot // nil when the size is not on Amazon
	Differences []string  // field keys
}

func ptr[T any](v T) *T { return &v }
