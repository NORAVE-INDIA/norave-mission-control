package expenses

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoicepdf"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/csvsafe"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	sitepkg "github.com/NORAVE-INDIA/norave-mission-control/backend/internal/site"
)

// File is a download: its name, its type and its bytes.
type File struct {
	Name  string
	Type  string // the Content-Type to send it with
	Bytes []byte
}

var payModeLabel = map[string]string{"upi": "UPI", "bank": "Bank transfer", "card": "Card", "cash": "Cash", "other": "Other"}

// sheetRupees writes paise as a plain number a spreadsheet adds up (1180.00), never through a float.
func sheetRupees(p int64) string {
	return fmt.Sprintf("%d.%02d", p/100, p%100) // amounts on an expense are never below zero
}

// Formats a month can be downloaded in (9e3): a spreadsheet, the printed report, or the report as Markdown text.
var exportTypes = map[string]string{"csv": "text/csv; charset=utf-8", "pdf": "application/pdf", "md": "text/markdown; charset=utf-8"}

// Export is a month of recorded expenses as a file (9e3), oldest first, for whoever may see expenses: a CSV (every
// text cell through csvsafe), the printed PDF in the invoice's hand, or the same report as Markdown. The route asks for
// a fresh code first, and the audit row holds the month, the format and how many, never the rows.
func (s *Service) Export(ctx context.Context, a Actor, m, format string) (File, error) {
	if !auth.Allowed(a.Role, a.Partner, auth.PermExpensesView) {
		return File{}, problem(http.StatusForbidden, "FORBIDDEN", "Your role does not allow this.", nil)
	}
	if format == "" {
		format = "csv"
	}
	if _, ok := exportTypes[format]; !ok {
		return File{}, problem(http.StatusBadRequest, "BAD_FORMAT", "Choose a spreadsheet, a PDF or Markdown.", nil)
	}
	month, from, to := monthRange(m, s.now())
	var file File
	n := 0
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		rows, err := q.ExpenseMonthExport(ctx, dbq.ExpenseMonthExportParams{FromDate: day(from), ToDate: day(to)})
		if err != nil {
			return fmt.Errorf("read the month to download: %w", err)
		}
		n = len(rows)
		var body []byte
		if format == "csv" {
			if body, err = monthCSV(rows); err != nil {
				return err
			}
		} else {
			r, err := s.report(ctx, q, a, from, to, rows)
			if err != nil {
				return err
			}
			if format == "md" {
				body = monthMarkdown(r)
			} else if body, err = invoicepdf.RenderExpenses(r); err != nil {
				return fmt.Errorf("print the month: %w", err)
			}
		}
		file = File{Name: "norave-expenses-" + month + "." + format, Type: exportTypes[format], Bytes: body}
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionExpensesExported, Entity: audit.EntityExpense,
			EntityID: month, After: map[string]any{"month": month, "format": format, "expenses": n}})
	})
	if err == nil {
		slog.InfoContext(ctx, fmt.Sprintf("Expenses of %s downloaded by %s as %s", month, a.Name, strings.ToUpper(format)), "expenses", strconv.Itoa(n))
	}
	return file, err
}

func paidByOf(r dbq.ExpenseMonthExportRow) string {
	if r.PaidBy == "partner" {
		return r.PaidByName
	}
	return "The company"
}

func gstOf(r dbq.ExpenseMonthExportRow) int64 {
	return r.CgstPaise + r.SgstPaise + r.IgstPaise + r.CessPaise
}

// monthCSV is the spreadsheet: every field, amounts as plain numbers, every cell safe to open.
func monthCSV(rows []dbq.ExpenseMonthExportRow) ([]byte, error) {
	var buf bytes.Buffer
	// A byte order mark first, so Excel reads "Café" as written rather than guessing an old encoding.
	buf.WriteString("\ufeff")
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"Date", "Paid to", "Seller GSTIN", "Bill number", "Bill date", "Category", "What for", "Paid with", "Paid by",
		"Taxable value", "CGST", "SGST", "IGST", "Cess", "Total", "GST can be claimed", "Input credit", "Split", "Added by"})
	for _, r := range rows {
		billDate := ""
		if r.BillDate.Valid {
			billDate = r.BillDate.Time.Format("2 Jan 2006")
		}
		// Blank when the bill had no GST: there is nothing to claim either way. Then where its credit stands (11d).
		claim, credit := "", ""
		if gstOf(r) > 0 {
			claim = map[bool]string{true: "Yes", false: "No"}[r.InputCredit == "eligible"]
			credit = creditWords(creditOf(creditFacts{gst: gstOf(r), eligible: r.InputCredit == "eligible", gstin: r.VendorGstin, bill: r.BillNumber,
				reverse: r.ReverseCharge, recurring: r.Recurring, mark: r.CreditState, month: r.Gstr2bMonth}))
		}
		_ = w.Write(csvsafe.Row(r.ExpenseDate.Time.Format("2 Jan 2006"), r.VendorName, r.VendorGstin, r.BillNumber, billDate, r.CategoryName,
			r.Description, payModeLabel[r.PaymentMode], paidByOf(r), sheetRupees(r.TaxablePaise), sheetRupees(r.CgstPaise), sheetRupees(r.SgstPaise),
			sheetRupees(r.IgstPaise), sheetRupees(r.CessPaise), sheetRupees(r.TotalPaise), claim, credit, r.Split, r.CreatedByName))
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, fmt.Errorf("write the month: %w", err)
	}
	return buf.Bytes(), nil
}

