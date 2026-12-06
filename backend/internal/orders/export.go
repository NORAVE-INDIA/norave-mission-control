package orders

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoicepdf"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/csvsafe"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/site"
)

// The orders download for the CA (S9a-4e): one row per order paid in a range of IST days, as a spreadsheet file.
// Owners, admins and finance only (orders.export), behind a fresh 2FA code on the route, and every download is in
// the audit log. Amounts are plain rupees with two decimals and times are "2026-12-02 3:04 PM", so a spreadsheet adds
// them up and sorts them as dates.

// sheetTime is how a time is written in the file: a spreadsheet reads it as a date, still in 12 hour time.
const sheetTime = "2006-01-02 3:04 PM"

// exportMaxDays is the longest range one download covers: a year, so a financial year fits.
const exportMaxDays = 366

// ExportFile is a download: its file name, type and bytes.
type ExportFile struct {
	Name, Type string
	Bytes      []byte
}

// ExportAsk is what a person asks to download.
type ExportAsk struct {
	From, To string // YYYY-MM-DD, IST days, both included
	WithTest bool
	// Format is csv (the spreadsheet), pdf or md (owner, 6 Dec 2026: every download comes three ways).
	Format string
}

var exportStatus = map[string]string{
	"pending_payment": "Waiting for payment", "paid": "Paid", "packed": "Packed", "shipped": "On its way",
	"delivered": "Delivered", "cancelled": "Cancelled", "returned": "Returned", "refunded": "Refunded",
}

// StatusText is an order's status in the words the screens use ("On its way"), for other parts that show an order.
func StatusText(status string) string { return exportStatus[status] }

var exportMethod = map[string]string{
	"test": "Simulator", "upi": "UPI", "card": "Card", "netbanking": "Netbanking", "wallet": "Wallet", "emi": "EMI", "paylater": "Pay later",
}

// exportRange turns two IST days into the moments they start and end, refusing a range the download cannot take.
func exportRange(from, to string) (time.Time, time.Time, error) {
	f, ferr := time.ParseInLocation(time.DateOnly, from, alertZone)
	t, terr := time.ParseInLocation(time.DateOnly, to, alertZone)
	bad := map[string]string{}
	if ferr != nil {
		bad["from"] = "Choose the first day."
	}
	if terr != nil {
		bad["to"] = "Choose the last day."
	}
	if len(bad) == 0 && t.Before(f) {
		bad["to"] = "The last day comes after the first."
	}
	end := t.AddDate(0, 0, 1)
	if len(bad) == 0 && end.Sub(f) > exportMaxDays*24*time.Hour {
		bad["to"] = "Choose a year or less."
	}
	if len(bad) > 0 {
		return time.Time{}, time.Time{}, fieldProblem(bad)
	}
	return f, end, nil
}

// rupees writes paise as plain rupees for a spreadsheet: 249900 is "2499.00".
func rupees(paise int64) string {
	return fmt.Sprintf("%d.%02d", paise/100, paise%100)
}

// Export writes the orders paid in the days as a spreadsheet file and records the download. Who may: orders.export.
func (s *Service) Export(ctx context.Context, a Actor, role string, ask ExportAsk) (ExportFile, error) {
	if !auth.Can(role, auth.PermOrdersExport) {
		return ExportFile{}, problem(http.StatusForbidden, "FORBIDDEN", "Only owners, admins and finance download orders.")
	}
	format, ok := invoicepdf.Format(ask.Format)
	if !ok {
		return ExportFile{}, problem(invoicepdf.FormatStatus, "BAD_FORMAT", invoicepdf.BadFormat)
	}
	from, to, err := exportRange(ask.From, ask.To)
	if err != nil {
		return ExportFile{}, err
	}
	rows, err := s.q.OrdersExport(ctx, dbq.OrdersExportParams{FromAt: from, ToAt: to, WithTest: ask.WithTest})
	if err != nil {
		return ExportFile{}, fmt.Errorf("read the orders to download: %w", err)
	}
	cells := make([][]string, len(rows))
	for i, r := range rows {
		cells[i] = exportCells(r)
	}
	var body []byte
	switch format {
	case "csv":
		body, err = exportCSV(cells)
	default:
		var brand string
		if brand, err = site.PublishedBrand(ctx, s.q); err != nil {
			return ExportFile{}, err
		}
		t := exportTable(cells, brand, ask, a.Name)
		if format == "md" {
			body = invoicepdf.TableMarkdown(t)
		} else {
			body, err = invoicepdf.RenderTable(t)
		}
	}
	if err != nil {
		return ExportFile{}, fmt.Errorf("write the orders file: %w", err)
	}
	if err := audit.Record(ctx, s.q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionOrdersExported, Entity: "orders",
		EntityID: ask.From + ".." + ask.To, After: map[string]any{"from": ask.From, "to": ask.To, "test_orders": ask.WithTest, "orders": len(rows), "format": format}}); err != nil {
		return ExportFile{}, fmt.Errorf("record the download: %w", err)
	}
	slog.InfoContext(ctx, fmt.Sprintf("Orders downloaded by %s, %d orders", a.Name, len(rows)), "from", ask.From, "to", ask.To, "test_orders", ask.WithTest)
	return ExportFile{Name: fmt.Sprintf("norave-orders-%s-to-%s.%s", ask.From, ask.To, format), Type: invoicepdf.Formats[format], Bytes: body}, nil
}

