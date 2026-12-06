// Package margin works out contribution margin (Phase 13, step 13b): what each sold line earned once the piece's cost
// (CM1), then Razorpay's fee and any refund (CM2), are taken off. Sales are invoiced sales, dated by the invoice (an
// invoice is issued at packing). A line whose piece cost is not known is listed apart, never counted as free, and a fee
// Razorpay has not reported yet is not known, never zero. Plan: norave-workspace/08-strategy/tech/PHASE-13-MONEY-PLAN.md.
package margin

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/purchases"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// ist is the business's clock: days are IST days.
var ist = time.FixedZone("IST", 5*3600+30*60)

// MaxDays is the longest range one report reads.
const MaxDays = 366

// Line is one sold line and what it earned.
type Line struct {
	InvoiceID   string `json:"invoice_id"`
	Invoice     string `json:"invoice"`
	Day         string `json:"day"`
	Source      string `json:"source"`
	OrderID     string `json:"order_id"`
	OrderNumber string `json:"order_number"`
	BatchID     string `json:"batch_id"`
	VariantID   string `json:"variant_id"`
	ProductID   string `json:"product_id"`
	Description string `json:"description"`
	SKU         string `json:"sku"`
	Pieces      int    `json:"pieces"`
	// Before GST, in paise. Credit is this line's share of a credit note on its invoice.
	SalePaise   int64 `json:"sale_paise"`
	CreditPaise int64 `json:"credit_paise"`
	// Cost is nil when not known. From says where it came from: batch_order (the batch's purchase order), last_order
	// (the last order sent before the sale), purchase_cost (the cost in force that day), batch_cost (the cost typed at
	// Go ahead, a piece), returned (the piece came back to stock).
	CostPaise *int64 `json:"cost_paise"`
	CostFrom  string `json:"cost_from"`
	CM1Paise  *int64 `json:"cm1_paise"`
	// The line's share of Razorpay's fee (before its GST) and of a refund with no credit note (before GST). Fee is nil
	// when not known yet (Razorpay has not reported it, or an Amazon line: Amazon's fees are not read).
	FeePaise    *int64 `json:"fee_paise"`
	RefundPaise int64  `json:"refund_paise"`
	CM2Paise    *int64 `json:"cm2_paise"`
}

// Totals add up the lines whose cost is known.
type Totals struct {
	SalesPaise  int64 `json:"sales_paise"`
	CreditPaise int64 `json:"credit_paise"`
	CostPaise   int64 `json:"cost_paise"`
	CM1Paise    int64 `json:"cm1_paise"`
	// Fees and CM2 over the lines whose fee is known too; FeeUnknown counts the lines left out of them.
	FeePaise    int64 `json:"fee_paise"`
	RefundPaise int64 `json:"refund_paise"`
	CM2Paise    int64 `json:"cm2_paise"`
	CM2Sales    int64 `json:"cm2_sales_paise"`
	Lines       int   `json:"lines"`
	Pieces      int   `json:"pieces"`
	UnknownCost int   `json:"unknown_cost"`
	FeeUnknown  int   `json:"fee_unknown"`
}

// Group is the lines of one order, size, batch or day, added up like Totals, and the page that shows it.
type Group struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Link  string `json:"link"`
	Totals
}

// Only narrows the report to one order, product or batch, so their own pages can link straight to their margin.
type Only struct {
	Order   string `json:"order,omitempty"`
	Product string `json:"product,omitempty"`
	Batch   string `json:"batch,omitempty"`
	// Label names what the report is narrowed to (the order number, the product, the batch), empty when not.
	Label string `json:"label"`
}

func (o Only) keeps(r dbq.MarginLinesRow) bool {
	return (o.Order == "" || r.OrderID == o.Order) && (o.Product == "" || r.ProductID == o.Product) && (o.Batch == "" || r.BatchID == o.Batch)
}

// Report is the Margin page.
type Report struct {
	From    string  `json:"from"`
	To      string  `json:"to"`
	Only    Only    `json:"only"`
	Totals  Totals  `json:"totals"`
	Days    []Group `json:"days"`
	Orders  []Group `json:"orders"`
	Sizes   []Group `json:"sizes"`
	Batches []Group `json:"batches"`
	// Products adds the sizes up by product (the dashboard's sales by product, 13d).
	Products []Group `json:"products"`
	// Lines whose piece cost is not known: set a purchase cost and they join the totals.
	Unknown []Line `json:"unknown"`
}

// Service reads margins.
type Service struct {
	q        *dbq.Queries
	withTest bool
	now      func() time.Time
}

// NewService answers margins; withTest counts test orders (everywhere but production).
func NewService(d dbq.DBTX, withTest bool, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{q: dbq.New(d), withTest: withTest, now: now}
}

var errNoRight = &httpapi.Problem{Status: http.StatusForbidden, Code: "FORBIDDEN",
	Message: "Margins show sales and what the pieces cost, so they need both money and costs rights. Owners, admins and finance have them."}

// May is whether the person sees margins: both money (sales) and costs (what pieces cost).
func May(p *auth.Principal) bool {
	return p != nil && p.May(auth.PermMoneyView) && p.May(auth.PermCostsView)
}

