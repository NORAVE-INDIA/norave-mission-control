package orders

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

func TestExportRange(t *testing.T) {
	for _, c := range []struct {
		from, to, field string
	}{
		{"2026-04-01", "2027-03-31", ""},   // a financial year
		{"2026-12-02", "2026-12-02", ""},   // one day
		{"2026-01-01", "2027-01-02", "to"}, // over a year
		{"2026-12-05", "2026-12-01", "to"}, // the wrong way round
		{"", "2026-12-01", "from"},
		{"2026-12-01", "1 Dec", "to"},
	} {
		f, to, err := exportRange(c.from, c.to)
		var p *httpapi.Problem
		switch {
		case c.field == "" && err != nil:
			t.Errorf("%s to %s refused: %v", c.from, c.to, err)
		case c.field != "" && (!errors.As(err, &p) || p.Fields[c.field] == ""):
			t.Errorf("%s to %s should be refused on %s: %v", c.from, c.to, c.field, err)
		case c.field == "" && (f.In(alertZone).Hour() != 0 || to.Sub(f) < 24*time.Hour):
			t.Errorf("%s to %s should start at IST midnight and take whole days: %v %v", c.from, c.to, f, to)
		}
	}
}

func TestRupees(t *testing.T) {
	for paise, want := range map[int64]string{249900: "2499.00", 5: "0.05", 0: "0.00", 123456: "1234.56"} {
		if got := rupees(paise); got != want {
			t.Errorf("rupees(%d) = %q, want %q", paise, got, want)
		}
	}
}

func TestExportCSV(t *testing.T) {
	p := func(s string) *string { return &s }
	n := func(i int64) *int64 { return &i }
	yes := true
	paid := pgtype.Timestamptz{Time: time.Date(2026, 12, 2, 9, 30, 0, 0, time.UTC), Valid: true}
	cells := exportCells(dbq.OrdersExportRow{
		Number: p("NRV-1001"), PaidAt: paid, Status: p("shipped"), IsTest: &yes, ShipName: "=HYPERLINK(\"x\")", StateCode: "07",
		Pieces: 2, SubtotalPaise: n(299800), ShippingPaise: n(0), DiscountPaise: n(10000), TotalPaise: n(289800), PayMethod: "upi",
		InvoiceNumber: "INV/26-27/1", InvoiceStatus: "issued", RefundedPaise: 0,
	})
	body, err := exportCSV([][]string{cells})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(body), "\uFEFF") {
		t.Errorf("the file must start with the byte order mark so Excel reads ₹: %q", body[:8])
	}
	lines := strings.Split(strings.TrimSpace(strings.TrimPrefix(string(body), "\uFEFF")), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "Order,Paid on (IST)") {
		t.Fatalf("file: %q", body)
	}
	row := lines[1]
	for _, want := range []string{"NRV-1001", "2026-12-02 3:00 PM", "On its way", "Yes", "Delhi", "2998.00", "100.00", "2898.00", "UPI", "INV/26-27/1", "Issued"} {
		if !strings.Contains(row, want) {
			t.Errorf("row misses %q: %s", want, row)
		}
	}
	if strings.Contains(row, ",=HYPERLINK") {
		t.Errorf("a name must never be read as a formula: %s", row)
	}

	// The PDF and Markdown keep the columns a CA reads first, from the same cells.
	tbl := exportTable([][]string{cells}, "NORAVÉ", ExportAsk{From: "2026-12-01", To: "2026-12-06", WithTest: true}, "QA Owner")
	if tbl.Title != "1 Dec 2026 to 6 Dec 2026" || len(tbl.Cols) != 8 || tbl.Rows[0][0] != "NRV-1001" || tbl.Rows[0][5] != "2898.00" {
		t.Errorf("printed table: %+v", tbl)
	}
	if !strings.Contains(tbl.Note, "Test orders are included") {
		t.Errorf("a download with test orders says so: %q", tbl.Note)
	}
}

func TestExportOnlyForOrdersExport(t *testing.T) {
	s := &Service{}
	for _, role := range []string{"viewer", "editor", "operations"} {
		_, err := s.Export(context.Background(), Actor{ID: "x", Name: "X"}, role, ExportAsk{From: "2026-12-01", To: "2026-12-02"})
		var p *httpapi.Problem
		if !errors.As(err, &p) || p.Status != http.StatusForbidden {
			t.Errorf("%s should be refused: %v", role, err)
		}
	}
}
