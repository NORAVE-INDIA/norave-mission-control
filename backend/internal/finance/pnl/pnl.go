// Package pnl is profit and loss by month, and cash in and out (Phase 13, step 13c). Sales are invoiced sales; the
// cost of pieces sold comes from Margin (13b), never counted twice as an expense: anything on a purchase order and the
// Stock purchase category stay out of running costs. Plan: norave-workspace/08-strategy/tech/PHASE-13-MONEY-PLAN.md.
package pnl

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoicepdf"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/margin"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/csvsafe"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	sitepkg "github.com/NORAVE-INDIA/norave-mission-control/backend/internal/site"
)

var ist = time.FixedZone("IST", 5*3600+30*60)

// Category is one kind of running cost in a month.
type Category struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CostPaise int64  `json:"cost_paise"`
	Bills     int    `json:"bills"`
}

// Month is one month's profit and loss and cash, in paise before GST (cash is what moved, GST included).
type Month struct {
	Month       string `json:"month"`
	SalesPaise  int64  `json:"sales_paise"`
	CreditPaise int64  `json:"credit_paise"`
	NetPaise    int64  `json:"net_sales_paise"`
	// The cost of the pieces sold (13b's rule), over the lines whose cost is known; CostUnknown counts the rest, whose
	// sales are in but whose cost is not, so profit reads high until they are set.
	CostPaise   int64      `json:"cost_paise"`
	CostUnknown int        `json:"cost_unknown"`
	GrossPaise  int64      `json:"gross_paise"`
	FeesPaise   int64      `json:"fees_paise"`
	Expenses    []Category `json:"expenses"`
	RunPaise    int64      `json:"running_paise"`
	ProfitPaise int64      `json:"profit_paise"`
	// A Razorpay bill typed as a Marketplace fees expense in a month whose fees Razorpay already reported: it may count twice.
	RazorpayBill bool  `json:"razorpay_bill"`
	CashInPaise  int64 `json:"cash_in_paise"`
	CashOutPaise int64 `json:"cash_out_paise"`
	StockPaise   int64 `json:"stock_bought_paise"`
}

// Report is a financial year (April to March), month by month, and its total.
type Report struct {
	Year   int     `json:"year"` // the April it starts in
	Label  string  `json:"label"`
	From   string  `json:"from"`
	To     string  `json:"to"`
	Months []Month `json:"months"`
	Total  Month   `json:"total"`
}

// Service reads profit and loss.
type Service struct {
	q        *dbq.Queries
	margin   *margin.Service
	withTest bool
	now      func() time.Time
}

// NewService answers profit and loss; withTest counts test orders (everywhere but production).
func NewService(d dbq.DBTX, m *margin.Service, withTest bool, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{q: dbq.New(d), margin: m, withTest: withTest, now: now}
}

// Year is the financial year a day falls in, by the April it starts in.
func Year(t time.Time) int {
	t = t.In(ist)
	if t.Month() < time.April {
		return t.Year() - 1
	}
	return t.Year()
}

// span is a financial year's first and last day, its last no later than today.
func span(year int, now time.Time) (time.Time, time.Time) {
	from := time.Date(year, time.April, 1, 0, 0, 0, 0, ist)
	to := time.Date(year+1, time.March, 31, 0, 0, 0, 0, ist)
	if today := now.In(ist); today.Before(to) {
		to = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, ist)
	}
	return from, to
}

func date(t time.Time) pgtype.Date { return pgtype.Date{Time: t, Valid: true} }

