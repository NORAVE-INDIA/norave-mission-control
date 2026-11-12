package catalog

import (
	"net/http"
	"slices"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// Price kinds.
const (
	KindRegular = "regular"
	KindSale    = "sale"
)

// pastGrace is how far in the past a start may be, so a form left open for a moment still works.
const pastGrace = time.Minute

// PriceRow is one row of a variant's price history that is not cancelled.
type PriceRow struct {
	ID     string
	Kind   string
	Price  int64
	MRP    int64
	Starts time.Time
	Ends   *time.Time // nil means open ended
}

// overlaps reports whether two windows share any time. A nil end is open ended, and windows that only touch
// (one ends exactly when the other starts) do not overlap.
func overlaps(aStart time.Time, aEnd *time.Time, bStart time.Time, bEnd *time.Time) bool {
	return (aEnd == nil || bStart.Before(*aEnd)) && (bEnd == nil || aStart.Before(*bEnd))
}

func (r PriceRow) covers(at time.Time) bool {
	return !r.Starts.After(at) && (r.Ends == nil || at.Before(*r.Ends))
}

// EffectivePrice is the row in force at a moment: a sale covering it wins, else the regular row that started
// last. It returns nil when no price is in force. The database function catalog.effective_price follows the
// same rule (a test compares them).
func EffectivePrice(rows []PriceRow, at time.Time) *PriceRow {
	var best *PriceRow
	for i := range rows {
		r := &rows[i]
		if !r.covers(at) {
			continue
		}
		if best == nil || (r.Kind == KindSale && best.Kind != KindSale) ||
			(r.Kind == best.Kind && r.Starts.After(best.Starts)) {
			best = r
		}
	}
	return best
}

// NextChange is the earliest row that starts after a moment.
func NextChange(rows []PriceRow, at time.Time) *PriceRow {
	var best *PriceRow
	for i := range rows {
		r := &rows[i]
		if r.Starts.After(at) && (best == nil || r.Starts.Before(best.Starts)) {
			best = r
		}
	}
	return best
}

// PriceInput is a price a person wants to set.
type PriceInput struct {
	Kind  string
	Price int64
	MRP   int64 // regular only, the server fills it for a sale
	Start time.Time
	End   *time.Time // sale only
}

// PricePlan says what a valid price write does.
type PricePlan struct {
	MRP          int64     // the MRP to store (for a sale, the regular price's)
	CloseID      string    // the open regular row to end at Start, or ""
	FirstRegular bool      // no earlier regular row exists
	Start        time.Time // always set
}

// RuleError is a price rule that was broken. Problem turns it into the answer a person sees.
type RuleError struct {
	Status  int
	Code    string
	Message string
	Field   string
}

func (e *RuleError) Error() string { return e.Code + ": " + e.Message }

// Problem converts the rule error for the HTTP layer.
func (e *RuleError) Problem() *httpapi.Problem {
	p := &httpapi.Problem{Status: e.Status, Code: e.Code, Message: e.Message}
	if e.Field != "" {
		p.Fields = map[string]string{e.Field: e.Message}
	}
	return p
}

func rule(code, field, message string) *RuleError {
	return &RuleError{Status: http.StatusUnprocessableEntity, Code: code, Message: message, Field: field}
}

// PlanPrice checks a new price against the variant's rows (not cancelled, any order) and says what to do.
// The caller holds the variant row lock, so the rows cannot change meanwhile.
func PlanPrice(rows []PriceRow, in PriceInput, now time.Time) (PricePlan, *RuleError) {
	if in.Price > MaxPriceInPaise || in.MRP > MaxPriceInPaise {
		return PricePlan{}, rule("PRICE_TOO_HIGH", "price_paise", "The highest price is Rs 10,00,000.")
	}
	if in.Start.Before(now.Add(-pastGrace)) {
		return PricePlan{}, rule("PRICE_IN_PAST", "starts_at", "The start cannot be in the past.")
	}
	sorted := slices.Clone(rows)
	slices.SortFunc(sorted, func(a, b PriceRow) int { return a.Starts.Compare(b.Starts) })
	if in.Kind == KindSale {
		return planSale(sorted, in, now)
	}
	return planRegular(sorted, in)
}

func planRegular(rows []PriceRow, in PriceInput) (PricePlan, *RuleError) {
	if in.Price > in.MRP {
		return PricePlan{}, rule("PRICE_ABOVE_MRP", "price_paise", "The price cannot be above the MRP.")
	}
	plan := PricePlan{MRP: in.MRP, Start: in.Start, FirstRegular: true}
	for _, r := range rows {
		if r.Kind == KindRegular {
			plan.FirstRegular = false
			if r.Ends == nil {
				if !r.Starts.Before(in.Start) {
					return PricePlan{}, rule("PRICE_OVERLAP", "starts_at", "A price change is already scheduled at or after that time. Cancel it first.")
				}
				plan.CloseID = r.ID
			}
		}
	}
	// The new price runs from its start with no end, so it overlaps every sale that has not ended by then.
	for _, r := range rows {
		if r.Kind == KindSale && overlaps(r.Starts, r.Ends, in.Start, nil) && r.Price >= in.Price {
			return PricePlan{}, rule("SALE_NOT_BELOW_PRICE", "price_paise", "A sale is running or planned at or above this price. End or change the sale first.")
		}
	}
	return plan, nil
}

func planSale(rows []PriceRow, in PriceInput, now time.Time) (PricePlan, *RuleError) {
	if in.End == nil || !in.End.After(now) {
		return PricePlan{}, rule("PRICE_IN_PAST", "ends_at", "A sale must end in the future.")
	}
	if !in.End.After(in.Start) {
		return PricePlan{}, rule("PRICE_IN_PAST", "ends_at", "The sale must end after it starts.")
	}
	var regular []PriceRow
	for _, r := range rows {
		if r.Kind == KindRegular {
			regular = append(regular, r)
		}
	}
	base := EffectivePrice(regular, in.Start)
	if base == nil {
		return PricePlan{}, rule("NO_REGULAR_PRICE", "price_paise", "Set a regular price before starting a sale.")
	}
	// The sale must be below every regular price that runs at any time during the sale, not only the first.
	for _, r := range regular {
		if overlaps(r.Starts, r.Ends, in.Start, in.End) && in.Price >= r.Price {
			return PricePlan{}, rule("SALE_NOT_BELOW_PRICE", "price_paise", "The sale price must be below the regular price.")
		}
	}
	for _, r := range rows {
		if r.Kind == KindSale && overlaps(r.Starts, r.Ends, in.Start, in.End) {
			return PricePlan{}, rule("SALE_OVERLAP", "starts_at", "Another sale already covers part of that time.")
		}
	}
	return PricePlan{MRP: base.MRP, Start: in.Start}, nil
}

// PreviousRegular is the regular row that a cancelled scheduled regular row had closed: the one whose end
// is exactly where the cancelled row started. It returns "" when there is none.
func PreviousRegular(rows []PriceRow, cancelled PriceRow) string {
	for _, r := range rows {
		if r.Kind == KindRegular && r.ID != cancelled.ID && r.Ends != nil && r.Ends.Equal(cancelled.Starts) {
			return r.ID
		}
	}
	return ""
}

// NextRegularStart is where the regular price that ran before a cancelled scheduled one should end now: the
// start of the next regular row that is still there, or nil when none is, which leaves it open ended.
func NextRegularStart(rows []PriceRow, cancelled PriceRow) *time.Time {
	var next *time.Time
	for _, r := range rows {
		if r.Kind == KindRegular && r.ID != cancelled.ID && r.Starts.After(cancelled.Starts) && (next == nil || r.Starts.Before(*next)) {
			s := r.Starts
			next = &s
		}
	}
	return next
}

// PriceStatus is where a history row stands at a moment: scheduled, current, ended or cancelled.
func PriceStatus(starts time.Time, ends, cancelled *time.Time, at time.Time) string {
	switch {
	case cancelled != nil:
		return "cancelled"
	case starts.After(at):
		return "scheduled"
	case ends != nil && !ends.After(at):
		return "ended"
	}
	return "current"
}
