package orders

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoice"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// The invoice at packing (step 13c-1). A real order's invoice is issued in the same save as Pack, from what the
// shopper bought (the price paid, kept on the line) and each product's HSN code and GST rule; a test order never
// takes a number and prints a specimen instead. A packed order cancelled before it leaves cancels its invoice.

// WithInvoices lets Pack issue the order's invoice and the order page print it.
func (s *Service) WithInvoices(inv *invoice.Service) *Service {
	s.inv = inv
	return s
}

func invoiceActor(a Actor) invoice.Actor { return invoice.Actor{ID: a.ID, Name: a.Name} }

// pieceText is a pre-order line's numbered pieces: "No. 07 of Batch 01", "Nos. 07 and 08 of Batch 01".
func pieceText(batch int32, nos []int32) string {
	if batch <= 0 || len(nos) == 0 {
		return ""
	}
	parts := make([]string, len(nos))
	for i, n := range nos {
		parts[i] = fmt.Sprintf("%02d", n)
	}
	label := "No. " + parts[0]
	if len(parts) > 1 {
		label = "Nos. " + strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
	}
	return fmt.Sprintf("%s of Batch %02d", label, batch)
}

func notReady(msg string) error {
	return problem(http.StatusUnprocessableEntity, "INVOICE_NOT_READY", msg)
}

// errNothingToInvoice: an exchange order that only sends pieces back to the shopper (5b5) supplies nothing, so it is
// packed without an invoice.
var errNothingToInvoice = problem(http.StatusNotFound, "NO_INVOICE", "This exchange order only sends pieces back to the shopper, so it has no invoice.")

// orderInvoice is the invoice an order gets, or what to fix first, in plain words. Delivery is free at checkout,
// so the invoice holds the pieces only; the address is the delivery address, which is also the billing address.
// An exchange order (5b5) is invoiced at the price of the pieces it supplies, which the returned pieces paid for
// (their credit note takes the first sale back), so its total of nothing paid is not checked against its lines.
func orderInvoice(o dbq.OrderGetRow, lines []dbq.OrderInvoiceLinesRow) (invoice.Input, error) {
	in := invoice.Input{
		Source: invoice.SourceOrder, Reference: v(o.Number), BuyerName: o.ShipName, BuyerGSTIN: o.Gstin, BuyerPhone: o.ShipPhone,
		BuyerEmail: o.Email, BillLine1: o.ShipLine1, BillLine2: o.ShipLine2, BillCity: o.ShipCity, BillPincode: o.ShipPincode,
		BillState: o.ShipStateCode, ShipSame: true,
	}
	exchange := o.ExchangeOf != ""
	switch {
	case exchange:
		in.Notes = "Exchange for pieces returned from order " + o.ExchangeOf + ", paid for by them."
	case o.PaidAt.Valid:
		in.Notes = "Paid in full on " + o.PaidAt.Time.In(gst.IST).Format("2 Jan 2006") + "."
	}
	if len(lines) == 0 && exchange {
		return in, errNothingToInvoice
	}
	if len(lines) == 0 {
		return in, notReady("This order has no pieces to put on an invoice.")
	}
	// The invoice holds the pieces, each with its redeem code saving (Phase 7, 7d); delivery is free and not on it
	// yet, so an order with a delivery charge is refused rather than invoiced for the wrong amount.
	if v(o.ShippingPaise) != 0 {
		return in, notReady("This order has a delivery charge, which the invoice does not carry yet.")
	}
	var sum int64
	for _, l := range lines {
		name := v(l.ProductName)
		if l.ProductID == "" {
			return in, notReady(name + " is no longer in Products, so its HSN code and GST rate are not known.")
		}
		switch {
		case l.HsnCode == nil && l.GstRateBp == nil:
			return in, notReady("Add the HSN code and GST rate to " + name + " in Products first.")
		case l.HsnCode == nil:
			return in, notReady("Add the HSN code to " + name + " in Products first.")
		case l.GstRateBp == nil:
			return in, notReady("Add the GST rate to " + name + " in Products first.")
		}
		desc := name
		for _, part := range []string{strings.TrimSpace(v(l.Size)), strings.TrimSpace(v(l.Colour)), pieceText(l.BatchNumber, l.PieceNos)} {
			if part != "" {
				desc += ", " + part
			}
		}
		pid, vid := l.ProductID, l.VariantID
		li := invoice.LineInput{ProductID: &pid, VariantID: &vid, SKU: v(l.Sku), Description: desc, HSN: *l.HsnCode,
			Quantity: int(v(l.Quantity)), Unit: invoice.UnitOf(l.NetQuantityUnit), PricePaise: v(l.UnitPricePaise),
			DiscountPaise: v(l.DiscountPaise), RateBP: int(*l.GstRateBp), BandLimitPaise: l.GstBandLimitPaise}
		if l.GstOverRateBp != nil {
			r := int(*l.GstOverRateBp)
			li.OverRateBP = &r
		}
		in.Lines = append(in.Lines, li)
		sum += li.PricePaise*int64(li.Quantity) - li.DiscountPaise
	}
	// What was paid, to the paisa: the lines less their savings are the order's total.
	if sum != v(o.TotalPaise) && !exchange {
		return in, notReady("The pieces of this order do not add up to what the shopper paid, so no invoice is made.")
	}
	return in, nil
}