// Report is one financial year of profit and loss, for people with money and costs rights (as Margin).
func (s *Service) Report(ctx context.Context, p *auth.Principal, year int) (Report, error) {
	if !margin.May(p) {
		return Report{}, &httpapi.Problem{Status: http.StatusForbidden, Code: "FORBIDDEN",
			Message: "Profit and loss shows sales and what the pieces cost, so it needs both money and costs rights. Owners, admins and finance have them."}
	}
	now := s.now()
	if year == 0 {
		year = Year(now)
	}
	if year < 2024 || year > Year(now) {
		return Report{}, &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "VALIDATION", Message: "Please check the year.",
			Fields: map[string]string{"year": "Pick this financial year or an earlier one."}}
	}
	from, to := span(year, now)
	out := Report{Year: year, Label: fmt.Sprintf("April %d to March %d", year, year+1), From: from.Format(time.DateOnly), To: to.Format(time.DateOnly)}
	months := map[string]*Month{}
	var keys []string
	for m := from; !m.After(to); m = m.AddDate(0, 1, 0) {
		key := m.Format("2006-01")
		months[key] = &Month{Month: key, Expenses: []Category{}}
		keys = append(keys, key)
	}
	at := func(key string) *Month {
		if m, ok := months[key]; ok {
			return m
		}
		return &Month{} // outside the year: dropped
	}
	fromAt, toAt := from, to.AddDate(0, 0, 1)

	sales, err := s.q.PnlSales(ctx, dbq.PnlSalesParams{FromDay: date(from), ToDay: date(to), WithTest: s.withTest})
	if err != nil {
		return Report{}, fmt.Errorf("read sales: %w", err)
	}
	for _, r := range sales {
		at(r.Month).SalesPaise = r.SalesPaise
	}
	credits, err := s.q.PnlCredits(ctx, dbq.PnlCreditsParams{FromDay: date(from), ToDay: date(to), WithTest: s.withTest})
	if err != nil {
		return Report{}, fmt.Errorf("read credit notes: %w", err)
	}
	for _, r := range credits {
		at(r.Month).CreditPaise = r.CreditPaise
	}
	fees, err := s.q.PnlFees(ctx, dbq.PnlFeesParams{FromAt: fromAt, ToAt: toAt})
	if err != nil {
		return Report{}, fmt.Errorf("read fees: %w", err)
	}
	for _, r := range fees {
		at(r.Month).FeesPaise = r.FeePaise
	}
	costs, err := s.q.PnlExpenses(ctx, dbq.PnlExpensesParams{FromDay: date(from), ToDay: date(to)})
	if err != nil {
		return Report{}, fmt.Errorf("read expenses: %w", err)
	}
	for _, r := range costs {
		m := at(r.Month)
		m.Expenses = append(m.Expenses, Category{ID: r.CategoryID, Name: r.Category, CostPaise: r.CostPaise, Bills: int(r.Bills)})
		m.RazorpayBill = m.RazorpayBill || r.RazorpayBill
	}
	paidOut, err := s.q.PnlCashOut(ctx, dbq.PnlCashOutParams{FromDay: date(from), ToDay: date(to)})
	if err != nil {
		return Report{}, fmt.Errorf("read money paid out: %w", err)
	}
	for _, r := range paidOut {
		if r.Stock {
			at(r.Month).StockPaise = r.PaidPaise
		} else {
			at(r.Month).CashOutPaise = r.PaidPaise
		}
	}
	paidIn, err := s.q.PnlCashIn(ctx, dbq.PnlCashInParams{FromAt: fromAt, ToAt: toAt})
	if err != nil {
		return Report{}, fmt.Errorf("read money paid in: %w", err)
	}
	for _, r := range paidIn {
		at(r.Month).CashInPaise = r.PaidPaise
	}
	// The cost of pieces sold, by Margin's rule, a day at a time added into months.
	mg, err := s.margin.Report(ctx, p, out.From, out.To, margin.Only{})
	if err != nil {
		return Report{}, err
	}
	for _, d := range mg.Days {
		m := at(d.Key[:7])
		m.CostPaise += d.CostPaise
		m.CostUnknown += d.UnknownCost
	}
	out.Total = Month{Month: "total", Expenses: []Category{}}
	for _, k := range keys {
		x := months[k]
		x.finish()
		out.Months = append(out.Months, *x)
		out.Total.add(*x)
	}
	out.Total.finish()
	return out, nil
}

// finish works out the month's subtotals.
func (m *Month) finish() {
	m.NetPaise = m.SalesPaise - m.CreditPaise
	m.GrossPaise = m.NetPaise - m.CostPaise
	m.RunPaise = 0
	for _, c := range m.Expenses {
		m.RunPaise += c.CostPaise
	}
	m.ProfitPaise = m.GrossPaise - m.FeesPaise - m.RunPaise
	// A Razorpay bill counts twice only when Razorpay's own fees are in too.
	m.RazorpayBill = m.RazorpayBill && m.FeesPaise > 0
}

// add adds a month into the year's total, categories by name, the biggest first.
func (m *Month) add(x Month) {
	m.SalesPaise += x.SalesPaise
	m.CreditPaise += x.CreditPaise
	m.CostPaise += x.CostPaise
	m.CostUnknown += x.CostUnknown
	m.FeesPaise += x.FeesPaise
	m.CashInPaise += x.CashInPaise
	m.CashOutPaise += x.CashOutPaise
	m.StockPaise += x.StockPaise
	m.RazorpayBill = m.RazorpayBill || x.RazorpayBill
	for _, c := range x.Expenses {
		found := false
		for i := range m.Expenses {
			if m.Expenses[i].ID == c.ID {
				m.Expenses[i].CostPaise += c.CostPaise
				m.Expenses[i].Bills += c.Bills
				found = true
			}
		}
		if !found {
			m.Expenses = append(m.Expenses, c)
		}
	}
	sort.SliceStable(m.Expenses, func(i, j int) bool { return m.Expenses[i].CostPaise > m.Expenses[j].CostPaise })
}

