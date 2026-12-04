package payouts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/integrations"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// NotPaidOutAfter is how long a captured live payment may wait for its payout before it needs a look: Razorpay
// usually pays out in a few working days; new accounts, weekends and bank holidays take longer.
const NotPaidOutAfter = 7 * 24 * time.Hour

// Item is one thing that needs a look, in plain words, with the order it is about when there is one. Key is stable
// (letters, digits and dashes) so the Blinking Dot can mark it seen per person.
type Item struct {
	Key  string `json:"key"`
	Kind string `json:"kind"` // not_ours, amount_differs, not_paid_out, payout_failed, adjustment, sync_problem
	// Type is the Razorpay row's type when the item is a row that can be marked reviewed (payment, refund, adjustment).
	Type        string    `json:"type"`
	Line        string    `json:"line"`
	At          time.Time `json:"at"`
	OrderID     string    `json:"order_id"`
	OrderNumber string    `json:"order_number"`
	EntityID    string    `json:"entity_id"`
}

var keyUnsafe = regexp.MustCompile(`[^A-Za-z0-9-]`)

// itemKey makes a news key from a kind and an id (underscores and anything else become dashes, 64 at most; only
// ASCII is left, so cutting by bytes is safe).
func itemKey(kind, id string) string {
	k := keyUnsafe.ReplaceAllString(kind+"-"+id, "-")
	if len(k) > 64 {
		k = k[:64]
	}
	return k
}

func rupees(p int64) string { return catalog.FormatRupees(p) }

func dayOf(t time.Time) string { return t.In(gst.IST).Format("2 Jan 2006") }

func whenOf(t time.Time) string { return t.In(gst.IST).Format("2 Jan, 3:04 PM") }

// NeedsLook is every live mismatch: Razorpay rows the store does not know or that differ in amount, live payments
// not paid out after NotPaidOutAfter (only up to the last sync that worked less that time, and only since the first
// live sync, so a stop in syncing never fills the list), failed payouts, adjustments nobody has reviewed, and the last
// sync's problem. Worked out on each read; the Blinking Dot reads it too.
func NeedsLook(ctx context.Context, q *dbq.Queries) ([]Item, error) {
	out := []Item{}
	st, err := q.RazorpaySync(ctx)
	if err != nil {
		return nil, fmt.Errorf("sync state: %w", err)
	}
	if st.LastProblem != "" && st.LastTryAt != nil {
		// Before any sync worked, a new day's outage is new news.
		since, line := "never-"+st.LastTryAt.In(gst.IST).Format("20060102"), st.LastProblem
		if st.LastOkAt != nil {
			since = fmt.Sprint(st.LastOkAt.Unix())
			line += " Last checked " + whenOf(*st.LastOkAt) + "."
		}
		// Keyed by the last sync that worked, so a new outage after a recovery is news again.
		out = append(out, Item{Key: itemKey("sync", since), Kind: "sync_problem", Line: line, At: *st.LastTryAt})
	}
	rows, err := q.MatchedRows(ctx, "")
	if err != nil {
		return nil, fmt.Errorf("unmatched rows: %w", err)
	}
	for _, r := range rows {
		what := map[string]string{"payment": "payment", "refund": "refund"}[r.Type]
		it := Item{Key: itemKey(r.Type, r.EntityID), Type: r.Type, At: r.CreatedAt, OrderID: r.OrderID, OrderNumber: r.OrderNumber, EntityID: r.EntityID}
		if r.StoreAmountPaise == nil {
			it.Kind = "not_ours"
			it.Line = fmt.Sprintf("A Razorpay %s of %s on %s is not one of the store's orders.", what, rupees(r.AmountPaise), dayOf(r.CreatedAt))
		} else {
			it.Kind = "amount_differs"
			it.Line = fmt.Sprintf("Razorpay's %s of %s on %s does not match the order's %s.", what, rupees(r.AmountPaise), r.OrderNumber, rupees(*r.StoreAmountPaise))
		}
		out = append(out, it)
	}
	if st.FirstLiveOkAt != nil && st.LastOkAt != nil {
		before := st.LastOkAt.Add(-NotPaidOutAfter)
		if before.After(*st.FirstLiveOkAt) {
			late, err := q.PaymentsNotPaidOut(ctx, dbq.PaymentsNotPaidOutParams{AfterAt: *st.FirstLiveOkAt, BeforeAt: before})
			if err != nil {
				return nil, fmt.Errorf("not paid out: %w", err)
			}
			for _, p := range late {
				amount := int64(0)
				if p.AmountPaise != nil {
					amount = *p.AmountPaise
				}
				at := p.CapturedAt.Time
				out = append(out, Item{Key: itemKey("late", p.ID), Kind: "not_paid_out", OrderID: p.OrderID, OrderNumber: p.OrderNumber, At: at.Add(NotPaidOutAfter),
					Line: fmt.Sprintf("%s's payment of %s, paid on %s, is not paid out yet. Razorpay usually pays out within a few working days.", p.OrderNumber, rupees(amount), dayOf(at))})
			}
		}
	}
	failed, err := q.FailedPayouts(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed payouts: %w", err)
	}
	for _, f := range failed {
		out = append(out, Item{Key: itemKey("failed", f.ID), Kind: "payout_failed", At: f.CreatedAt, EntityID: f.ID,
			Line: fmt.Sprintf("A payout of %s on %s did not reach the bank. Check the bank account in Razorpay's dashboard.", rupees(f.AmountPaise), dayOf(f.CreatedAt))})
	}
	adjs, err := q.AdjustmentsToReview(ctx)
	if err != nil {
		return nil, fmt.Errorf("adjustments: %w", err)
	}
	for _, a := range adjs {
		way := "took back"
		if a.CreditPaise > 0 {
			way = "added"
		}
		out = append(out, Item{Key: itemKey("adj", a.EntityID), Kind: "adjustment", Type: "adjustment", At: a.CreatedAt, EntityID: a.EntityID,
			Line: fmt.Sprintf("Razorpay %s %s in an adjustment on %s. Look at it in Razorpay's dashboard, then mark it reviewed.", way, rupees(a.AmountPaise), dayOf(a.CreatedAt))})
	}
	return out, nil
}

