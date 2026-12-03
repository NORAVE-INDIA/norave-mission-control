package invoice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/site"
)

const defaultPrefix = "NRV"

// day is a calendar date at noon IST, so it never slips across midnight when its year is worked out.
func day(t time.Time) time.Time {
	d := t.In(gst.IST)
	return time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, gst.IST)
}

// fyStart is 1 April of the financial year that t falls in.
func fyStart(t time.Time) time.Time {
	d := day(t)
	y := d.Year()
	if d.Month() < time.April {
		y--
	}
	return time.Date(y, time.April, 1, 12, 0, 0, 0, gst.IST)
}

// displayDate writes a date the way Mission Control shows dates: 12 Nov 2026.
func displayDate(t time.Time) string { return t.Format("2 Jan 2006") }

// sellerBlocker says why no invoice can be issued yet, or "" when the seller details are ready.
func sellerBlocker(err error, row dbq.CurrentSellerProfileRow) string {
	switch {
	case noRows(err):
		return "Fill in the seller details before the first invoice."
	case row.SignatureID == nil:
		return "Add a signature in the seller details before issuing."
	}
	return ""
}

// dateRules checks a picked date against today, this financial year and the last invoice in the series.
// It answers the date to print and a message for the date field ("" when fine).
func dateRules(picked string, now, last time.Time) (time.Time, string) {
	today := day(now)
	d := today
	if picked != "" {
		t, err := time.ParseInLocation(time.DateOnly, picked, gst.IST)
		if err != nil {
			return today, "Pick a date."
		}
		d = day(t)
	}
	start := fyStart(now)
	switch {
	case d.After(today):
		return d, "The date cannot be after today."
	case d.Before(start):
		return d, "Pick a date in this financial year, from " + displayDate(start) + "."
	case !last.IsZero() && d.Before(day(last)):
		return d, "An invoice in this series is dated " + displayDate(day(last)) + ". Pick that day or later."
	}
	return d, ""
}

func lastDate(ctx context.Context, q *dbq.Queries, prefix, fy string) (time.Time, error) {
	d, err := q.LastIssuedInvoiceDate(ctx, dbq.LastIssuedInvoiceDateParams{Prefix: &prefix, Fy: &fy})
	if err != nil {
		return time.Time{}, fmt.Errorf("read last invoice date: %w", err)
	}
	if !d.Valid || d.Time.Year() < 2000 {
		return time.Time{}, nil
	}
	return time.Date(d.Time.Year(), d.Time.Month(), d.Time.Day(), 12, 0, 0, 0, gst.IST), nil
}

// issuePreview tells a draft what issuing it now would give, and what is still in the way.
func (s *Service) issuePreview(ctx context.Context, inv Invoice) (IssuePreview, error) {
	now := s.now()
	out := IssuePreview{Today: day(now).Format(time.DateOnly), Missing: inv.Missing()}
	seller, err := s.q.CurrentSellerProfile(ctx)
	if err != nil && !noRows(err) {
		return IssuePreview{}, fmt.Errorf("read seller details: %w", err)
	}
	out.Blocker = sellerBlocker(err, seller)
	prefix := defaultPrefix
	if err == nil {
		prefix = seller.SeriesPrefix
	}
	fy := gst.FinancialYear(now)
	n, err := s.q.InvoiceCounter(ctx, dbq.InvoiceCounterParams{Prefix: prefix, Fy: fy})
	switch {
	case noRows(err):
		n = 1
	case err != nil:
		return IssuePreview{}, fmt.Errorf("read invoice counter: %w", err)
	}
	out.NextNumber = gst.InvoiceNumber(prefix, fy, int(n))
	last, err := lastDate(ctx, s.q, prefix, fy)
	if err != nil {
		return IssuePreview{}, err
	}
	min := fyStart(now)
	if !last.IsZero() && last.After(min) {
		min = last
	}
	out.MinDate = min.Format(time.DateOnly)
	if _, msg := dateRules(inv.InvoiceDate, now, last); msg != "" {
		out.Missing["invoice_date"] = msg
	}
	if inv.Reference != "" {
		dup, err := s.q.IssuedForReference(ctx, dbq.IssuedForReferenceParams{Reference: inv.Reference, ID: inv.ID})
		if err != nil && !noRows(err) {
			return IssuePreview{}, fmt.Errorf("check for a second invoice: %w", err)
		}
		if err == nil {
			out.Duplicate = dup.Number
		}
	}
	return out, nil
}

