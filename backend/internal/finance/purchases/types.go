// Package purchases keeps purchase orders (Phase 12a): an order to a vendor for pieces of some sizes, at a price a piece
// before GST, by an expected day, optionally filling one pre-order batch. Every action is a service method with its
// permission and audit inside, so the MCP server (Phase 18) can call it as the screens do.
// Plan: norave-workspace/08-strategy/tech/PHASE-12-SOURCING-PLAN.md.
package purchases

import (
	"fmt"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
)

// States of a purchase order.
const (
	StateDraft       = "draft"
	StateOrdered     = "ordered"
	StateReceived    = "received"
	StateClosedShort = "closed_short"
	StateCancelled   = "cancelled"
)

// Limits on what is typed.
const (
	maxLines    = 200
	maxQuantity = 10000
	// MaxPricePaise is ₹10 lakh a piece, far beyond anything NORAVÉ buys.
	MaxPricePaise = 100_000_000
	maxNote       = 500
	maxReason     = 300
)

// Actor is who is asking.
type Actor struct {
	ID      string
	Name    string
	Role    string
	Partner bool
}

// LineInput is one size on a PO as typed.
type LineInput struct {
	VariantID  string `json:"variant_id" validate:"max=40"`
	Quantity   int    `json:"quantity" validate:"min=0,max=1000000"`
	PricePaise int64  `json:"price_paise"`
}

// Input is a PO as typed. Version is the one the editor read (0 for a new one).
type Input struct {
	Version    int         `json:"version" validate:"min=0,max=1000000"`
	VendorID   string      `json:"vendor_id" validate:"max=40"`
	BatchID    string      `json:"batch_id" validate:"max=40"`
	ExpectedOn string      `json:"expected_on" validate:"max=10"`
	Note       string      `json:"note" validate:"max=3000"`
	Lines      []LineInput `json:"lines" validate:"max=500"`
}

// Line is one size on a PO. PricePaise is nil for a person who may not see purchase costs.
type Line struct {
	VariantID   string `json:"variant_id"`
	ProductID   string `json:"product_id"`
	ProductName string `json:"product_name"`
	SKU         string `json:"sku"`
	Size        string `json:"size"`
	Colour      string `json:"colour"`
	Quantity    int    `json:"quantity"`
	PricePaise  *int64 `json:"price_paise"`
	// Received is how many pieces of it came in (12b1).
	Received int `json:"received"`
	// LandedPaise is its price a piece with the order's freight and packing spread in (12b2); nil without costs.view.
	LandedPaise *int64 `json:"landed_paise"`
}

// Paid is one expense that names the order (12b2).
type Paid struct {
	ID         string `json:"id"`
	Day        string `json:"day"`
	VendorName string `json:"vendor_name"`
	// Part is "goods" or "extra" (freight and packing).
	Part       string `json:"part"`
	TotalPaise int64  `json:"total_paise"`
}

// Money is what was paid against an order (12b2): the goods as paid (with GST), and what freight and packing cost (before
// GST when that GST is claimed back, else the whole bill), with each expense.
type Money struct {
	GoodsPaise  int64  `json:"goods_paise"`
	ExtrasPaise int64  `json:"extras_paise"`
	Expenses    []Paid `json:"expenses"`
}

// PO is one purchase order in full.
type PO struct {
	ID           string `json:"id"`
	Number       string `json:"number"`
	State        string `json:"state"`
	VendorID     string `json:"vendor_id"`
	VendorName   string `json:"vendor_name"`
	VendorActive bool   `json:"vendor_active"`
	// BIS is the maker's BIS line today (12d).
	BIS           *catalog.BIS `json:"bis"`
	BatchID       string       `json:"batch_id"`
	BatchLabel    string       `json:"batch_label"`
	ExpectedOn    string       `json:"expected_on"`
	Late          bool         `json:"late"`
	Note          string       `json:"note"`
	OrderedAt     *time.Time   `json:"ordered_at"`
	OrderedByName string       `json:"ordered_by_name"`
	EndReason     string       `json:"end_reason"`
	EndedAt       *time.Time   `json:"ended_at"`
	EndedByName   string       `json:"ended_by_name"`
	Version       int          `json:"version"`
	CreatedByName string       `json:"created_by_name"`
	CreatedAt     time.Time    `json:"created_at"`
	UpdatedByName string       `json:"updated_by_name"`
	UpdatedAt     time.Time    `json:"updated_at"`
	Lines         []Line       `json:"lines"`
	Pieces        int          `json:"pieces"`
	Received      int          `json:"received"`
	ValuePaise    *int64       `json:"value_paise"`
	// Money is what was paid against it (12b2); nil without costs.view.
	Money *Money `json:"money"`
	// CanReceive says the person asking may bring its pieces into stock (12b1).
	CanReceive bool `json:"can_receive"`
	// CanManage says the person asking may change, order and cancel it.
	CanManage bool `json:"can_manage"`
	// EwayIncoming: the maker has no GSTIN and the goods are over the e-way bill limit, so NORAVÉ, the registered
	// buyer, makes the e-way bill for them coming in (13e).
	EwayIncoming bool `json:"eway_incoming"`
}

