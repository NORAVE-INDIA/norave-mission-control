package invoice

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// A settled return (5b5) credits only the pieces it gives back: each refunded piece, and each piece exchanged for
// another size, reduces the supply invoiced at packing. One credit note per return; its lines are each piece's share
// of its invoice line, and a line's last pieces take what is left, so a line's notes add up to it to the paisa.

// CreditPick is some pieces of one product size a return gives back.
type CreditPick struct {
	VariantID string
	Quantity  int
}

var returnNumberRe = regexp.MustCompile(`^R-[0-9]{1,9}$`)

// lineAmounts is what a credit note takes of one invoice line.
type lineAmounts struct {
	Quantity                         int32
	Taxable, CGST, SGST, IGST, Total int64
}

// lineCredit is pieces q of invoice line l, after earlier notes credited prior of it. The tax is what is left of the
// total after the taxable value, so the parts always add up to the total.
func lineCredit(l dbq.FinanceInvoiceLine, q int32, prior dbq.CreditedOfInvoiceLineRow) lineAmounts {
	last := prior.Quantity+q >= l.Quantity
	share := func(amount, before int64) int64 {
		if last {
			return amount - before
		}
		return amount * int64(q) / int64(l.Quantity)
	}
	c := lineAmounts{Quantity: q, Total: share(l.TotalPaise, prior.TotalPaise), Taxable: share(l.TaxablePaise, prior.TaxablePaise)}
	if l.CgstPaise == 0 && l.SgstPaise == 0 {
		c.IGST = c.Total - c.Taxable
		return c
	}
	c.CGST = share(l.CgstPaise, prior.CgstPaise)
	c.SGST = c.Total - c.Taxable - c.CGST
	return c
}