func snapshot(r dbq.CurrentSellerProfileRow) Seller {
	return Seller{
		ProfileID: r.ID, Version: int(r.Version), LegalName: r.LegalName, TradeName: r.TradeName, GSTIN: r.Gstin,
		StateCode: deref(r.StateCode), StateName: gst.StateName(deref(r.StateCode)), PAN: deref(r.Pan), AddressLine1: r.AddressLine1,
		AddressLine2: r.AddressLine2, City: r.City, Pincode: r.Pincode, Email: r.Email, Phone: r.Phone, LogoAssetID: r.LogoAssetID,
		SignatureID: r.SignatureID, SignatoryName: r.SignatoryName, SignatoryTitle: r.SignatoryTitle, Terms: r.Terms, Footer: r.Footer,
	}
}

// brandName is the brand the store shows (NORAVÉ), as published in Mission Control.
func brandName(ctx context.Context, q *dbq.Queries) (string, error) {
	row, err := q.GetPublishedSite(ctx)
	if err != nil && !noRows(err) {
		return "", fmt.Errorf("read the brand name: %w", err)
	}
	return site.BrandName(row.Payload), nil
}

// closingLine is the line printed at the foot of the invoice: the seller's own words, or, when none were typed in
// Seller details, a thank you in the brand's name ("Thank you for choosing NORAVÉ.").
func closingLine(sl Seller) string {
	if strings.TrimSpace(sl.Footer) != "" || sl.BrandName == "" {
		return sl.Footer
	}
	return "Thank you for choosing " + sl.BrandName + "."
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func isUnique(err error, constraint string) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == constraint
}