// exportHead is the spreadsheet's heading row.
var exportHead = []string{"Order", "Paid on (IST)", "Status", "Test order", "Name", "State", "Pieces", "Subtotal (₹)", "Delivery (₹)",
	"Discount (₹)", "Total (₹)", "Paid by", "Invoice", "Invoice status", "Refunded (₹)", "Cancelled on (IST)"}

// exportCells is one order's cells, in exportHead's order, shared by the spreadsheet, the PDF and Markdown.
func exportCells(r dbq.OrdersExportRow) []string {
	test, cancelled := "No", ""
	if v(r.IsTest) {
		test = "Yes"
	}
	if r.CancelledAt.Valid {
		cancelled = r.CancelledAt.Time.In(alertZone).Format(sheetTime)
	}
	invoiceStatus := map[string]string{"issued": "Issued", "cancelled": "Cancelled"}[r.InvoiceStatus]
	return []string{v(r.Number), r.PaidAt.Time.In(alertZone).Format(sheetTime), exportStatus[v(r.Status)], test,
		r.ShipName, gst.StateName(r.StateCode), strconv.Itoa(int(r.Pieces)), rupees(v(r.SubtotalPaise)), rupees(v(r.ShippingPaise)),
		rupees(v(r.DiscountPaise)), rupees(v(r.TotalPaise)), exportMethod[r.PayMethod], r.InvoiceNumber, invoiceStatus,
		rupees(r.RefundedPaise), cancelled}
}

// exportCSV writes the rows, every text cell guarded so a name is never read as a spreadsheet formula.
func exportCSV(cells [][]string) ([]byte, error) {
	var buf bytes.Buffer
	// The byte order mark makes Excel read the file as UTF-8, so ₹ and accented names come out right.
	buf.WriteString("\uFEFF")
	w := csv.NewWriter(&buf)
	_ = w.Write(exportHead)
	for _, c := range cells {
		_ = w.Write(csvsafe.Row(c...))
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, fmt.Errorf("write the orders file: %w", err)
	}
	return buf.Bytes(), nil
}

// exportPrinted are the columns that fit a page (the PDF and Markdown): what a CA reads first.
var exportPrinted = []struct {
	at  int
	col invoicepdf.TableCol
}{{0, invoicepdf.TableCol{Head: "Order", Share: 1.1}}, {1, invoicepdf.TableCol{Head: "Paid on", Share: 1.6}},
	{2, invoicepdf.TableCol{Head: "Status", Share: 1.1}}, {4, invoicepdf.TableCol{Head: "Name", Share: 1.6}},
	{6, invoicepdf.TableCol{Head: "Pieces", Share: 0.6, Right: true}}, {10, invoicepdf.TableCol{Head: "Total (₹)", Share: 1, Right: true}},
	{12, invoicepdf.TableCol{Head: "Invoice", Share: 1.4}}, {14, invoicepdf.TableCol{Head: "Refunded (₹)", Share: 1, Right: true}}}

// exportTable is the orders as a printed list.
func exportTable(cells [][]string, brand string, ask ExportAsk, by string) invoicepdf.Table {
	day := func(d string) string {
		t, err := time.Parse(time.DateOnly, d)
		if err != nil {
			return d
		}
		return t.Format("2 Jan 2006")
	}
	t := invoicepdf.Table{Brand: brand, Kicker: "Orders", Title: day(ask.From) + " to " + day(ask.To), MadeAt: time.Now(), MadeBy: by,
		Empty: "No order was paid in these days.", Note: "Every order paid in these days. The spreadsheet has every column."}
	if ask.WithTest {
		t.Note = "Test orders are included. " + t.Note
	}
	for _, c := range exportPrinted {
		t.Cols = append(t.Cols, c.col)
	}
	for _, row := range cells {
		out := make([]string, len(exportPrinted))
		for i, c := range exportPrinted {
			out[i] = row[c.at]
		}
		t.Rows = append(t.Rows, out)
	}
	return t
}