// invoiceInput reads an order and builds its invoice.
func (s *Service) invoiceInput(ctx context.Context, id string) (invoice.Input, error) {
	o, err := s.q.OrderGet(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return invoice.Input{}, notFound()
	}
	if err != nil {
		return invoice.Input{}, fmt.Errorf("read order: %w", err)
	}
	lines, err := s.q.OrderInvoiceLines(ctx, id)
	if err != nil {
		return invoice.Input{}, fmt.Errorf("read order lines: %w", err)
	}
	return orderInvoice(o, lines)
}

// InvoicePDF is the order's invoice to print: the issued (or cancelled) one, or a test order's specimen.
func (s *Service) InvoicePDF(ctx context.Context, a Actor, id string, view bool) (invoice.PDF, error) {
	if !uuidRe.MatchString(id) {
		return invoice.PDF{}, notFound()
	}
	if s.inv == nil {
		return invoice.PDF{}, problem(http.StatusServiceUnavailable, "INVOICES_NOT_SET_UP", "Invoices are not set up here yet.")
	}
	o, err := s.q.OrderGet(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && o.Number == nil) {
		return invoice.PDF{}, notFound()
	}
	if err != nil {
		return invoice.PDF{}, fmt.Errorf("read order: %w", err)
	}
	if v(o.IsTest) {
		in, err := s.invoiceInput(ctx, id)
		if err != nil {
			return invoice.PDF{}, err
		}
		return s.inv.Specimen(ctx, in)
	}
	ref, err := s.inv.OfOrder(ctx, v(o.Number))
	if err != nil {
		return invoice.PDF{}, err
	}
	if ref == nil {
		return invoice.PDF{}, problem(http.StatusNotFound, "NO_INVOICE", "This order has no invoice. A real order gets one when it is packed.")
	}
	return s.inv.Download(ctx, invoiceActor(a), ref.ID, view)
}

// CreditNotePDF answers a credit note of the order: the one named by note (its id, as the order page lists them),
// else the latest. An order refunded after it left us has one (13b-3d); each settled return adds one (5b5).
func (s *Service) CreditNotePDF(ctx context.Context, a Actor, id, note string) (invoice.PDF, error) {
	if !uuidRe.MatchString(id) || s.inv == nil {
		return invoice.PDF{}, notFound()
	}
	o, err := s.q.OrderGet(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && o.Number == nil) {
		return invoice.PDF{}, notFound()
	}
	if err != nil {
		return invoice.PDF{}, fmt.Errorf("read order: %w", err)
	}
	ref, err := s.inv.OfOrder(ctx, v(o.Number))
	if err != nil {
		return invoice.PDF{}, err
	}
	if ref == nil || ref.CreditNote == nil {
		return invoice.PDF{}, problem(http.StatusNotFound, "NO_CREDIT_NOTE", "This order has no credit note. One is made when it is refunded after it left us, or when a return is settled.")
	}
	if note == "" {
		return s.inv.CreditNotePDF(ctx, invoiceActor(a), ref.CreditNote.ID)
	}
	// Only a note of this order's own invoice, so an order's page never prints another order's note.
	for _, cn := range ref.CreditNotes {
		if cn.ID == note {
			return s.inv.CreditNotePDF(ctx, invoiceActor(a), cn.ID)
		}
	}
	return invoice.PDF{}, problem(http.StatusNotFound, "NO_CREDIT_NOTE", "This order has no such credit note.")
}
