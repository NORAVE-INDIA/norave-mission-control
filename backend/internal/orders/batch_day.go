package orders

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoice"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoicepdf"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Batch day (13b-4): many orders packed at once. Each order is packed on its own, exactly as Mark packed on its page
// does (its invoice issued in the same save), so one order refused never stops the rest.

// MaxTogether is how many orders one batch action takes, so a save stays quick.
const MaxTogether = 50

// PackItem is one chosen order: its id and the version the person saw.
type PackItem struct {
	ID      string `json:"id" validate:"max=40"`
	Version int    `json:"version" validate:"min=1"`
}

// PackResult is what happened to one chosen order: packed (with its new version and invoice) or refused, and why.
type PackResult struct {
	ID            string `json:"id"`
	Packed        bool   `json:"packed"`
	Version       int    `json:"version,omitempty"`
	InvoiceNumber string `json:"invoice_number,omitempty"`
	Code          string `json:"code,omitempty"`
	Message       string `json:"message,omitempty"`
}

// PackMany packs the chosen orders into the same kind of box, one by one, and answers each order's outcome.
func (s *Service) PackMany(ctx context.Context, a Actor, items []PackItem, box Box) ([]PackResult, error) {
	if len(items) == 0 || len(items) > MaxTogether {
		return nil, problem(http.StatusBadRequest, "VALIDATION", "Choose between 1 and 50 orders.")
	}
	// The box is the same for all: a wrong one is said once, before any order is touched.
	if err := box.check(); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := make([]PackResult, 0, len(items))
	var packed []string
	for _, it := range items {
		if seen[it.ID] {
			continue
		}
		seen[it.ID] = true
		r := PackResult{ID: it.ID}
		if ctx.Err() != nil {
			// The time ran out: the rest are left as they were and said so, never half packed.
			r.Code, r.Message = "NOT_PACKED", "There was not time to pack it. Try it again."
			out = append(out, r)
			continue
		}
		m, err := s.Pack(ctx, a, it.ID, it.Version, box)
		var p *httpapi.Problem
		switch {
		case err == nil:
			r.Packed, r.Version, r.InvoiceNumber = true, m.Version, m.InvoiceNumber
			packed = append(packed, it.ID)
		case errors.As(err, &p):
			r.Code, r.Message = p.Code, p.Message
		default:
			slog.WarnContext(ctx, "An order could not be packed with the others", "order_id", it.ID, "error", err)
			r.Code, r.Message = "NOT_PACKED", "It could not be packed just now. Try it again."
		}
		out = append(out, r)
	}
	// Each order has its own audit row from Pack; this one says they were packed together, and by whom.
	if len(packed) > 0 {
		if err := audit.Record(context.WithoutCancel(ctx), s.q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionOrdersPackedTogether, Entity: "order",
			After: map[string]any{"orders": packed, "packed": len(packed), "refused": len(out) - len(packed), "parcel": box.audit()}}); err != nil {
			slog.ErrorContext(ctx, "Orders packed together but the batch audit row was not written", "error", err)
		}
	}
	return out, nil
}

// chosenIDs reads the chosen orders from a comma separated list: 1 to 50 order ids, each once, in the order given.
func chosenIDs(list string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, id := range strings.Split(list, ",") {
		id = strings.ToLower(strings.TrimSpace(id))
		if id == "" || seen[id] {
			continue
		}
		if !uuidRe.MatchString(id) {
			return nil, notFound()
		}
		seen[id] = true
		out = append(out, id)
	}
	if len(out) == 0 || len(out) > MaxTogether {
		return nil, problem(http.StatusBadRequest, "VALIDATION", "Choose between 1 and 50 orders.")
	}
	return out, nil
}

