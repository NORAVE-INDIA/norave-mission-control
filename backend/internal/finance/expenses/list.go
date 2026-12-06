package expenses

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// monthRange is the first and last day of a month written 2026-12, or this month in IST when it is empty or unreadable.
func monthRange(m string, now time.Time) (string, time.Time, time.Time) {
	start, err := time.ParseInLocation("2006-01", m, gst.IST)
	if err != nil {
		t := now.In(gst.IST)
		start = time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, gst.IST)
	}
	return start.Format("2006-01"), start, start.AddDate(0, 1, -1)
}

var amountText = regexp.MustCompile(`^\d+(\.\d{1,2})?$`)

// AmountOf reads a search typed as an amount ("2950", "₹2,950", "2,950.50") in paise, or 0 when it is not one.
func AmountOf(q string) int64 {
	t := strings.NewReplacer("₹", "", ",", "", " ", "").Replace(q)
	// Digits and a point only: ParseFloat alone would take "NaN", "1e3" and "0x10".
	if !amountText.MatchString(t) {
		return 0
	}
	f, err := strconv.ParseFloat(t, 64)
	if err != nil || f <= 0 || f > float64(MaxTotalPaise)/100 {
		return 0
	}
	return int64(f*100 + 0.5)
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// List answers a page of expenses with the month's tiles, the categories and the partners a new expense splits between.
func (s *Service) List(ctx context.Context, a Actor, f Filter) (List, error) {
	if !auth.Allowed(a.Role, a.Partner, auth.PermExpensesView) {
		return List{}, problem(http.StatusForbidden, "FORBIDDEN", "Your role does not allow this.", nil)
	}
	if f.Size != 10 && f.Size != 20 && f.Size != 50 && f.Size != 100 {
		f.Size = 20
	}
	// A page past 10,000 is never real, and its offset would wrap below zero.
	f.Page = max(1, min(f.Page, 10000))
	month, from, to := monthRange(f.Month, s.now())
	var fromD, toD pgtype.Date
	// A search looks in every month (as the search bar does); the tiles stay on the month.
	if f.Month != "" && strings.TrimSpace(f.Q) == "" {
		fromD, toD = day(from), day(to)
	}
	var cat, partner *string
	if auth.IsUUID(f.CategoryID) {
		cat = &f.CategoryID
	}
	if auth.IsUUID(f.PartnerID) {
		partner = &f.PartnerID
	}
	q := strings.TrimSpace(f.Q)
	if len([]rune(q)) > 100 {
		q = string([]rune(q)[:100])
	}
	pattern, amount := escapeLike(q), AmountOf(q)
	rows, err := s.q.ListExpenses(ctx, dbq.ListExpensesParams{FromDate: fromD, ToDate: toD, CategoryID: cat, PartnerID: partner, Q: q,
		Pattern: pattern, Amount: amount, Lim: int32(f.Size), Off: int32((f.Page - 1) * f.Size)}) //nolint:gosec // a page is small
	if err != nil {
		return List{}, fmt.Errorf("list expenses: %w", err)
	}
	total, err := s.q.CountExpenses(ctx, dbq.CountExpensesParams{FromDate: fromD, ToDate: toD, CategoryID: cat, PartnerID: partner, Q: q,
		Pattern: pattern, Amount: amount})
	if err != nil {
		return List{}, fmt.Errorf("count expenses: %w", err)
	}
	out := List{Items: make([]Line, 0, len(rows)), Total: int(total), Categories: []Category{}, Partners: []PartnerNow{}}
	ids := make([]string, len(rows))
	byID := map[string]int{}
	for i, r := range rows {
		ids[i], byID[r.ID] = r.ID, i
		out.Items = append(out.Items, Line{ID: r.ID, ExpenseDate: dayText(r.ExpenseDate), VendorName: r.VendorName, BillNumber: r.BillNumber,
			CategoryName: r.CategoryName, Description: r.Description, PaidBy: r.PaidBy, PaidByName: r.PaidByName, TotalPaise: r.TotalPaise,
			GSTPaise: r.GstPaise, Shares: []Share{}})
	}
	if len(ids) > 0 {
		shares, err := s.q.ExpenseShares(ctx, ids)
		if err != nil {
			return List{}, fmt.Errorf("read the splits: %w", err)
		}
		for _, sh := range shares {
			i := byID[sh.ExpenseID]
			out.Items[i].Shares = append(out.Items[i].Shares, Share{PartnerID: sh.PartnerID, Name: sh.Name, Weight: sh.Weight, AmountPaise: sh.AmountPaise})
		}
	}
	me := s.myPartner(ctx, s.q, a)
	var mine *string
	if me != "" {
		mine = &me
	}
	m, err := s.q.ExpenseMonth(ctx, dbq.ExpenseMonthParams{FromDate: day(from), ToDate: day(to), PartnerID: mine})
	if err != nil {
		return List{}, fmt.Errorf("read the month: %w", err)
	}
	out.Month = Month{Month: month, TotalPaise: m.TotalPaise, GSTPaise: m.GstPaise, Expenses: int(m.Expenses), ByCategory: []CategoryTotal{}}
	byCat, err := s.q.ExpenseMonthByCategory(ctx, dbq.ExpenseMonthByCategoryParams{FromDate: day(from), ToDate: day(to)})
	if err != nil {
		return List{}, fmt.Errorf("read the month by category: %w", err)
	}
	for _, c := range byCat {
		out.Month.ByCategory = append(out.Month.ByCategory, CategoryTotal{CategoryID: c.CategoryID, Name: c.Name, TotalPaise: c.TotalPaise, Expenses: int(c.Expenses)})
	}
	if mine != nil {
		share := m.SharePaise
		out.Month.SharePaise = &share
	}
	cats, err := s.q.ExpenseCategories(ctx)
	if err != nil {
		return List{}, err
	}
	for _, c := range cats {
		out.Categories = append(out.Categories, Category{ID: c.ID, Name: c.Name, InputCredit: c.InputCredit})
	}
	set, err := s.q.PartnerSet(ctx)
	if err != nil {
		return List{}, err
	}
	out.Revision, out.Equal = int(set.Revision), set.Equal
	ps, err := s.q.ActivePartners(ctx)
	if err != nil {
		return List{}, err
	}
	for _, p := range ps {
		out.Partners = append(out.Partners, PartnerNow{ID: p.ID, Name: p.Name, ShareBP: int(p.ShareBp), Me: p.ID == me})
	}
	vs, err := s.q.VendorPicks(ctx, nil)
	if err != nil {
		return List{}, err
	}
	out.Vendors = make([]VendorPick, 0, len(vs))
	for _, v := range vs {
		out.Vendors = append(out.Vendors, VendorPick{ID: v.ID, Name: v.Name, GSTIN: v.Gstin})
	}
	payees, err := s.q.RecentPayees(ctx)
	if err != nil {
		return List{}, err
	}
	out.Recent.Payees = make([]RecentPayee, 0, len(payees))
	for _, p := range payees {
		out.Recent.Payees = append(out.Recent.Payees, RecentPayee{Name: p.VendorName, VendorID: p.VendorID, CategoryID: p.CategoryID})
	}
	if auth.IsUUID(a.ID) {
		mode, err := s.q.MyLastPayMode(ctx, a.ID)
		if err != nil && !noRows(err) {
			return List{}, err
		}
		out.Recent.PaymentMode = mode
	}
	if auth.Can(a.Role, auth.PermPurchasesView) {
		picks, err := s.q.ExpensePurchasePicks(ctx)
		if err != nil {
			return List{}, fmt.Errorf("read purchase orders: %w", err)
		}
		out.PurchaseOrders = make([]PurchasePick, 0, len(picks))
		for _, p := range picks {
			out.PurchaseOrders = append(out.PurchaseOrders, PurchasePick{ID: p.ID, Number: fmt.Sprintf("PO-%04d", p.Number), VendorName: p.VendorName})
		}
	}
	out.ScanReady = s.scanReady(ctx)
	return out, nil
}