// Formats the year downloads in: a spreadsheet, the printed report, or the report as Markdown (owner, 6 Dec 2026:
// every download offers all three).
var Formats = map[string]string{"csv": "text/csv; charset=utf-8", "pdf": "application/pdf", "md": "text/markdown; charset=utf-8"}

// File is a download: its name, type and bytes.
type File struct {
	Name, Type string
	Bytes      []byte
}

// Download is the year as a file for the CA in the format asked (csv, pdf, md), recorded in the audit log with its format.
func (s *Service) Download(ctx context.Context, p *auth.Principal, year int, format string) (File, error) {
	if format == "" {
		format = "csv"
	}
	if _, ok := Formats[format]; !ok {
		return File{}, &httpapi.Problem{Status: http.StatusBadRequest, Code: "BAD_FORMAT", Message: "Choose a spreadsheet, a PDF or Markdown."}
	}
	r, err := s.Report(ctx, p, year)
	if err != nil {
		return File{}, err
	}
	var body []byte
	switch format {
	case "csv":
		body, err = sheet(r)
	default:
		var pr invoicepdf.PnlReport
		if pr, err = s.printed(ctx, p, r); err != nil {
			return File{}, err
		}
		if format == "md" {
			body = markdown(pr)
		} else {
			body, err = invoicepdf.RenderPnl(pr)
		}
	}
	if err != nil {
		return File{}, fmt.Errorf("write the profit and loss: %w", err)
	}
	if err := audit.Record(ctx, s.q, audit.Entry{ActorID: p.StaffID, ActorLabel: p.FullName, Action: audit.ActionPnlExported, Entity: "pnl",
		EntityID: strconv.Itoa(r.Year), After: map[string]any{"year": r.Year, "from": r.From, "to": r.To, "format": format}}); err != nil {
		return File{}, fmt.Errorf("record the download: %w", err)
	}
	slog.InfoContext(ctx, "Profit and loss downloaded by "+p.FullName+" as "+strings.ToUpper(format), "year", r.Year)
	return File{Name: fmt.Sprintf("norave-profit-and-loss-%d-%02d.%s", r.Year, (r.Year+1)%100, format), Type: Formats[format], Bytes: body}, nil
}

// printed is what the PDF and Markdown show: the brand from Brand and site, each month and the year.
func (s *Service) printed(ctx context.Context, p *auth.Principal, r Report) (invoicepdf.PnlReport, error) {
	site, err := s.q.GetPublishedSite(ctx)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return invoicepdf.PnlReport{}, fmt.Errorf("read the brand name: %w", err)
	}
	line := func(m Month, label string) invoicepdf.PnlLine {
		return invoicepdf.PnlLine{Month: label, Sales: m.NetPaise, Cost: m.CostPaise, Gross: m.GrossPaise, Fees: m.FeesPaise, Running: m.RunPaise,
			Profit: m.ProfitPaise, CashIn: m.CashInPaise, CashOut: m.CashOutPaise, Stock: m.StockPaise}
	}
	out := invoicepdf.PnlReport{Brand: sitepkg.BrandName(site.Payload), Year: r.Label, MadeAt: s.now(), MadeBy: p.FullName,
		Total: line(r.Total, "Year"), Unknown: r.Total.CostUnknown}
	for _, m := range r.Months {
		t, _ := time.Parse("2006-01", m.Month)
		out.Months = append(out.Months, line(m, t.Format("Jan 2006")))
	}
	for _, c := range r.Total.Expenses {
		out.Categories = append(out.Categories, invoicepdf.ReportCategory{Name: c.Name, TotalPaise: c.CostPaise, Count: c.Bills})
	}
	return out, nil
}

