package orders

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoice"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

func ptr[T any](x T) *T { return &x }

func TestPieceText(t *testing.T) {
	tests := []struct {
		batch int32
		nos   []int32
		want  string
	}{
		{0, nil, ""},
		{1, nil, ""},
		{0, []int32{7}, ""},
		{1, []int32{7}, "No. 07 of Batch 01"},
		{2, []int32{7, 8}, "Nos. 07 and 08 of Batch 02"},
		{12, []int32{3, 4, 15}, "Nos. 03, 04 and 15 of Batch 12"},
	}
	for _, tt := range tests {
		if got := pieceText(tt.batch, tt.nos); got != tt.want {
			t.Errorf("pieceText(%d, %v) = %q, want %q", tt.batch, tt.nos, got, tt.want)
		}
	}
}

func testOrder() dbq.OrderGetRow {
	paid := time.Date(2026, 11, 12, 20, 30, 0, 0, time.UTC) // 13 Nov 2026, 2:00 AM IST
	return dbq.OrderGetRow{Number: ptr("NRV-1140"), Email: "test@example.invalid", ShipName: "Test Shopper", ShipPhone: "+919876543210",
		ShipLine1: "12 New Road", ShipLine2: "Sector 4", ShipCity: "Noida", ShipStateCode: "09", ShipPincode: "201301",
		Gstin: "", PaidAt: pgtype.Timestamptz{Time: paid, Valid: true}, TotalPaise: ptr(int64(349900)),
		ShippingPaise: ptr(int64(0)), DiscountPaise: ptr(int64(0))}
}

func hatLine() dbq.OrderInvoiceLinesRow {
	return dbq.OrderInvoiceLinesRow{ProductName: ptr("Ranch Felt Hat"), Sku: ptr("HAT-RANCH-M"), Size: ptr("M"), Colour: ptr("Black"),
		UnitPricePaise: ptr(int64(349900)), Quantity: ptr(int32(1)), ProductID: "0190a000-0000-7000-8000-000000000001",
		VariantID: "0190a000-0000-7000-8000-000000000002", HsnCode: ptr("6505"), GstRateBp: ptr(int32(1800))}
}

func TestOrderInvoice(t *testing.T) {
	boots := hatLine()
	boots.ProductName, boots.Sku, boots.Colour = ptr("Ranch Boot"), ptr("BOOT-RANCH-9"), ptr("")
	boots.Size, boots.HsnCode, boots.GstRateBp = ptr("UK 9"), ptr("6403"), ptr(int32(500))
	boots.GstOverRateBp, boots.GstBandLimitPaise, boots.NetQuantityUnit = ptr(int32(1800)), ptr(int64(250000)), ptr("pair")
	boots.BatchNumber, boots.PieceNos, boots.Quantity = 1, []int32{7, 8}, ptr(int32(2))

	o := testOrder()
	o.TotalPaise = ptr(int64(349900 + 2*349900))
	in, err := orderInvoice(o, []dbq.OrderInvoiceLinesRow{hatLine(), boots})
	if err != nil {
		t.Fatal(err)
	}
	if in.Source != invoice.SourceOrder || in.Reference != "NRV-1140" || !in.ShipSame || in.BillState != "09" || in.BuyerName != "Test Shopper" {
		t.Fatalf("header = %+v", in)
	}
	if in.Notes != "Paid in full on 13 Nov 2026." {
		t.Errorf("notes = %q, want the paid day in IST", in.Notes)
	}
	if got := in.Lines[0].Description; got != "Ranch Felt Hat, M, Black" {
		t.Errorf("hat = %q", got)
	}
	b := in.Lines[1]
	if b.Description != "Ranch Boot, UK 9, Nos. 07 and 08 of Batch 01" || b.Unit != "PRS" || b.Quantity != 2 || b.RateBP != 500 ||
		b.OverRateBP == nil || *b.OverRateBP != 1800 || b.BandLimitPaise == nil || *b.BandLimitPaise != 250000 {
		t.Errorf("boots = %+v", b)
	}
	// The order's invoice must pass the invoice engine's own checks, so Pack never fails on a well formed order.
	clean, bad := in.Clean()
	if len(bad) > 0 {
		t.Fatalf("clean: %v", bad)
	}
	if miss := clean.Missing(); len(miss) > 0 {
		t.Fatalf("missing: %v", miss)
	}
	if clean.BuyerPhone != "9876543210" {
		t.Errorf("phone = %q", clean.BuyerPhone)
	}
}