// Month is the month's tiles.
type Month struct {
	Month        string `json:"month"`
	PaidInPaise  int64  `json:"paid_in_paise"`
	FeePaise     int64  `json:"fee_paise"`
	TaxPaise     int64  `json:"tax_paise"`
	RefundsPaise int64  `json:"refunds_paise"`
}

// PayoutLine is one payout in the list.
type PayoutLine struct {
	ID          string    `json:"id"`
	AmountPaise int64     `json:"amount_paise"`
	Status      string    `json:"status"`
	UTR         string    `json:"utr"`
	PaidAt      time.Time `json:"paid_at"`
	Payments    int       `json:"payments"`
	Refunds     int       `json:"refunds"`
	FeePaise    int64     `json:"fee_paise"`
}

// Sync is when Razorpay was last read, the last problem, and which keys are saved ("live", "test" or "none").
type Sync struct {
	LastOkAt    *time.Time `json:"last_ok_at"`
	LastProblem string     `json:"last_problem"`
	Keys        string     `json:"keys"`
}

// View is the Razorpay payouts page.
type View struct {
	Month     Month        `json:"month"`
	NeedsLook []Item       `json:"needs_look"`
	Payouts   []PayoutLine `json:"payouts"`
	Sync      Sync         `json:"sync"`
}

var errForbidden = &httpapi.Problem{Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "Your role does not allow this."}

// monthBounds is a month written 2026-12 as its first instant and the next month's, in IST; this month when empty or
// unreadable.
func monthBounds(m string, now time.Time) (string, time.Time, time.Time) {
	start, err := time.ParseInLocation("2006-01", m, gst.IST)
	if err != nil {
		t := now.In(gst.IST)
		start = time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, gst.IST)
	}
	return start.Format("2006-01"), start, start.AddDate(0, 1, 0)
}

// Read answers the page for a month: its tiles and payouts, everything that needs a look, and the sync state.
func (s *Service) Read(ctx context.Context, role, month string) (View, error) {
	if !auth.Can(role, auth.PermMoneyView) {
		return View{}, errForbidden
	}
	m, from, to := monthBounds(month, s.now())
	tiles, err := s.q.PayoutMonth(ctx, dbq.PayoutMonthParams{FromAt: from, ToAt: to})
	if err != nil {
		return View{}, fmt.Errorf("month: %w", err)
	}
	out := View{Month: Month{Month: m, PaidInPaise: tiles.PaidInPaise, FeePaise: tiles.FeePaise, TaxPaise: tiles.TaxPaise, RefundsPaise: tiles.RefundsPaise},
		Payouts: []PayoutLine{}}
	if out.NeedsLook, err = NeedsLook(ctx, s.q); err != nil {
		return View{}, err
	}
	list, err := s.q.RecentPayouts(ctx, dbq.RecentPayoutsParams{FromAt: from, ToAt: to})
	if err != nil {
		return View{}, fmt.Errorf("payouts: %w", err)
	}
	for _, p := range list {
		out.Payouts = append(out.Payouts, PayoutLine{ID: p.ID, AmountPaise: p.AmountPaise, Status: p.Status, UTR: p.Utr, PaidAt: p.CreatedAt,
			Payments: int(p.Payments), Refunds: int(p.Refunds), FeePaise: p.FeePaise})
	}
	st, err := s.q.RazorpaySync(ctx)
	if err != nil {
		return View{}, fmt.Errorf("sync state: %w", err)
	}
	out.Sync = Sync{LastOkAt: st.LastOkAt, LastProblem: st.LastProblem, Keys: "none"}
	if id, secret, err := s.keys(ctx); err == nil && id != "" && secret != "" {
		if mode := integrations.RazorpayMode(id); mode != "" {
			out.Sync.Keys = mode
		}
	}
	return out, nil
}