// CreditLines credits the pieces a return gives back on the order's issued invoice, inside the caller's transaction,
// and answers the credit note's number. An order without an issued invoice (a test order) answers "". Asked again for
// the same return, it answers the same note, so a retry never credits twice.
func (s *Service) CreditLines(ctx context.Context, q *dbq.Queries, actor Actor, reference, returnNumber, reason string, picks []CreditPick) (string, error) {
	if !returnNumberRe.MatchString(returnNumber) {
		return "", fmt.Errorf("credit lines: not a return number %q", returnNumber)
	}
	want := map[string]int32{}
	for _, p := range picks {
		if p.Quantity > 0 {
			want[p.VariantID] += int32(p.Quantity)
		}
	}
	if len(want) == 0 {
		return "", nil
	}
	dup, err := q.IssuedForReference(ctx, dbq.IssuedForReferenceParams{Reference: reference, ID: noID})
	if noRows(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("find the order's invoice: %w", err)
	}
	// The lock keeps two returns of one invoice from crediting the same pieces at once.
	row, err := q.LockInvoice(ctx, dup.ID)
	if err != nil {
		return "", fmt.Errorf("lock the order's invoice: %w", err)
	}
	if row.Status != "issued" {
		return "", nil
	}
	if n, err := q.CreditNoteForReturn(ctx, returnNumber); err == nil {
		return n, nil
	} else if !noRows(err) {
		return "", err
	}
	if cn, err := q.CreditNoteForInvoice(ctx, row.ID); err == nil && cn.Whole {
		return "", problem(http.StatusConflict, "CREDITED", "Credit note "+cn.Number+" already credits this whole order, so nothing is left to credit.", nil)
	} else if err != nil && !noRows(err) {
		return "", err
	}
	if reason, err = creditReason(reason); err != nil {
		return "", err
	}
	lines, err := q.ListInvoiceLines(ctx, row.ID)
	if err != nil {
		return "", fmt.Errorf("read the invoice lines: %w", err)
	}
	type credited struct {
		lineID string
		c      lineAmounts
	}
	var out []credited
	var tot gst.Totals
	for _, l := range lines {
		if l.VariantID == nil || want[*l.VariantID] == 0 {
			continue
		}
		prior, err := q.CreditedOfInvoiceLine(ctx, l.ID)
		if err != nil {
			return "", fmt.Errorf("read what was credited before: %w", err)
		}
		take := min(l.Quantity-prior.Quantity, want[*l.VariantID])
		if take <= 0 {
			continue
		}
		want[*l.VariantID] -= take
		c := lineCredit(l, take, prior)
		out = append(out, credited{l.ID, c})
		tot.TaxablePaise += c.Taxable
		tot.CGSTPaise += c.CGST
		tot.SGSTPaise += c.SGST
		tot.IGSTPaise += c.IGST
		tot.TotalPaise += c.Total
	}
	for _, n := range want {
		if n > 0 {
			return "", problem(http.StatusConflict, "NOT_ON_INVOICE", "Some pieces given back are not on invoice "+deref(row.Number)+" or were credited already, so no credit note is made.", nil)
		}
	}
	now := s.now()
	number, fy, seq, err := nextCreditNumber(ctx, q, now)
	if err != nil {
		return "", err
	}
	id, err := q.InsertCreditNote(ctx, dbq.InsertCreditNoteParams{
		InvoiceID: row.ID, Number: number, Prefix: CreditPrefix, Fy: fy, Seq: seq, NoteDate: dateOf(day(now).Format(time.DateOnly)), Reason: reason,
		TaxablePaise: tot.TaxablePaise, CgstPaise: tot.CGSTPaise, SgstPaise: tot.SGSTPaise, IgstPaise: tot.IGSTPaise, TotalPaise: tot.TotalPaise,
		AmountWords: gst.AmountInWords(tot.TotalPaise), IssuedBy: uuidOrNil(actor.ID), IssuedByName: actorName(actor), ReturnNumber: &returnNumber,
	})
	if err != nil {
		return "", err
	}
	for _, o := range out {
		if err := q.InsertCreditNoteLine(ctx, dbq.InsertCreditNoteLineParams{CreditNoteID: id, InvoiceLineID: o.lineID, Quantity: o.c.Quantity,
			TaxablePaise: o.c.Taxable, CgstPaise: o.c.CGST, SgstPaise: o.c.SGST, IgstPaise: o.c.IGST, TotalPaise: o.c.Total}); err != nil {
			return "", err
		}
	}
	return number, audit.Record(ctx, q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionCreditNoteIssued, Entity: audit.EntityInvoice, EntityID: row.ID,
		After: map[string]any{"name": number, "invoice": deref(row.Number), "return": returnNumber, "total": tot.TotalPaise, "reason": reason,
			"words": fmt.Sprintf("Credit note %s for %s against invoice %s, return %s", number, catalog.FormatRupees(tot.TotalPaise), deref(row.Number), returnNumber)}})
}

// creditedLines lays a return's note out as invoice lines holding only the credited pieces: the price stays, and
// the discount is what makes the pieces come to the credited total.
func creditedLines(rows []dbq.CreditNoteLinesRow) []dbq.FinanceInvoiceLine {
	out := make([]dbq.FinanceInvoiceLine, 0, len(rows))
	for _, r := range rows {
		out = append(out, dbq.FinanceInvoiceLine{
			ID: r.ID, InvoiceID: r.InvoiceID, Position: r.Position, ProductID: r.ProductID, VariantID: r.VariantID, Sku: r.Sku,
			Description: r.Description, Hsn: r.Hsn, Quantity: r.CreditQuantity, Unit: r.Unit, PricePaise: r.PricePaise,
			DiscountPaise: r.PricePaise*int64(r.CreditQuantity) - r.CreditTotal, BaseRateBp: r.BaseRateBp, OverRateBp: r.OverRateBp,
			BandLimitPaise: r.BandLimitPaise, RateBp: r.RateBp, TaxablePaise: r.CreditTaxable, CgstPaise: r.CreditCgst,
			SgstPaise: r.CreditSgst, IgstPaise: r.CreditIgst, TotalPaise: r.CreditTotal, Barcode: r.Barcode,
		})
	}
	return out
}