// report gathers what the printed month shows: the brand from Brand and site, the figures, the categories, each
// partner's share and every expense.
func (s *Service) report(ctx context.Context, q *dbq.Queries, a Actor, from, to time.Time, rows []dbq.ExpenseMonthExportRow) (invoicepdf.ExpenseReport, error) {
	site, err := q.GetPublishedSite(ctx)
	if err != nil && !noRows(err) {
		return invoicepdf.ExpenseReport{}, fmt.Errorf("read the brand name: %w", err)
	}
	r := invoicepdf.ExpenseReport{Brand: sitepkg.BrandName(site.Payload), Month: from.Format("January 2006"), MadeAt: s.now(), MadeBy: a.Name}
	cats, err := q.ExpenseMonthByCategory(ctx, dbq.ExpenseMonthByCategoryParams{FromDate: day(from), ToDate: day(to)})
	if err != nil {
		return r, fmt.Errorf("read the month by category: %w", err)
	}
	for _, c := range cats {
		r.Categories = append(r.Categories, invoicepdf.ReportCategory{Name: c.Name, TotalPaise: c.TotalPaise, Count: int(c.Expenses)})
	}
	shares, err := q.ExpenseMonthShares(ctx, dbq.ExpenseMonthSharesParams{FromDate: day(from), ToDate: day(to)})
	if err != nil {
		return r, fmt.Errorf("read the partners' shares: %w", err)
	}
	for _, sh := range shares {
		r.Shares = append(r.Shares, invoicepdf.ReportShare{Name: sh.Name, SharePaise: sh.SharePaise})
	}
	for _, row := range rows {
		r.Rows = append(r.Rows, invoicepdf.ReportRow{Day: row.ExpenseDate.Time.Format("2 Jan"), PaidTo: row.VendorName, WhatFor: row.Description,
			Category: row.CategoryName, PaidBy: paidByOf(row), GSTPaise: gstOf(row), TotalPaise: row.TotalPaise})
		r.TotalPaise += row.TotalPaise
		r.GSTPaise += gstOf(row)
	}
	return r, nil
}

// mdCell keeps typed text from breaking a Markdown table or turning into markup or a link.
var mdCell = strings.NewReplacer(`\`, `\\`, "|", `\|`, "\r", " ", "\n", " ", "&", "&amp;", "<", "&lt;", "*", `\*`, "_", `\_`, "`", "\\`", "[", `\[`,
	"://", `:\/\/`, "www.", `www\.`).Replace

// monthMarkdown is the printed report as Markdown text: the figures, where it went, the shares and the ledger.
func monthMarkdown(r invoicepdf.ExpenseReport) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s expenses, %s\n\n", mdCell(r.Brand), r.Month)
	fmt.Fprintf(&b, "Prepared %s by %s.\n\n", r.MadeAt.In(gst.IST).Format("2 Jan 2006, 3:04 PM"), mdCell(r.MadeBy))
	fmt.Fprintf(&b, "| Spent | GST on the bills | Expenses |\n|---:|---:|---:|\n| %s | %s | %d |\n\n", rupees(r.TotalPaise), rupees(r.GSTPaise), len(r.Rows))
	if len(r.Rows) == 0 {
		fmt.Fprintf(&b, "Nothing was recorded in %s.\n", r.Month)
		return []byte(b.String())
	}
	b.WriteString("## Where it went\n\n| Category | Expenses | Amount |\n|---|---:|---:|\n")
	for _, c := range r.Categories {
		fmt.Fprintf(&b, "| %s | %d | %s |\n", mdCell(c.Name), c.Count, rupees(c.TotalPaise))
	}
	if len(r.Shares) > 0 {
		b.WriteString("\n## Each partner's share\n\n| Partner | Share |\n|---|---:|\n")
		for _, sh := range r.Shares {
			fmt.Fprintf(&b, "| %s | %s |\n", mdCell(sh.Name), rupees(sh.SharePaise))
		}
	}
	b.WriteString("\n## Every expense\n\n| Day | Paid to | What for | Category | Paid by | GST | Amount |\n|---|---|---|---|---|---:|---:|\n")
	for _, row := range r.Rows {
		g := ""
		if row.GSTPaise > 0 {
			g = rupees(row.GSTPaise)
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s |\n", row.Day, mdCell(row.PaidTo), mdCell(row.WhatFor), mdCell(row.Category),
			mdCell(row.PaidBy), g, rupees(row.TotalPaise))
	}
	fmt.Fprintf(&b, "| | **Total** | | | | %s | **%s** |\n", rupees(r.GSTPaise), rupees(r.TotalPaise))
	return []byte(b.String())
}