// Issue gives a draft the next number of the series and makes it a legal record. The number is taken from the
// series row inside this transaction, so parallel issues get consecutive numbers and a failed one leaves no gap.
func (s *Service) Issue(ctx context.Context, actor Actor, id string) (Invoice, error) {
	if !auth.IsUUID(id) {
		return Invoice{}, errNotFound
	}
	var number string
	var total int64
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		var err error
		number, total, err = s.issueIn(ctx, dbq.New(tx), actor, id)
		return err
	})
	if err != nil {
		return Invoice{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Invoice %s issued by %s, %s", number, actor.Name, catalog.FormatRupees(total)))
	s.AfterIssue(ctx, id)
	return s.Get(ctx, id)
}

// issueIn issues a draft inside the caller's transaction and answers its number and total.
func (s *Service) issueIn(ctx context.Context, q *dbq.Queries, actor Actor, id string) (string, int64, error) {
	row, err := q.LockInvoice(ctx, id)
	if noRows(err) {
		return "", 0, errNotFound
	}
	if err != nil {
		return "", 0, err
	}
	if row.Status != "draft" {
		return "", 0, problem(http.StatusConflict, "NOT_DRAFT", "This invoice is already issued.", nil)
	}
	lines, err := q.ListInvoiceLines(ctx, id)
	if err != nil {
		return "", 0, err
	}
	in := invoiceOf(row, lines).Input
	if miss := in.Missing(); len(miss) > 0 {
		return "", 0, problem(http.StatusUnprocessableEntity, "VALIDATION", "Fill these in before issuing.", miss)
	}
	seller, err := q.CurrentSellerProfile(ctx)
	if err != nil && !noRows(err) {
		return "", 0, err
	}
	if msg := sellerBlocker(err, seller); msg != "" {
		return "", 0, problem(http.StatusUnprocessableEntity, "SELLER_MISSING", msg, nil)
	}
	if in.Reference != "" {
		dup, err := q.IssuedForReference(ctx, dbq.IssuedForReferenceParams{Reference: in.Reference, ID: id})
		if err == nil {
			return "", 0, problem(http.StatusConflict, "DOUBLE_INVOICE", fmt.Sprintf("Invoice %s was already issued for %s. Issuing another would count the sale twice.", deref(dup.Number), in.Reference), nil)
		}
		if !noRows(err) {
			return "", 0, err
		}
	}
	now := s.now()
	prefix, fy := seller.SeriesPrefix, gst.FinancialYear(now)
	home, pos := deref(seller.StateCode), in.PlaceOfSupply()
	p, err := preview(in, home, pos)
	if err != nil {
		return "", 0, err
	}
	// Lines are written again with the tax as worked out now, while the invoice is still a draft.
	if err := q.DeleteInvoiceLines(ctx, id); err != nil {
		return "", 0, err
	}
	if err := writeLines(ctx, q, id, in.Lines, p.Lines); err != nil {
		return "", 0, err
	}
	// Take the number last: from here the series is locked until commit, so keep this part short. The date
	// check comes after the lock so it cannot race another issue.
	if err := q.EnsureInvoiceCounter(ctx, dbq.EnsureInvoiceCounterParams{Prefix: prefix, Fy: fy}); err != nil {
		return "", 0, err
	}
	seq, err := q.TakeInvoiceNumber(ctx, dbq.TakeInvoiceNumberParams{Prefix: prefix, Fy: fy})
	if err != nil {
		return "", 0, err
	}
	last, err := lastDate(ctx, q, prefix, fy)
	if err != nil {
		return "", 0, err
	}
	date, msg := dateRules(in.InvoiceDate, now, last)
	if msg != "" {
		return "", 0, problem(http.StatusUnprocessableEntity, "VALIDATION", "Fill these in before issuing.", map[string]string{"invoice_date": msg})
	}
	number := gst.InvoiceNumber(prefix, fy, int(seq))
	if len(number) > gst.MaxInvoiceNumberLen {
		return "", 0, fmt.Errorf("invoice number %q is longer than %d", number, gst.MaxInvoiceNumberLen)
	}
	sl := snapshot(seller)
	if sl.BrandName, err = brandName(ctx, q); err != nil {
		return "", 0, err
	}
	sl.Footer = closingLine(sl)
	snap, err := json.Marshal(sl)
	if err != nil {
		return "", 0, err
	}
	sq, sellerID, name := seq, seller.ID, actor.Name
	// Each line keeps its size's barcode as it is now; once issued the invoice never changes (Phase 3).
	if err := q.CopyLineBarcodes(ctx, id); err != nil {
		return "", 0, fmt.Errorf("copy the barcodes onto the lines: %w", err)
	}
	n, err := q.IssueInvoice(ctx, dbq.IssueInvoiceParams{
		Number: &number, Prefix: &prefix, Fy: &fy, Seq: &sq, InvoiceDate: dateOf(date.Format(time.DateOnly)), SellerProfileID: &sellerID,
		Seller: snap, Interstate: p.Interstate, TaxablePaise: p.Totals.TaxablePaise, CgstPaise: p.Totals.CGSTPaise, SgstPaise: p.Totals.SGSTPaise,
		IgstPaise: p.Totals.IGSTPaise, TotalPaise: p.Totals.TotalPaise, AmountWords: p.AmountWords, IssuedBy: uuidOrNil(actor.ID), IssuedByName: &name, ID: id,
	})
	if err != nil {
		if isUnique(err, "invoices_reference_issued_key") {
			return "", 0, problem(http.StatusConflict, "DOUBLE_INVOICE", "An invoice was already issued for "+in.Reference+". Issuing another would count the sale twice.", nil)
		}
		return "", 0, err
	}
	if n != 1 {
		return "", 0, problem(http.StatusConflict, "NOT_DRAFT", "This invoice is already issued.", nil)
	}
	total := p.Totals.TotalPaise
	detail := fmt.Sprintf("Issued as %s for %s", number, catalog.FormatRupees(total))
	if err := q.InsertInvoiceEvent(ctx, dbq.InsertInvoiceEventParams{InvoiceID: id, Kind: "issued", Detail: detail, ActorID: uuidOrNil(actor.ID), ActorName: actor.Name}); err != nil {
		return "", 0, err
	}
	return number, total, audit.Record(ctx, q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionInvoiceIssued, Entity: audit.EntityInvoice, EntityID: id,
		Before: map[string]any{"status": "draft"},
		After:  map[string]any{"name": number, "status": "issued", "total": total, "buyer": in.BuyerName, "date": date.Format(time.DateOnly)}})
}