// PayoutRow is one payment, refund or adjustment in a payout, with the order it is.
type PayoutRow struct {
	Type             string     `json:"type"`
	EntityID         string     `json:"entity_id"`
	AmountPaise      int64      `json:"amount_paise"`
	DebitPaise       int64      `json:"debit_paise"`
	CreditPaise      int64      `json:"credit_paise"`
	FeePaise         int64      `json:"fee_paise"`
	TaxPaise         int64      `json:"tax_paise"`
	Method           string     `json:"method"`
	At               time.Time  `json:"at"`
	SettledAt        *time.Time `json:"settled_at"`
	StoreAmountPaise *int64     `json:"store_amount_paise"`
	OrderID          string     `json:"order_id"`
	OrderNumber      string     `json:"order_number"`
}

// Payout is one payout with its rows.
type Payout struct {
	PayoutLine
	Rows []PayoutRow `json:"rows"`
}

var setlID = regexp.MustCompile(`^setl_[A-Za-z0-9]{1,40}$`)

// OnePayout answers one payout and its rows, each with the store's order it is.
func (s *Service) OnePayout(ctx context.Context, role, id string) (Payout, error) {
	if !auth.Can(role, auth.PermMoneyView) {
		return Payout{}, errForbidden
	}
	notHere := &httpapi.Problem{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "That payout is not here."}
	if !setlID.MatchString(id) {
		return Payout{}, notHere
	}
	p, err := s.q.RazorpayPayout(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Payout{}, notHere
	} else if err != nil {
		return Payout{}, fmt.Errorf("payout: %w", err)
	}
	rows, err := s.q.MatchedRows(ctx, id)
	if err != nil {
		return Payout{}, fmt.Errorf("payout rows: %w", err)
	}
	out := Payout{PayoutLine: PayoutLine{ID: p.ID, AmountPaise: p.AmountPaise, Status: p.Status, UTR: p.Utr, PaidAt: p.CreatedAt}, Rows: []PayoutRow{}}
	for _, r := range rows {
		out.Rows = append(out.Rows, PayoutRow{Type: r.Type, EntityID: r.EntityID, AmountPaise: r.AmountPaise, DebitPaise: r.DebitPaise, CreditPaise: r.CreditPaise,
			FeePaise: r.FeePaise, TaxPaise: r.TaxPaise,
			Method: r.Method, At: r.CreatedAt, SettledAt: r.SettledAt, StoreAmountPaise: r.StoreAmountPaise, OrderID: r.OrderID, OrderNumber: r.OrderNumber})
		switch r.Type {
		case "payment":
			out.Payments++
		case "refund":
			out.Refunds++
		}
		out.FeePaise += r.FeePaise
	}
	return out, nil
}

// reviewable are the row types that can be marked reviewed.
var reviewable = map[string]bool{"adjustment": true, "payment": true, "refund": true}

// MarkReviewed marks a Razorpay row that needs a look (an adjustment, or a payment or refund the store does not know or
// that differs in amount) reviewed for everyone (who and when), audited in the same transaction. A second mark changes
// nothing.
func (s *Service) MarkReviewed(ctx context.Context, role, actorID, actorName, rowType, entityID string) error { //nolint:revive // the actor's parts, as the route has them
	if !auth.Can(role, auth.PermMoneyView) {
		return errForbidden
	}
	entityID = strings.TrimSpace(entityID)
	if !reviewable[rowType] || entityID == "" || len(entityID) > 64 {
		return &httpapi.Problem{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "That row is not here."}
	}
	var amount int64
	marked := false
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		a, err := q.MarkRowReviewed(ctx, dbq.MarkRowReviewedParams{ByName: actorName, Type: rowType, EntityID: entityID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // already reviewed, or not one: nothing to change
		}
		if err != nil {
			return fmt.Errorf("mark reviewed: %w", err)
		}
		amount, marked = a, true
		return audit.Record(ctx, q, audit.Entry{ActorID: actorID, ActorLabel: actorName, Action: audit.ActionPayoutRowReviewed,
			Entity: audit.EntityRazorpayRow, EntityID: entityID, After: map[string]any{rowType: rupees(amount), "reviewed": true}})
	})
	if err == nil && marked {
		slog.InfoContext(ctx, fmt.Sprintf("Razorpay %s of %s marked reviewed by %s", rowType, rupees(amount), actorName))
	}
	return err
}
