package expenses

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/csvsafe"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// File is a download: its name and its bytes.
type File struct {
	Name  string
	Bytes []byte
}

var payModeLabel = map[string]string{"upi": "UPI", "bank": "Bank transfer", "card": "Card", "cash": "Cash", "other": "Other"}

// sheetRupees writes paise as a plain number a spreadsheet adds up (1180.00), never through a float.
func sheetRupees(p int64) string {
	return fmt.Sprintf("%d.%02d", p/100, p%100) // amounts on an expense are never below zero
}

// Export is a month of recorded expenses as a CSV file (9e3), oldest first, for whoever may see expenses. The route asks
// for a fresh code first; every text cell goes through csvsafe, and the audit row holds the month and how many, never the rows.
func (s *Service) Export(ctx context.Context, a Actor, m string) (File, error) {
	if !auth.Allowed(a.Role, a.Partner, auth.PermExpensesView) {
		return File{}, problem(http.StatusForbidden, "FORBIDDEN", "Your role does not allow this.", nil)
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
		var buf bytes.Buffer
		w := csv.NewWriter(&buf)
		_ = w.Write([]string{"Date", "Paid to", "Seller GSTIN", "Bill number", "Bill date", "Category", "What for", "Paid with", "Paid by",
			"Taxable value", "CGST", "SGST", "IGST", "Cess", "Total", "GST can be claimed", "Split", "Added by"})
		for _, r := range rows {
			paidBy := "The company"
			if r.PaidBy == "partner" {
				paidBy = r.PaidByName
			}
			billDate := ""
			if r.BillDate.Valid {
				billDate = r.BillDate.Time.Format("2 Jan 2006")
			}
			// Blank when the bill had no GST: there is nothing to claim either way.
			credit := ""
			if r.CgstPaise+r.SgstPaise+r.IgstPaise+r.CessPaise > 0 {
				credit = map[bool]string{true: "Yes", false: "No"}[r.InputCredit == "eligible"]
			}
			_ = w.Write(csvsafe.Row(r.ExpenseDate.Time.Format("2 Jan 2006"), r.VendorName, r.VendorGstin, r.BillNumber, billDate, r.CategoryName,
				r.Description, payModeLabel[r.PaymentMode], paidBy, sheetRupees(r.TaxablePaise), sheetRupees(r.CgstPaise), sheetRupees(r.SgstPaise),
				sheetRupees(r.IgstPaise), sheetRupees(r.CessPaise), sheetRupees(r.TotalPaise), credit, r.Split, r.CreatedByName))
		}
		w.Flush()
		if err := w.Error(); err != nil {
			return fmt.Errorf("write the month: %w", err)
		}
		file = File{Name: "norave-expenses-" + month + ".csv", Bytes: buf.Bytes()}
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionExpensesExported, Entity: audit.EntityExpense,
			EntityID: month, After: map[string]any{"month": month, "expenses": n}})
	})
	if err == nil {
		slog.InfoContext(ctx, fmt.Sprintf("Expenses of %s downloaded by %s", month, a.Name), "expenses", strconv.Itoa(n))
	}
	return file, err
}
