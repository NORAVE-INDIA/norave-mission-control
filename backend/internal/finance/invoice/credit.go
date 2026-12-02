package invoice

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoicepdf"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Credit notes (13b-3d, CGST Act section 34, Rule 53(1A)): an order refunded after it left us (it came back, or the
// courier lost it) had its supply invoiced at packing, so the invoice is reduced by a credit note. A whole order
// comes back, so the credit note credits the invoice in full: it keeps the invoice's totals and prints its lines.

// CreditPrefix is the credit notes' own series, CN/26-27/00001, consecutive in each financial year.
const CreditPrefix = "CN"

// CreditNote is the credit note an order's page shows.
type CreditNote struct {
	ID     string `json:"id"`
	Number string `json:"number"`
	Date   string `json:"date"` // YYYY-MM-DD
	Reason string `json:"reason"`
}

// creditReason tidies the reason printed on the credit note to one line of at most 300 letters; a credit note is a
// permanent record, so a missing reason is refused, never made up.
func creditReason(s string) (string, error) {
	s = line(s)
	if utf8.RuneCountInString(s) > 300 {
		s = string([]rune(s)[:300])
	}
	if utf8.RuneCountInString(s) < 3 {
		return "", problem(http.StatusUnprocessableEntity, "VALIDATION", "Say why the order is refunded.", map[string]string{"reason": "Say why, in a few words."})
	}
	return s, nil
}

// CreditForOrder credits the order's issued invoice in full, inside the caller's transaction, and answers the credit
// note's number. An order without an issued invoice (a test order, or one packed before invoices) answers "". An
// invoice credited already answers its credit note's number, so asking again never credits twice.
func (s *Service) CreditForOrder(ctx context.Context, q *dbq.Queries, actor Actor, reference, reason string) (string, error) {
	dup, err := q.IssuedForReference(ctx, dbq.IssuedForReferenceParams{Reference: reference, ID: noID})
	if noRows(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("find the order's invoice: %w", err)
	}
	row, err := q.LockInvoice(ctx, dup.ID)
	if err != nil {
		return "", fmt.Errorf("lock the order's invoice: %w", err)
	}
	if row.Status != "issued" {
		return "", nil
	}
	if cn, err := q.CreditNoteForInvoice(ctx, row.ID); err == nil {
		return cn.Number, nil
	} else if !noRows(err) {
		return "", err
	}
	now := s.now()
	fy := gst.FinancialYear(now)
	if err := q.EnsureInvoiceCounter(ctx, dbq.EnsureInvoiceCounterParams{Prefix: CreditPrefix, Fy: fy}); err != nil {
		return "", err
	}
	seq, err := q.TakeInvoiceNumber(ctx, dbq.TakeInvoiceNumberParams{Prefix: CreditPrefix, Fy: fy})
	if err != nil {
		return "", err
	}
	number := gst.InvoiceNumber(CreditPrefix, fy, int(seq))
	if reason, err = creditReason(reason); err != nil {
		return "", err
	}
	date := day(now)
	if _, err := q.InsertCreditNote(ctx, dbq.InsertCreditNoteParams{
		InvoiceID: row.ID, Number: number, Prefix: CreditPrefix, Fy: fy, Seq: seq, NoteDate: dateOf(date.Format(time.DateOnly)), Reason: reason,
		TaxablePaise: row.TaxablePaise, CgstPaise: row.CgstPaise, SgstPaise: row.SgstPaise, IgstPaise: row.IgstPaise, TotalPaise: row.TotalPaise,
		AmountWords: row.AmountWords, IssuedBy: uuidOrNil(actor.ID), IssuedByName: actorName(actor),
	}); err != nil {
		return "", err
	}
	return number, audit.Record(ctx, q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionCreditNoteIssued, Entity: audit.EntityInvoice, EntityID: row.ID,
		After: map[string]any{"name": number, "invoice": deref(row.Number), "total": row.TotalPaise, "reason": reason,
			"words": fmt.Sprintf("Credit note %s for %s against invoice %s", number, catalog.FormatRupees(row.TotalPaise), deref(row.Number))}})
}

// actorName is the name kept on a credit note: trimmed, never empty, at most 120 letters.
func actorName(a Actor) string {
	n := strings.TrimSpace(a.Name)
	if n == "" {
		return "the team"
	}
	if r := []rune(n); len(r) > 120 {
		return string(r[:120])
	}
	return n
}

// creditOf is the credit note of an invoice, or nil.
func (s *Service) creditOf(ctx context.Context, invoiceID string) (*CreditNote, error) {
	cn, err := s.q.CreditNoteForInvoice(ctx, invoiceID)
	if noRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the credit note: %w", err)
	}
	return &CreditNote{ID: cn.ID, Number: cn.Number, Date: dateText(cn.NoteDate), Reason: cn.Reason}, nil
}

// CreditNotePDF prints a credit note: its invoice's lines and totals, titled Credit note, with the invoice it
// reduces and the reason. Printed afresh each time, which gives the same bytes.
func (s *Service) CreditNotePDF(ctx context.Context, actor Actor, id string) (PDF, error) {
	if !auth.IsUUID(id) {
		return PDF{}, errNotFound
	}
	cn, err := s.q.CreditNoteGet(ctx, id)
	if noRows(err) {
		return PDF{}, errNotFound
	}
	if err != nil {
		return PDF{}, fmt.Errorf("read the credit note: %w", err)
	}
	row, err := s.q.GetInvoice(ctx, cn.InvoiceID)
	if err != nil {
		return PDF{}, fmt.Errorf("read its invoice: %w", err)
	}
	lines, err := s.q.ListInvoiceLines(ctx, cn.InvoiceID)
	if err != nil {
		return PDF{}, fmt.Errorf("read its invoice lines: %w", err)
	}
	d, err := s.docOf(ctx, row, lines)
	if err != nil {
		return PDF{}, err
	}
	d.Credit = &invoicepdf.Credit{Number: cn.Number, Date: dateText(cn.NoteDate), Reason: cn.Reason, IssuedAt: cn.IssuedAt}
	b, err := invoicepdf.Render(d)
	if err != nil {
		return PDF{}, fmt.Errorf("print the credit note: %w", err)
	}
	// Who took a copy of a tax document is kept, as for an invoice.
	if err := audit.Record(ctx, s.q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionCreditNoteDownloaded, Entity: audit.EntityInvoice,
		EntityID: cn.InvoiceID, After: map[string]any{"name": cn.Number}}); err != nil {
		return PDF{}, err
	}
	return PDF{Number: cn.Number, FileName: fileName(cn.Number), Bytes: b}, nil
}