func TestOrderInvoiceRefused(t *testing.T) {
	tests := []struct {
		name string
		edit func(*dbq.OrderInvoiceLinesRow)
		want string
	}{
		{"no HSN and rate", func(l *dbq.OrderInvoiceLinesRow) { l.HsnCode, l.GstRateBp = nil, nil }, "Add the HSN code and GST rate to Ranch Felt Hat in Products first."},
		{"no HSN", func(l *dbq.OrderInvoiceLinesRow) { l.HsnCode = nil }, "Add the HSN code to Ranch Felt Hat in Products first."},
		{"no rate", func(l *dbq.OrderInvoiceLinesRow) { l.GstRateBp = nil }, "Add the GST rate to Ranch Felt Hat in Products first."},
		{"product gone", func(l *dbq.OrderInvoiceLinesRow) { l.ProductID = "" }, "Ranch Felt Hat is no longer in Products"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := hatLine()
			tt.edit(&l)
			_, err := orderInvoice(testOrder(), []dbq.OrderInvoiceLinesRow{l})
			var p *httpapi.Problem
			if !errors.As(err, &p) || p.Code != "INVOICE_NOT_READY" || !strings.HasPrefix(p.Message, tt.want) {
				t.Fatalf("err = %v, want %q", err, tt.want)
			}
		})
	}
	if _, err := orderInvoice(testOrder(), nil); err == nil {
		t.Error("an order with no lines was given an invoice")
	}
	// What the shopper paid must be what the invoice says: delivery, an order saving its lines do not carry or a
	// different total is refused.
	for name, edit := range map[string]func(*dbq.OrderGetRow){
		"delivery charge":          func(o *dbq.OrderGetRow) { o.ShippingPaise, o.TotalPaise = ptr(int64(5000)), ptr(int64(354900)) },
		"a saving not on the line": func(o *dbq.OrderGetRow) { o.DiscountPaise, o.TotalPaise = ptr(int64(5000)), ptr(int64(344900)) },
		"other total":              func(o *dbq.OrderGetRow) { o.TotalPaise = ptr(int64(349800)) },
	} {
		o := testOrder()
		edit(&o)
		var p *httpapi.Problem
		if _, err := orderInvoice(o, []dbq.OrderInvoiceLinesRow{hatLine()}); !errors.As(err, &p) || p.Code != "INVOICE_NOT_READY" {
			t.Errorf("%s: err = %v, want INVOICE_NOT_READY", name, err)
		}
	}
}

// Phase 7, 7d: an order with a redeem code is invoiced with each line's saving, and its total is what was paid.
func TestOrderInvoiceWithACode(t *testing.T) {
	hat := hatLine()
	hat.DiscountPaise = ptr(int64(52400)) // 15% of ₹3,499 in whole rupees: ₹524
	o := testOrder()
	o.DiscountPaise, o.TotalPaise = ptr(int64(52400)), ptr(int64(349900-52400))
	in, err := orderInvoice(o, []dbq.OrderInvoiceLinesRow{hat})
	if err != nil {
		t.Fatal(err)
	}
	if l := in.Lines[0]; l.PricePaise != 349900 || l.DiscountPaise != 52400 {
		t.Errorf("line = price %d, saving %d", l.PricePaise, l.DiscountPaise)
	}
	// A line saving that does not reach the order's total is refused, never invoiced for the wrong amount.
	o.TotalPaise = ptr(int64(349900))
	if _, err := orderInvoice(o, []dbq.OrderInvoiceLinesRow{hat}); err == nil {
		t.Error("an order whose lines and total disagree was given an invoice")
	}
}

// A saving on a two piece line is the whole line's, beside a line without one: the invoice keeps each as it is and
// the lines less their savings are what was paid.
func TestOrderInvoiceSavingOnTwoPieces(t *testing.T) {
	belts := hatLine()
	belts.ProductName, belts.Quantity, belts.UnitPricePaise = ptr("Leather Belt"), ptr(int32(2)), ptr(int64(149900))
	belts.DiscountPaise = ptr(int64(44800)) // 15% of ₹1,499 is ₹224 a piece, ₹448 for two
	hat := hatLine()                        // no saving: not covered by the code
	o := testOrder()
	o.DiscountPaise = ptr(int64(44800))
	o.TotalPaise = ptr(int64(2*149900 - 44800 + 349900))
	in, err := orderInvoice(o, []dbq.OrderInvoiceLinesRow{belts, hat})
	if err != nil {
		t.Fatal(err)
	}
	if l := in.Lines[0]; l.Quantity != 2 || l.PricePaise != 149900 || l.DiscountPaise != 44800 {
		t.Errorf("belts = %d × %d less %d", l.Quantity, l.PricePaise, l.DiscountPaise)
	}
	if l := in.Lines[1]; l.DiscountPaise != 0 || l.PricePaise != 349900 {
		t.Errorf("hat = %d less %d", l.PricePaise, l.DiscountPaise)
	}
}
