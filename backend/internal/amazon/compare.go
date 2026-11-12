package amazon

import (
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// StoreSize is one live size as the store shows it, the store side of the comparison.
type StoreSize = dbq.AmazonStoreSizesRow

// LookupSKU is the SKU a size is listed under on Amazon: its own Amazon SKU when set, else ours.
func LookupSKU(s StoreSize) string {
	if s.AmazonSku != nil && *s.AmazonSku != "" {
		return *s.AmazonSku
	}
	return s.Sku
}

// StoreSnapshot is the store side of one size: published, so live; the live price; an active sale with its
// window; in stock when a shopper can buy at least one.
func StoreSnapshot(s StoreSize) Snapshot {
	out := Snapshot{Title: ptr(s.ProductName), Listed: ptr(true), PricePaise: s.PricePaise, MRPPaise: s.MrpPaise, SaleKnown: true}
	if s.AmazonAsin != nil && *s.AmazonAsin != "" {
		out.ASIN = ptr(*s.AmazonAsin)
	}
	if s.PriceKind == "sale" && s.PricePaise != nil {
		out.Sale = &Sale{PricePaise: *s.PricePaise, Start: parseTime(s.PriceStartsAt), End: parseTime(s.PriceEndsAt)}
	}
	q := int(s.Available)
	out.Quantity, out.InStock = &q, ptr(q > 0)
	return out
}

// SizeLabel is the size and colour as people read them, "M, Tan", or "One size".
func SizeLabel(s StoreSize) string {
	parts := []string{}
	for _, p := range []string{s.Size, s.Colour} {
		if strings.TrimSpace(p) != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return "One size"
	}
	return strings.Join(parts, ", ")
}

// Compare matches every store size with its Amazon listing (by LookupSKU) and records what differs.
// Amazon listings with no store size are not reported: the store is the side being checked.
func Compare(sizes []StoreSize, listings map[string]Listing, now time.Time) []Item {
	out := make([]Item, 0, len(sizes))
	for _, s := range sizes {
		it := Item{
			ProductID: s.ProductID, ProductName: s.ProductName, VariantID: s.VariantID, SKU: s.Sku,
			AmazonSKU: LookupSKU(s), SizeLabel: SizeLabel(s), Store: StoreSnapshot(s), Differences: []string{},
		}
		l, ok := listings[it.AmazonSKU]
		if !ok {
			it.State = NotOnAmazon
			out = append(out, it)
			continue
		}
		amz := l.Snapshot(now)
		it.Amazon = &amz
		it.Differences = Differences(it.Store, amz)
		it.State = Match
		if len(it.Differences) > 0 {
			it.State = Differs
		}
		out = append(out, it)
	}
	return out
}

// parseTime reads the UTC text the query gives ("" for none).
func parseTime(s string) *time.Time {
	if s == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil
	}
	return &t
}