// Row is one PO in the list.
type Row struct {
	ID         string `json:"id"`
	Number     string `json:"number"`
	State      string `json:"state"`
	VendorName string `json:"vendor_name"`
	BatchLabel string `json:"batch_label"`
	ExpectedOn string `json:"expected_on"`
	Late       bool   `json:"late"`
	Lines      int    `json:"lines"`
	Pieces     int    `json:"pieces"`
	ValuePaise *int64 `json:"value_paise"`
}

// List is a page of POs. Amounts says whether prices are shown; CanManage whether New purchase order is offered.
type List struct {
	Items     []Row `json:"items"`
	Total     int   `json:"total"`
	Amounts   bool  `json:"amounts"`
	CanManage bool  `json:"can_manage"`
}

// Filter is the list's settings.
type Filter struct {
	State    string
	VendorID string
	Q        string
	Page     int
	Size     int
}

// VendorPick is an active vendor the form picks from.
type VendorPick struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// BatchPick is a batch a PO may fill.
type BatchPick struct {
	ID        string `json:"id"`
	ProductID string `json:"product_id"`
	Label     string `json:"label"`
	State     string `json:"state"`
}

// SizePick is a size a PO may order.
type SizePick struct {
	VariantID   string `json:"variant_id"`
	ProductID   string `json:"product_id"`
	ProductName string `json:"product_name"`
	SKU         string `json:"sku"`
	Size        string `json:"size"`
	Colour      string `json:"colour"`
	// Orderable is false for a size archived since a draft named it: it stays on that draft but is offered nowhere else.
	Orderable bool `json:"orderable"`
	// StartPricePaise is the price a new line starts at (the size's last PO price, else its purchase cost), nil when none.
	StartPricePaise *int64 `json:"start_price_paise"`
	CostVendorID    string `json:"cost_vendor_id"`
}

// Form is what the PO sheet picks from.
type Form struct {
	Vendors []VendorPick `json:"vendors"`
	Batches []BatchPick  `json:"batches"`
	Sizes   []SizePick   `json:"sizes"`
}

// Number is a PO's number as people write it: PO-0007.
func Number(n int32) string { return fmt.Sprintf("PO-%04d", n) }

// numberOf reads "PO-0007", "po 7" or "7" as 7, or 0 when it is not a PO number.
func numberOf(q string) int32 {
	t := strings.TrimSpace(strings.ToUpper(q))
	t = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(t, "PO"), "-"))
	if t == "" || len(t) > 7 {
		return 0
	}
	var n int32
	for _, r := range t {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + r - '0'
	}
	return n
}

// today is the day in IST.
func today(now time.Time) time.Time {
	t := now.In(gst.IST)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, gst.IST)
}

// late says an ordered PO's expected day has gone by.
func late(state, expectedOn string, now time.Time) bool {
	if state != StateOrdered || expectedOn == "" {
		return false
	}
	d, err := time.ParseInLocation(time.DateOnly, expectedOn, gst.IST)
	return err == nil && d.Before(today(now))
}

