// Package dashboard is the dashboard's overview (Phase 13, step 13d): the business in a range of days, each part only
// for the roles that may see it. Orders and pieces for orders.view, sizes running low for purchases.view, sales and
// margin for money and costs rights (Margin's own rule). Every tile links to the page it comes from.
package dashboard

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/margin"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

var ist = time.FixedZone("IST", 5*3600+30*60)

// State is where some of the range's orders went.
type State struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	Orders int    `json:"orders"`
}

// Orders is the range's paid orders and pieces, what shoppers paid for them (money.view only, nil for the others),
// where they went, and what waits to be packed now.
type Orders struct {
	Paid      int     `json:"paid"`
	Pieces    int     `json:"pieces"`
	PaidPaise *int64  `json:"paid_paise"` // at checkout, before refunds, real orders only: the order tiles' Money in
	ToPack    int     `json:"to_pack"`
	States    []State `json:"states"`
}

// Day is one day's sales and what was left after the pieces.
type Day struct {
	Day        string `json:"day"`
	SalesPaise int64  `json:"sales_paise"`
	CM1Paise   int64  `json:"cm1_paise"`
}

// Product is one product's sales in the range.
type Product struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	SalesPaise int64  `json:"sales_paise"`
	CM1Paise   int64  `json:"cm1_paise"`
}

// Money is the range's invoiced sales and margin (Margin's totals), by day and by product.
type Money struct {
	SalesPaise    int64     `json:"sales_paise"` // after credit notes, the lines whose cost is known
	CM1Paise      int64     `json:"cm1_paise"`
	CM2Paise      int64     `json:"cm2_paise"`
	CM2SalesPaise int64     `json:"cm2_sales_paise"`
	FeeUnknown    int       `json:"fee_unknown"`
	UnknownCost   int       `json:"unknown_cost"`
	Lines         int       `json:"lines"`
	Days          []Day     `json:"days"`
	Products      []Product `json:"products"`
}

// Overview is the dashboard's top: each part is nil for a role that may not see it.
type Overview struct {
	From   string  `json:"from"`
	To     string  `json:"to"`
	Orders *Orders `json:"orders"`
	Low    *int    `json:"low"`
	Money  *Money  `json:"money"`
}

// Service answers the overview.
type Service struct {
	q        *dbq.Queries
	margin   *margin.Service
	withTest bool
	now      func() time.Time
}

// NewService answers the overview; withTest counts test orders (everywhere but production), as the tiles below do.
func NewService(d dbq.DBTX, m *margin.Service, withTest bool, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{q: dbq.New(d), margin: m, withTest: withTest, now: now}
}

// Overview is the business from one IST day to another (this month when both are empty), each part for the roles
// that may see it.
func (s *Service) Overview(ctx context.Context, p *auth.Principal, from, to string) (Overview, error) {
	if p == nil {
		return Overview{}, &httpapi.Problem{Status: http.StatusUnauthorized, Code: "UNAUTHENTICATED", Message: "Please sign in again."}
	}
	from, to, err := margin.Range(from, to, s.now())
	if err != nil {
		return Overview{}, err
	}
	out := Overview{From: from, To: to}
	f, _ := time.ParseInLocation(time.DateOnly, from, ist)
	t, _ := time.ParseInLocation(time.DateOnly, to, ist)
	fromAt, toAt := f, t.AddDate(0, 0, 1)

	if p.May(auth.PermOrdersView) {
		o, err := s.q.DashboardOrders(ctx, dbq.DashboardOrdersParams{FromAt: fromAt, ToAt: toAt, WithTest: s.withTest})
		if err != nil {
			return Overview{}, fmt.Errorf("read the range's orders: %w", err)
		}
		states, err := s.q.DashboardStates(ctx, dbq.DashboardStatesParams{FromAt: fromAt, ToAt: toAt, WithTest: s.withTest})
		if err != nil {
			return Overview{}, fmt.Errorf("read where the orders went: %w", err)
		}
		out.Orders = &Orders{Paid: int(o.Paid), Pieces: int(o.Pieces), ToPack: int(o.ToPack), States: make([]State, 0, len(states))}
		if p.May(auth.PermMoneyView) {
			out.Orders.PaidPaise = &o.PaidPaise
		}
		for _, st := range states {
			name := gst.StateName(st.StateCode)
			if name == "" {
				name = "Not given"
			}
			out.Orders.States = append(out.Orders.States, State{Code: st.StateCode, Name: name, Orders: int(st.Orders)})
		}
	}
	if p.May(auth.PermPurchasesView) {
		rows, err := s.q.RunningLow(ctx)
		if err != nil {
			return Overview{}, fmt.Errorf("read the sizes running low: %w", err)
		}
		n := len(rows)
		out.Low = &n
	}
	if margin.May(p) {
		r, err := s.margin.Report(ctx, p, from, to, margin.Only{})
		if err != nil {
			return Overview{}, err
		}
		out.Money = money(r)
	}
	return out, nil
}

// money is Margin's report as the dashboard shows it: the totals, each day, and the six products that sold most.
func money(r margin.Report) *Money {
	tot := r.Totals
	m := &Money{SalesPaise: tot.SalesPaise - tot.CreditPaise, CM1Paise: tot.CM1Paise, CM2Paise: tot.CM2Paise, CM2SalesPaise: tot.CM2Sales,
		FeeUnknown: tot.FeeUnknown, UnknownCost: tot.UnknownCost, Lines: tot.Lines, Days: []Day{}, Products: []Product{}}
	for _, d := range r.Days {
		m.Days = append(m.Days, Day{Day: d.Key, SalesPaise: d.SalesPaise - d.CreditPaise, CM1Paise: d.CM1Paise})
	}
	for _, g := range r.Products {
		if g.Lines > 0 {
			m.Products = append(m.Products, Product{ID: g.Key, Name: g.Label, SalesPaise: g.SalesPaise - g.CreditPaise, CM1Paise: g.CM1Paise})
		}
	}
	sort.SliceStable(m.Products, func(i, j int) bool { return m.Products[i].SalesPaise > m.Products[j].SalesPaise })
	if len(m.Products) > 6 {
		m.Products = m.Products[:6]
	}
	return m
}

// Routes registers GET /dashboard/overview?from=&to= behind dashboard.view; each part checks its own right inside.
func Routes(r chi.Router, s *Service) {
	r.With(auth.Require(auth.PermDashboardView)).Get("/dashboard/overview", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		p, _ := auth.FromContext(r.Context())
		out, err := s.Overview(ctx, p, r.URL.Query().Get("from"), r.URL.Query().Get("to"))
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		httpapi.JSON(w, http.StatusOK, out)
	})
}
