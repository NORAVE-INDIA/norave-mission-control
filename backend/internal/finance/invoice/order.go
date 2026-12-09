package invoice

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"time"
	"unicode/utf8"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/eway"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoicepdf"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// An order's invoice (step 13c-1). Packing issues it in the same save as the move to packed, so an order is never
// packed without its invoice and an invoice never stands for an order that did not move. The invoice's reference is
// the order number, and the series allows one issued invoice per reference.

// noID matches no invoice: the reference check below looks at every issued invoice.
const noID = "00000000-0000-0000-0000-000000000000"

// OrderInvoice is the invoice an order's page shows.
type OrderInvoice struct {
	ID     string `json:"id"`
	Number string `json:"number"`
	Status string `json:"status"` // issued or cancelled
	// CreditNote is the latest credit note: the order refunded after it left us (13b-3d), or a settled return (5b5).
	CreditNote *CreditNote `json:"credit_note"`
	// CreditNotes is every credit note of the invoice, in series order (one per settled return).
	CreditNotes []CreditNote `json:"credit_notes"`
	// EwayNeeded: over its e-way bill limit, so the parcel needs one before it ships (13e).
	EwayNeeded bool `json:"eway_needed"`
}

// notReady refuses an order's invoice in plain words, with the first thing to fix. The invoice form's field names
// mean nothing on the order's page, so the message carries it alone.
func notReady(fields map[string]string) error {
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return problem(http.StatusUnprocessableEntity, "INVOICE_NOT_READY", "The invoice cannot be made from this order: "+fields[keys[0]], nil)
}

// IssueForOrder makes and issues an order's invoice inside the caller's transaction and answers its id and number.
// An invoice already issued for the order number is kept, never a second one.
func (s *Service) IssueForOrder(ctx context.Context, q *dbq.Queries, actor Actor, in Input) (string, string, error) {
	in, bad := in.Clean()
	if len(bad) > 0 {
		return "", "", notReady(bad)
	}
	if miss := in.Missing(); len(miss) > 0 {
		return "", "", notReady(miss)
	}
	dup, err := q.IssuedForReference(ctx, dbq.IssuedForReferenceParams{Reference: in.Reference, ID: noID})
	if err == nil {
		// One made by hand for this order is kept only when it is for what the shopper paid.
		if dup.TotalPaise != grossOf(in.Lines) {
			return "", "", problem(http.StatusConflict, "INVOICE_NOT_READY", fmt.Sprintf(
				"Invoice %s was already issued for %s with a different total. Cancel it in Invoices first, then pack.", deref(dup.Number), in.Reference), nil)
		}
		return dup.ID, deref(dup.Number), nil
	}
	if !noRows(err) {
		return "", "", fmt.Errorf("check for the order's invoice: %w", err)
	}
	id, err := s.draftIn(ctx, q, actor, "", in)
	if err != nil {
		return "", "", plain(err)
	}
	number, _, err := s.issueIn(ctx, q, actor, id)
	return id, number, plain(err)
}

// grossOf is what the lines add up to with GST included, which is what an invoice's total is.
func grossOf(lines []LineInput) int64 {
	var t int64
	for _, l := range lines {
		t += l.PricePaise*int64(l.Quantity) - l.DiscountPaise
	}
	return t
}

// plain turns an invoice form error tied to a field (the order's page has no such field) into one message.
func plain(err error) error {
	var p *httpapi.Problem
	if errors.As(err, &p) && len(p.Fields) > 0 {
		return notReady(p.Fields)
	}
	return err
}

// CancelForOrder cancels the order's issued invoice inside the caller's transaction, when it has one, and answers
// its number ("" when there was none).
func (s *Service) CancelForOrder(ctx context.Context, q *dbq.Queries, actor Actor, reference, reason string) (string, error) {
	dup, err := q.IssuedForReference(ctx, dbq.IssuedForReferenceParams{Reference: reference, ID: noID})
	if noRows(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("find the order's invoice: %w", err)
	}
	reason = line(reason)
	if utf8.RuneCountInString(reason) > 300 {
		reason = string([]rune(reason)[:300])
	}
	return cancelIn(ctx, q, actor, dup.ID, reason)
}