// InvoicesTogether prints the invoices of the chosen orders in one file, in the order chosen: each issued invoice
// as its stored original (what a single download gives), a test order's as its test copy. An order
// without an invoice is named, and nothing prints until it is left out. Audited once, naming every invoice.
func (s *Service) InvoicesTogether(ctx context.Context, a Actor, list string) (invoice.PDF, error) {
	ids, err := chosenIDs(list)
	if err != nil {
		return invoice.PDF{}, err
	}
	if s.inv == nil {
		return invoice.PDF{}, problem(http.StatusServiceUnavailable, "INVOICES_NOT_SET_UP", "Invoices are not set up here yet.")
	}
	// The orders first: tax invoices and test copies never share a file, so a test page never goes out with real
	// ones, and a mixed batch is refused before anything is printed.
	orders := make([]dbq.OrderGetRow, 0, len(ids))
	tests := 0
	for _, id := range ids {
		o, err := s.q.OrderGet(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && o.Number == nil) {
			return invoice.PDF{}, notFound()
		}
		if err != nil {
			return invoice.PDF{}, fmt.Errorf("read order: %w", err)
		}
		if v(o.IsTest) {
			tests++
		}
		orders = append(orders, o)
	}
	if tests > 0 && tests < len(ids) {
		return invoice.PDF{}, problem(http.StatusConflict, "TEST_AND_REAL", "Test orders' invoices are test copies. Print them on their own.")
	}
	files := make([][]byte, 0, len(ids))
	numbers := make([]string, 0, len(ids))
	var realIDs, realNumbers []string // the real invoices, noted as printed once the file is made
	for i, o := range orders {
		if v(o.IsTest) {
			in, err := s.invoiceInput(ctx, ids[i])
			if err != nil {
				return invoice.PDF{}, named(v(o.Number), err)
			}
			d, err := s.inv.SpecimenDoc(ctx, in)
			if err != nil {
				return invoice.PDF{}, named(v(o.Number), err)
			}
			b, err := invoicepdf.Render(d)
			if err != nil {
				return invoice.PDF{}, named(v(o.Number), err)
			}
			files, numbers = append(files, b), append(numbers, d.Number)
			continue
		}
		ref, err := s.inv.OfOrder(ctx, v(o.Number))
		if err != nil {
			return invoice.PDF{}, err
		}
		switch {
		case ref == nil:
			return invoice.PDF{}, problem(http.StatusConflict, "NO_INVOICE", v(o.Number)+" has no invoice yet. Pack it first, or leave it out.")
		case ref.Status != "issued":
			return invoice.PDF{}, problem(http.StatusConflict, "INVOICE_CANCELLED", v(o.Number)+"'s invoice is cancelled. Print it from its page, or leave it out.")
		}
		p, err := s.inv.IssuedPDF(ctx, ref.ID)
		if err != nil {
			return invoice.PDF{}, named(v(o.Number), err)
		}
		files, numbers = append(files, p.Bytes), append(numbers, p.Number)
		realIDs, realNumbers = append(realIDs, ref.ID), append(realNumbers, p.Number)
	}
	b, err := invoicepdf.Join(files, time.Now())
	if err != nil {
		return invoice.PDF{}, fmt.Errorf("print the invoices: %w", err)
	}
	for i, id := range realIDs {
		if err := s.inv.NotePrinted(ctx, invoiceActor(a), id, realNumbers[i]); err != nil {
			return invoice.PDF{}, err
		}
	}
	// Who took a copy of tax documents is kept, as for one invoice.
	if err := audit.Record(ctx, s.q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionInvoicesPrintedTogether, Entity: "order",
		After: map[string]any{"invoices": numbers, "orders": ids}}); err != nil {
		return invoice.PDF{}, err
	}
	return invoice.PDF{Number: "Invoices", FileName: fmt.Sprintf("Invoices-%d-orders.pdf", len(files)), Bytes: b}, nil
}