// Range reads a from and to day (YYYY-MM-DD, IST), this month when both are empty.
func Range(from, to string, now time.Time) (string, string, error) {
	if from == "" && to == "" {
		t := now.In(ist)
		first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, ist)
		return first.Format(time.DateOnly), t.Format(time.DateOnly), nil
	}
	f, err1 := time.ParseInLocation(time.DateOnly, from, ist)
	t, err2 := time.ParseInLocation(time.DateOnly, to, ist)
	if err1 != nil || err2 != nil || t.Before(f) || t.Sub(f) > MaxDays*24*time.Hour {
		return "", "", &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "VALIDATION", Message: "Please check the dates.",
			Fields: map[string]string{"from": "Pick a start and an end day, the end on or after the start, a year at most."}}
	}
	return from, to, nil
}

// Report is the margin of every line invoiced from one day to another (IST), for people with money and costs rights.
func (s *Service) Report(ctx context.Context, p *auth.Principal, from, to string, only Only) (Report, error) {
	if !May(p) {
		return Report{}, errNoRight
	}
	from, to, err := Range(from, to, s.now())
	if err != nil {
		return Report{}, err
	}
	rows, err := s.q.MarginLines(ctx, dbq.MarginLinesParams{FromDay: day(from), ToDay: day(to), WithTest: s.withTest})
	if err != nil {
		return Report{}, fmt.Errorf("read sold lines: %w", err)
	}
	if only.Order != "" || only.Product != "" || only.Batch != "" {
		kept := rows[:0]
		for _, r := range rows {
			if only.keeps(r) {
				kept = append(kept, r)
			}
		}
		rows = kept
	}
	in, err := s.facts(ctx, rows)
	if err != nil {
		return Report{}, err
	}
	out := build(rows, in)
	out.From, out.To = from, to
	only.Label = ""
	if len(rows) > 0 {
		switch {
		case only.Order != "":
			only.Label = rows[0].OrderNumber
		case only.Product != "":
			only.Label = rows[0].ProductName
		case only.Batch != "":
			only.Label = batchLabel(in.batches[only.Batch])
		}
	}
	out.Only = only
	return out, nil
}

// facts reads what the lines need besides themselves: fees, refunds, batches, sent orders, purchase costs and the landed
// cost of every purchase order involved, each once.
func (s *Service) facts(ctx context.Context, rows []dbq.MarginLinesRow) (facts, error) {
	var orders, batches, variants []string
	for _, r := range rows {
		orders = addOnce(orders, r.OrderID)
		batches = addOnce(batches, r.BatchID)
		variants = addOnce(variants, r.VariantID)
	}
	f := facts{fees: map[string]int64{}, refunds: map[string]int64{}, batches: map[string]dbq.MarginBatchOrdersRow{},
		landed: map[string]map[string]int64{}, sent: map[string][]dbq.MarginSentOrdersRow{}, costs: map[string][]dbq.MarginVariantCostsRow{}}
	if len(orders) > 0 {
		fees, err := s.q.MarginFees(ctx, orders)
		if err != nil {
			return f, fmt.Errorf("read fees: %w", err)
		}
		for _, x := range fees {
			f.fees[x.OrderID] = x.FeePaise
		}
		refunds, err := s.q.MarginRefunds(ctx, orders)
		if err != nil {
			return f, fmt.Errorf("read refunds: %w", err)
		}
		for _, x := range refunds {
			f.refunds[x.OrderID] = x.RefundPaise
		}
	}
	pos := []string{}
	if len(batches) > 0 {
		bs, err := s.q.MarginBatchOrders(ctx, batches)
		if err != nil {
			return f, fmt.Errorf("read batches: %w", err)
		}
		for _, b := range bs {
			f.batches[b.BatchID] = b
			pos = addOnce(pos, b.PoID)
		}
	}
	if len(variants) > 0 {
		sent, err := s.q.MarginSentOrders(ctx, variants)
		if err != nil {
			return f, fmt.Errorf("read sent orders: %w", err)
		}
		for _, x := range sent {
			f.sent[x.VariantID] = append(f.sent[x.VariantID], x)
			pos = addOnce(pos, x.PoID)
		}
		costs, err := s.q.MarginVariantCosts(ctx, variants)
		if err != nil {
			return f, fmt.Errorf("read purchase costs: %w", err)
		}
		for _, x := range costs {
			f.costs[x.VariantID] = append(f.costs[x.VariantID], x)
		}
	}
	// shortcut: one read per purchase order involved; a few a month here, fine until hundreds appear in one range.
	for _, po := range pos {
		m, err := purchases.LandedByVariant(ctx, s.q, po)
		if err != nil {
			return f, err
		}
		f.landed[po] = m
	}
	return f, nil
}

func addOnce(list []string, v string) []string {
	if v == "" || slices.Contains(list, v) {
		return list
	}
	return append(list, v)
}

// BatchLabel names a batch on the page.
func batchLabel(b dbq.MarginBatchOrdersRow) string {
	if b.Product == "" {
		return catalog.BatchLabel(int(b.Number))
	}
	return b.Product + ", " + catalog.BatchLabel(int(b.Number))
}

// Routes registers GET /margin?from=&to= for people with money and costs rights; the service checks both again.
func Routes(r chi.Router, s *Service) {
	r.With(auth.Require(auth.PermMoneyView), auth.Require(auth.PermCostsView)).Get("/margin", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		p, _ := auth.FromContext(r.Context())
		q := r.URL.Query()
		out, err := s.Report(ctx, p, q.Get("from"), q.Get("to"), Only{Order: q.Get("order"), Product: q.Get("product"), Batch: q.Get("batch")})
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		httpapi.JSON(w, http.StatusOK, out)
	})
}
