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
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/csvsafe"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// The orders download for the CA (S9a-4e): one row per order paid in a range of IST days, as a spreadsheet file.
// Owners, admins and finance only (orders.export), behind a fresh 2FA code on the route, and every download is in
// the audit log. Amounts are plain rupees with two decimals and times are "2026-12-02 3:04 PM", so a spreadsheet adds
// them up and sorts them as dates.

// sheetTime is how a time is written in the file: a spreadsheet reads it as a date, still in 12 hour time.
const sheetTime = "2006-01-02 3:04 PM"

// exportMaxDays is the longest range one download covers: a year, so a financial year fits.
const exportMaxDays = 366

// ExportFile is a download: its file name and bytes.
type ExportFile struct {
	Name  string
	Bytes []byte
}

// ExportAsk is what a person asks to download.
type ExportAsk struct {
	From, To string // YYYY-MM-DD, IST days, both included
	WithTest bool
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
	from, to, err := exportRange(ask.From, ask.To)
	if err != nil {
		return ExportFile{}, err
	}
	rows, err := s.q.OrdersExport(ctx, dbq.OrdersExportParams{FromAt: from, ToAt: to, WithTest: ask.WithTest})
	if err != nil {
		return ExportFile{}, fmt.Errorf("read the orders to download: %w", err)
	}
	body, err := exportCSV(rows)
	if err != nil {
		return ExportFile{}, err
	}
	if err := audit.Record(ctx, s.q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionOrdersExported, Entity: "orders",
		EntityID: ask.From + ".." + ask.To, After: map[string]any{"from": ask.From, "to": ask.To, "test_orders": ask.WithTest, "orders": len(rows)}}); err != nil {
		return ExportFile{}, fmt.Errorf("record the download: %w", err)
	}
	slog.InfoContext(ctx, fmt.Sprintf("Orders downloaded by %s, %d orders", a.Name, len(rows)), "from", ask.From, "to", ask.To, "test_orders", ask.WithTest)
	return ExportFile{Name: fmt.Sprintf("norave-orders-%s-to-%s.csv", ask.From, ask.To), Bytes: body}, nil
}

// exportCSV writes the rows, every text cell guarded so a name is never read as a spreadsheet formula.
func exportCSV(rows []dbq.OrdersExportRow) ([]byte, error) {
	var buf bytes.Buffer
	// The byte order mark makes Excel read the file as UTF-8, so ₹ and accented names come out right.
	buf.WriteString("\uFEFF")
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"Order", "Paid on (IST)", "Status", "Test order", "Name", "State", "Pieces", "Subtotal (₹)", "Delivery (₹)",
		"Discount (₹)", "Total (₹)", "Paid by", "Invoice", "Invoice status", "Refunded (₹)", "Cancelled on (IST)"})
	for _, r := range rows {
		test, cancelled := "No", ""
		if v(r.IsTest) {
			test = "Yes"
		}
		if r.CancelledAt.Valid {
			cancelled = r.CancelledAt.Time.In(alertZone).Format(sheetTime)
		}
		invoiceStatus := map[string]string{"issued": "Issued", "cancelled": "Cancelled"}[r.InvoiceStatus]
		_ = w.Write(csvsafe.Row(v(r.Number), r.PaidAt.Time.In(alertZone).Format(sheetTime), exportStatus[v(r.Status)], test,
			r.ShipName, gst.StateName(r.StateCode), strconv.Itoa(int(r.Pieces)), rupees(v(r.SubtotalPaise)), rupees(v(r.ShippingPaise)),
			rupees(v(r.DiscountPaise)), rupees(v(r.TotalPaise)), exportMethod[r.PayMethod], r.InvoiceNumber, invoiceStatus,
			rupees(r.RefundedPaise), cancelled))
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, fmt.Errorf("write the orders file: %w", err)
	}
	return buf.Bytes(), nil
}