// markdown is the printed report as Markdown text: the figures, month by month, running costs and cash.
func markdown(r invoicepdf.PnlReport) []byte {
	var b strings.Builder
	cell := func(s string) string { return strings.NewReplacer("|", "\\|", "\n", " ").Replace(s) }
	m := func(p int64) string { // written like ₹1,500 for reading; the spreadsheet keeps plain numbers to add up
		if p < 0 {
			return "-" + catalog.FormatRupees(-p)
		}
		return catalog.FormatRupees(p)
	}
	fmt.Fprintf(&b, "# %s profit and loss, %s\n\n", cell(r.Brand), r.Year)
	fmt.Fprintf(&b, "Prepared %s by %s. Before GST; cash includes GST.\n\n", r.MadeAt.In(ist).Format("2 Jan 2006, 3:04 PM"), cell(r.MadeBy))
	fmt.Fprintf(&b, "| Sales | Gross profit | Profit |\n|---:|---:|---:|\n| %s | %s | %s |\n\n", m(r.Total.Sales), m(r.Total.Gross), m(r.Total.Profit))
	if r.Unknown > 0 {
		fmt.Fprintf(&b, "%d pieces sold have no cost yet, so the profit reads higher than it is until their cost is set.\n\n", r.Unknown)
	}
	b.WriteString("## Month by month\n\n| Month | Sales | Pieces cost | Gross | Fees | Running | Profit |\n|---|---:|---:|---:|---:|---:|---:|\n")
	for _, l := range append(r.Months, r.Total) {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s |\n", l.Month, m(l.Sales), m(-l.Cost), m(l.Gross), m(-l.Fees), m(-l.Running), m(l.Profit))
	}
	if len(r.Categories) > 0 {
		b.WriteString("\n## Running costs over the year\n\n| Category | Bills | Amount |\n|---|---:|---:|\n")
		for _, c := range r.Categories {
			fmt.Fprintf(&b, "| %s | %d | %s |\n", cell(c.Name), c.Count, m(c.TotalPaise))
		}
	}
	b.WriteString("\n## Cash in and out\n\n| Month | Paid in | Running costs | Stock bought | Left over |\n|---|---:|---:|---:|---:|\n")
	for _, l := range append(r.Months, r.Total) {
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", l.Month, m(l.CashIn), m(-l.CashOut), m(-l.Stock), m(l.CashIn-l.CashOut-l.Stock))
	}
	return []byte(b.String())
}

// sheet writes the year: a row per line, a column per month and the year; costs negative so the columns add up.
func sheet(r Report) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("\uFEFF") // Excel reads the file as UTF-8, so ₹ comes out right
	w := csv.NewWriter(&buf)
	head := []string{"Line (₹, before GST)"}
	for _, m := range r.Months {
		head = append(head, m.Month)
	}
	_ = w.Write(append(head, "Year"))
	row := func(label string, v func(Month) int64) {
		line := []string{label}
		for _, m := range r.Months {
			line = append(line, rupees(v(m)))
		}
		_ = w.Write(csvsafe.Row(append(line, rupees(v(r.Total)))...))
	}
	row("Sales", func(m Month) int64 { return m.SalesPaise })
	row("Credit notes", func(m Month) int64 { return -m.CreditPaise })
	row("Cost of pieces sold", func(m Month) int64 { return -m.CostPaise })
	row("Gross profit", func(m Month) int64 { return m.GrossPaise })
	row("Razorpay fees", func(m Month) int64 { return -m.FeesPaise })
	for _, c := range r.Total.Expenses {
		id := c.ID
		row(c.Name, func(m Month) int64 {
			for _, x := range m.Expenses {
				if x.ID == id {
					return -x.CostPaise
				}
			}
			return 0
		})
	}
	row("Profit", func(m Month) int64 { return m.ProfitPaise })
	row("Cash in (Razorpay payouts)", func(m Month) int64 { return m.CashInPaise })
	row("Cash out (running costs)", func(m Month) int64 { return -m.CashOutPaise })
	row("Cash out (stock bought)", func(m Month) int64 { return -m.StockPaise })
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, fmt.Errorf("write the profit and loss file: %w", err)
	}
	return buf.Bytes(), nil
}

// rupees writes paise as plain rupees with two decimals, so a spreadsheet adds them up.
func rupees(p int64) string {
	sign := ""
	if p < 0 {
		sign, p = "-", -p
	}
	return fmt.Sprintf("%s%d.%02d", sign, p/100, p%100)
}

// Routes registers GET /pnl?year= and the download, both for money and costs rights; the download asks for a fresh
// 2FA code (stepUp), as every download for the CA does.
func Routes(r chi.Router, s *Service, stepUp func(http.Handler) http.Handler) {
	rights := r.With(auth.Require(auth.PermMoneyView), auth.Require(auth.PermCostsView))
	year := func(r *http.Request) int { y, _ := strconv.Atoi(r.URL.Query().Get("year")); return y }
	rights.Get("/pnl", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		p, _ := auth.FromContext(r.Context())
		out, err := s.Report(ctx, p, year(r))
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		httpapi.JSON(w, http.StatusOK, out)
	})
	rights.With(stepUp).Get("/pnl/download", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		p, _ := auth.FromContext(r.Context())
		f, err := s.Download(ctx, p, year(r), r.URL.Query().Get("format"))
		if err != nil {
			httpapi.Fail(w, r, err)
			return
		}
		w.Header().Set("Content-Type", f.Type)
		w.Header().Set("Content-Disposition", "attachment; filename="+strconv.Quote(f.Name))
		w.Header().Set("Content-Length", strconv.Itoa(len(f.Bytes)))
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(f.Bytes)
	})
}