// clean checks a typed PO and returns it tidied, with the problem per field. The vendor, the batch and the sizes are
// checked against the database in the service. kept is the ready day a draft already had: a day gone by is refused only
// when it is newly typed, so a draft left a while still saves (ordering asks for a day to come).
func clean(in Input, kept string, now time.Time) (Input, map[string]string) {
	bad := map[string]string{}
	out := in
	out.VendorID = strings.TrimSpace(strings.ToLower(in.VendorID))
	out.BatchID = strings.TrimSpace(strings.ToLower(in.BatchID))
	out.Note = strings.TrimSpace(in.Note)
	if !auth.IsUUID(out.VendorID) {
		bad["vendor_id"] = "Choose the vendor."
	}
	if out.BatchID != "" && !auth.IsUUID(out.BatchID) {
		bad["batch_id"] = "Choose a batch from the list, or none."
	}
	if in.ExpectedOn != "" {
		d, err := time.ParseInLocation(time.DateOnly, in.ExpectedOn, gst.IST)
		switch {
		case err != nil:
			bad["expected_on"] = "Choose the day the maker said it will be ready."
		case d.Before(today(now)) && in.ExpectedOn != kept:
			bad["expected_on"] = "That day has gone by. Choose the day the maker says now."
		}
	}
	if len([]rune(out.Note)) > maxNote {
		bad["note"] = fmt.Sprintf("Keep it to %d letters.", maxNote)
	}
	switch {
	case len(in.Lines) == 0:
		bad["lines"] = "Add at least one size."
	case len(in.Lines) > maxLines:
		bad["lines"] = fmt.Sprintf("One purchase order holds up to %d sizes. Split it in two.", maxLines)
	}
	seen := map[string]bool{}
	out.Lines = make([]LineInput, 0, len(in.Lines))
	for i, l := range in.Lines {
		id := strings.TrimSpace(strings.ToLower(l.VariantID))
		key := fmt.Sprintf("lines.%d", i)
		switch {
		case !auth.IsUUID(id):
			bad[key] = "Choose a size from the list."
		case seen[id]:
			bad[key] = "This size is on the order twice. Keep one line for it."
		case l.Quantity < 1 || l.Quantity > maxQuantity:
			bad[key] = fmt.Sprintf("Order 1 to %d pieces.", maxQuantity)
		case l.PricePaise < 0 || l.PricePaise > MaxPricePaise:
			bad[key] = "Give the price a piece before GST, or 0."
		}
		seen[id] = true
		out.Lines = append(out.Lines, LineInput{VariantID: id, Quantity: l.Quantity, PricePaise: l.PricePaise})
	}
	return out, bad
}

// landedCost spreads an order's freight and packing (extras, paise) over its lines by each line's value, and answers each
// line's price a piece with its share in (12b2). A line's pieces are what came in once anything has, else what was
// ordered, so the cost lands on the pieces that are really here. Lines with no price share by pieces instead. Shares are
// whole paise: the last line takes what rounding leaves, so the shares always add up to the extras.
func landedCost(prices []int64, pieces []int, extras int64) []int64 {
	out := make([]int64, len(prices))
	var weight int64
	for i, p := range prices {
		weight += p * int64(pieces[i])
	}
	byPieces := weight == 0
	if byPieces {
		for _, n := range pieces {
			weight += int64(n)
		}
	}
	var given int64
	last := -1
	for i := range prices {
		if pieces[i] > 0 {
			last = i
		}
	}
	for i, p := range prices {
		out[i] = p
		if extras <= 0 || weight == 0 || pieces[i] == 0 {
			continue
		}
		w := p * int64(pieces[i])
		if byPieces {
			w = int64(pieces[i])
		}
		share := extras * w / weight
		if i == last {
			share = extras - given
		}
		given += share
		out[i] = p + (share+int64(pieces[i])/2)/int64(pieces[i])
	}
	return out
}

// LowSize is a ready to ship size at or under its low stock line (12c).
type LowSize struct {
	VariantID   string `json:"variant_id"`
	ProductID   string `json:"product_id"`
	ProductName string `json:"product_name"`
	SKU         string `json:"sku"`
	Size        string `json:"size"`
	Colour      string `json:"colour"`
	// Available is what is free to sell now; Line is the size's low stock line, the one the store's "few left" uses.
	Available int `json:"available"`
	Line      int `json:"line"`
	Sold30    int `json:"sold_30"`
	OnOrder   int `json:"on_order"`
	// Suggest is how many more bring it back above its line once what is on order is in; 0 when that already does.
	Suggest int `json:"suggest"`
	// The maker of its last order (else of its purchase cost), when that vendor is on; empty otherwise.
	VendorID   string `json:"vendor_id"`
	VendorName string `json:"vendor_name"`
	// The price a new line starts at, only for people who see prices; nil when none is known.
	StartPricePaise *int64 `json:"start_price_paise"`
}

// RunningLow is every size running low, one maker's together, and whether this person may order more.
type RunningLow struct {
	Items    []LowSize `json:"items"`
	CanOrder bool      `json:"can_order"`
}

// suggest is how many pieces bring a size back above its line once what is on order comes in, never below 0.
func suggest(available, line, onOrder int) int {
	return max(line+1-available-onOrder, 0)
}