// LabelsTogether prints the piece labels of the chosen orders in one file, in the order chosen. Test orders' labels
// are marked as a test, so they print on their own: a mix is refused rather than marking a real box as a test.
func (s *Service) LabelsTogether(ctx context.Context, list, sheet string) (invoice.PDF, error) {
	ids, err := chosenIDs(list)
	if err != nil {
		return invoice.PDF{}, err
	}
	if sheet != invoicepdf.SheetLabel {
		sheet = invoicepdf.SheetA4
	}
	var all []invoicepdf.PieceLabel
	tests := 0
	for _, id := range ids {
		labels, number, test, err := s.orderLabels(ctx, id)
		if err != nil {
			return invoice.PDF{}, named(number, err)
		}
		if test {
			tests++
		}
		all = append(all, labels...)
	}
	if tests > 0 && tests < len(ids) {
		return invoice.PDF{}, problem(http.StatusConflict, "TEST_AND_REAL", "Test orders' labels are marked as a test. Print them on their own.")
	}
	b, err := s.renderLabels(ctx, all, sheet, tests > 0)
	if err != nil {
		return invoice.PDF{}, err
	}
	return invoice.PDF{Number: "Labels", FileName: fmt.Sprintf("Labels-%d-orders.pdf", len(ids)), Bytes: b}, nil
}

// named puts the order's number in front of a refusal, so with many orders chosen the person knows which one to put
// right or leave out.
func named(number string, err error) error {
	var p *httpapi.Problem
	if number == "" || !errors.As(err, &p) {
		return err
	}
	out := *p
	out.Message = number + ": " + p.Message
	return &out
}

// Handover prints the courier's handover list for the chosen dispatched orders, in the order chosen. An order not on
// its way is refused by name. It names shoppers and their towns, so every print is in the audit log.
func (s *Service) Handover(ctx context.Context, a Actor, list string) (invoice.PDF, error) {
	ids, err := chosenIDs(list)
	if err != nil {
		return invoice.PDF{}, err
	}
	rows, err := s.q.HandoverLines(ctx, ids)
	if err != nil {
		return invoice.PDF{}, fmt.Errorf("read the orders to hand over: %w", err)
	}
	if len(rows) != len(ids) {
		return invoice.PDF{}, notFound()
	}
	h := invoicepdf.Handover{Day: time.Now()}
	couriers := map[string]bool{}
	numbers := make([]string, 0, len(rows))
	for _, r := range rows {
		switch {
		case v(r.Status) != "shipped":
			return invoice.PDF{}, problem(http.StatusConflict, "NOT_ON_ITS_WAY", r.Number+" is not on its way. Dispatch it first, or leave it out.")
		case v(r.IsTest):
			return invoice.PDF{}, problem(http.StatusConflict, "TEST_ORDER", r.Number+" is a test order: no courier collects it. Leave it out.")
		case r.Awb == "":
			return invoice.PDF{}, problem(http.StatusConflict, "NO_TRACKING", r.Number+" has no tracking number. Correct the tracking on its page first.")
		}
		h.Rows = append(h.Rows, invoicepdf.HandoverRow{Number: r.Number, Name: r.FirstName, City: r.ShipCity, Pincode: r.ShipPincode, Tracking: r.Awb, WeightG: int(r.WeightG)})
		couriers[r.Courier] = true
		numbers = append(numbers, r.Number)
	}
	// One list is signed by one courier's person, so it holds one courier's parcels.
	if len(couriers) > 1 {
		return invoice.PDF{}, problem(http.StatusConflict, "SEVERAL_COURIERS", "These orders go with different couriers. Print one list for each courier.")
	}
	h.Courier = rows[0].Courier
	if h.Brand, err = s.brand(ctx); err != nil {
		return invoice.PDF{}, err
	}
	b, err := invoicepdf.RenderHandover(h)
	if err != nil {
		return invoice.PDF{}, fmt.Errorf("print the handover list: %w", err)
	}
	if err := audit.Record(ctx, s.q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionHandoverPrinted, Entity: "order",
		After: map[string]any{"orders": numbers, "ids": ids}}); err != nil {
		return invoice.PDF{}, err
	}
	return invoice.PDF{Number: "Handover", FileName: fmt.Sprintf("Handover-%d-parcels.pdf", len(rows)), Bytes: b}, nil
}