// OfOrder is the order's invoice, or nil when it has none yet.
func (s *Service) OfOrder(ctx context.Context, reference string) (*OrderInvoice, error) {
	r, err := s.q.InvoiceForOrder(ctx, reference)
	if noRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find the order's invoice: %w", err)
	}
	notes, err := s.creditsOf(ctx, r.ID)
	if err != nil {
		return nil, err
	}
	var cn *CreditNote
	if len(notes) > 0 {
		cn = &notes[len(notes)-1]
	}
	limits, err := eway.Limits(ctx, s.q)
	if err != nil {
		return nil, err
	}
	return &OrderInvoice{ID: r.ID, Number: deref(r.Number), Status: r.Status, CreditNote: cn, CreditNotes: notes,
		EwayNeeded: r.Status == "issued" && eway.Needed(r.TotalPaise, r.Interstate, limits)}, nil
}

// Specimen prints what a test order's invoice looks like, marked as a test, outside the series. Nothing is saved
// and no number is taken.
func (s *Service) Specimen(ctx context.Context, in Input) (PDF, error) {
	d, err := s.SpecimenDoc(ctx, in)
	if err != nil {
		return PDF{}, err
	}
	b, err := invoicepdf.Render(d)
	if err != nil {
		return PDF{}, fmt.Errorf("print a test invoice: %w", err)
	}
	return PDF{Number: "Test", FileName: "Test-" + in.Reference + ".pdf", Bytes: b}, nil
}

// SpecimenDoc is a test order's invoice as a document to print, marked as a test, with no number taken: printed on
// its own by Specimen, or with others on batch day (13b-4).
func (s *Service) SpecimenDoc(ctx context.Context, in Input) (invoicepdf.Doc, error) {
	in, bad := in.Clean()
	if len(bad) > 0 {
		return invoicepdf.Doc{}, notReady(bad)
	}
	seller, err := s.q.CurrentSellerProfile(ctx)
	if noRows(err) {
		return invoicepdf.Doc{}, problem(http.StatusUnprocessableEntity, "SELLER_MISSING", "Fill in the seller details before the first invoice.", nil)
	}
	if err != nil {
		return invoicepdf.Doc{}, fmt.Errorf("read seller details: %w", err)
	}
	sl := snapshot(seller)
	if sl.BrandName, err = brandName(ctx, s.q); err != nil {
		return invoicepdf.Doc{}, err
	}
	sl.Footer = closingLine(sl)
	p, err := preview(in, sl.StateCode, in.PlaceOfSupply())
	if err != nil {
		return invoicepdf.Doc{}, err
	}
	inv := Invoice{Input: in, PlaceOfSupply: p.PlaceOfSupply, PlaceName: p.PlaceName, Interstate: p.Interstate, Totals: p.Totals,
		AmountWords: p.AmountWords, HSNSummary: p.HSNSummary}
	for i, t := range p.Lines {
		inv.SavedLines = append(inv.SavedLines, Line{LineInput: in.Lines[i], RateApplied: t.RateBP, TaxablePaise: t.TaxablePaise,
			CGSTPaise: t.CGSTPaise, SGSTPaise: t.SGSTPaise, IGSTPaise: t.IGSTPaise, TotalPaise: t.GrossPaise})
	}
	var sig []byte
	if sl.SignatureID != nil {
		if r, err := s.q.GetSellerSignature(ctx, *sl.SignatureID); err == nil {
			sig = r.Png
		}
	}
	now := s.now()
	d := docFrom(inv, sl, sig, "Test", day(now).Format(time.DateOnly), now)
	d.Specimen = true
	return d, nil
}