// Cancel marks an issued invoice cancelled, with the reason. Its number stays used and nothing else changes.
func (s *Service) Cancel(ctx context.Context, actor Actor, id, reason string) (Invoice, error) {
	if !auth.IsUUID(id) {
		return Invoice{}, errNotFound
	}
	reason = line(reason)
	if len([]rune(reason)) < 3 || tooLong(reason, 300) {
		return Invoice{}, problem(http.StatusUnprocessableEntity, "VALIDATION", "Please check the highlighted fields.", map[string]string{"reason": "Say why, in up to 300 characters."})
	}
	var number string
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		var err error
		number, err = cancelIn(ctx, dbq.New(tx), actor, id, reason)
		return err
	})
	if err != nil {
		return Invoice{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Invoice %s cancelled by %s", number, actor.Name))
	return s.Get(ctx, id)
}

// cancelIn cancels an issued invoice inside the caller's transaction and answers its number. reason is checked.
func cancelIn(ctx context.Context, q *dbq.Queries, actor Actor, id, reason string) (string, error) {
	row, err := q.LockInvoice(ctx, id)
	if noRows(err) {
		return "", errNotFound
	}
	if err != nil {
		return "", err
	}
	// A credited invoice is reversed already (13b-3d): cancelling it too would reverse the sale twice.
	if cn, err := q.CreditNoteForInvoice(ctx, id); err == nil {
		return "", problem(http.StatusConflict, "CREDITED", "Credit note "+cn.Number+" already reverses this invoice, so it cannot be cancelled too.", nil)
	} else if !noRows(err) {
		return "", err
	}
	if row.Status != "issued" {
		return "", problem(http.StatusConflict, "NOT_ISSUED", "Only an issued invoice can be cancelled.", nil)
	}
	number := deref(row.Number)
	if _, err := q.CancelInvoice(ctx, dbq.CancelInvoiceParams{Reason: &reason, CancelledBy: uuidOrNil(actor.ID), CancelledByName: &actor.Name, ID: id}); err != nil {
		return "", err
	}
	if err := q.InsertInvoiceEvent(ctx, dbq.InsertInvoiceEventParams{InvoiceID: id, Kind: "cancelled", Detail: reason, ActorID: uuidOrNil(actor.ID), ActorName: actor.Name}); err != nil {
		return "", err
	}
	return number, audit.Record(ctx, q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionInvoiceCancelled, Entity: audit.EntityInvoice, EntityID: id,
		Before: map[string]any{"name": number, "status": "issued"}, After: map[string]any{"name": number, "status": "cancelled", "reason": reason}})
}

// Discard sets a draft aside. Invoices are never deleted, so it stays findable with the discarded filter.
func (s *Service) Discard(ctx context.Context, actor Actor, id string) error {
	if !auth.IsUUID(id) {
		return errNotFound
	}
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		row, err := q.LockInvoice(ctx, id)
		if noRows(err) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if row.Status != "draft" {
			return problem(http.StatusConflict, "NOT_DRAFT", "Only a draft can be discarded. Cancel an issued invoice instead.", nil)
		}
		if _, err := q.DiscardInvoice(ctx, dbq.DiscardInvoiceParams{UpdatedByName: actor.Name, ID: id}); err != nil {
			return err
		}
		if err := q.InsertInvoiceEvent(ctx, dbq.InsertInvoiceEventParams{InvoiceID: id, Kind: "discarded", Detail: "Draft discarded", ActorID: uuidOrNil(actor.ID), ActorName: actor.Name}); err != nil {
			return err
		}
		in := invoiceOf(row, nil).Input
		return audit.Record(ctx, q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionInvoiceDiscarded, Entity: audit.EntityInvoice, EntityID: id,
			Before: map[string]any{"name": draftName(in), "status": "draft"}, After: map[string]any{"name": draftName(in), "status": "discarded"}})
	})
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, "Invoice draft discarded by "+actor.Name)
	return nil
}
