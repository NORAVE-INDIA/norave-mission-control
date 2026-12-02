package invoice

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoicepdf"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Files keeps the printed invoices in the private bucket. Nil (storage not set up) prints them afresh each time,
// which gives the same bytes.
type Files interface {
	Put(ctx context.Context, bucket, key string, body []byte, contentType, cacheControl string) error
	Get(ctx context.Context, bucket, key string, max int64) ([]byte, error)
}

// maxPDF is the largest printed invoice read back from storage.
const maxPDF = 20 << 20

// WithFiles keeps printed invoices in bucket.
func (s *Service) WithFiles(f Files, bucket string) *Service {
	s.files, s.bucket = f, bucket
	return s
}

// PDF is a printed invoice ready to send to the browser.
type PDF struct {
	Number   string
	FileName string // NRV-26-27-00001.pdf
	Bytes    []byte
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// pdfKey is where an invoice's PDF lives: invoices/26-27/<id>.pdf.
func pdfKey(fy, id string) string { return "invoices/" + fy + "/" + id + ".pdf" }

// fileName is the number as a file name: NRV/26-27/00001 becomes NRV-26-27-00001.pdf.
func fileName(number string) string { return strings.ReplaceAll(number, "/", "-") + ".pdf" }

// IssuedDoc is an issued invoice as a document, to print with others on batch day (13b-4), noted on the invoice and
// in the audit log as a download. Its fresh print must match the fingerprint kept on the invoice, as a single
// download's must, so a batch never prints an invoice that differs from its stored original.
func (s *Service) IssuedDoc(ctx context.Context, actor Actor, id string) (invoicepdf.Doc, error) {
	row, err := s.q.GetInvoice(ctx, id)
	if noRows(err) {
		return invoicepdf.Doc{}, errNotFound
	}
	if err != nil {
		return invoicepdf.Doc{}, fmt.Errorf("read invoice: %w", err)
	}
	lines, err := s.q.ListInvoiceLines(ctx, id)
	if err != nil {
		return invoicepdf.Doc{}, fmt.Errorf("read invoice lines: %w", err)
	}
	d, err := s.docOf(ctx, row, lines)
	if err != nil {
		return invoicepdf.Doc{}, err
	}
	if row.PdfSha256 != nil {
		b, err := invoicepdf.Render(d)
		if err != nil {
			return invoicepdf.Doc{}, fmt.Errorf("print invoice %s: %w", d.Number, err)
		}
		if sum(b) != *row.PdfSha256 {
			slog.ErrorContext(ctx, fmt.Sprintf("Invoice %s printed differently from its stored original, the batch was not printed", d.Number))
			return invoicepdf.Doc{}, problem(http.StatusInternalServerError, "PDF_MISMATCH", "The original PDF of invoice "+d.Number+" could not be found. Nothing was printed.", nil)
		}
	}
	if err := s.q.InsertInvoiceEvent(ctx, dbq.InsertInvoiceEventParams{InvoiceID: id, Kind: "downloaded", Detail: "Printed with other invoices", ActorID: uuidOrNil(actor.ID), ActorName: actor.Name}); err != nil {
		return invoicepdf.Doc{}, fmt.Errorf("note download: %w", err)
	}
	if err := audit.Record(ctx, s.q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionInvoiceDownloaded, Entity: audit.EntityInvoice,
		EntityID: id, After: map[string]any{"name": d.Number, "together": true}}); err != nil {
		return invoicepdf.Doc{}, err
	}
	return d, nil
}

// docOf turns a stored invoice into what the printer needs. Only the copy kept on the invoice is read, so a
// later change to the seller details never changes an old invoice.
func (s *Service) docOf(ctx context.Context, row dbq.FinanceInvoice, lines []dbq.FinanceInvoiceLine) (invoicepdf.Doc, error) {
	inv := invoiceOf(row, lines)
	if inv.Number == nil || row.IssuedAt == nil || !row.InvoiceDate.Valid {
		return invoicepdf.Doc{}, problem(http.StatusConflict, "NOT_ISSUED", "Issue the invoice first, then it can be printed.", nil)
	}
	var sl Seller
	if err := json.Unmarshal(row.Seller, &sl); err != nil {
		return invoicepdf.Doc{}, fmt.Errorf("read seller copy of %s: %w", *inv.Number, err)
	}
	var sig []byte
	if sl.SignatureID != nil {
		r, err := s.q.GetSellerSignature(ctx, *sl.SignatureID)
		if err != nil {
			return invoicepdf.Doc{}, fmt.Errorf("read signature of %s: %w", *inv.Number, err)
		}
		sig = r.Png
	}
	return docFrom(inv, sl, sig, *inv.Number, inv.InvoiceDate, *row.IssuedAt), nil
}

// docFrom lays an invoice out for the printer: a stored one, or a test order's specimen.
func docFrom(inv Invoice, sl Seller, sig []byte, number, date string, issuedAt time.Time) invoicepdf.Doc {
	in := inv.Input
	place := func(city, pin, state string) string {
		return strings.Join(nonEmpty(strings.TrimSpace(city+" "+pin), gst.StateName(state)), ", ")
	}
	d := invoicepdf.Doc{
		Number: number, Date: date, IssuedAt: issuedAt,
		Seller: invoicepdf.Seller{
			TradeName: sl.TradeName, LegalName: sl.LegalName, GSTIN: sl.GSTIN, StateCode: sl.StateCode, StateName: sl.StateName,
			Address: nonEmpty(sl.AddressLine1, sl.AddressLine2, strings.TrimSpace(sl.City+" "+sl.Pincode)), Email: sl.Email, Phone: sl.Phone,
			SignatoryName: sl.SignatoryName, SignatoryTitle: sl.SignatoryTitle, Terms: sl.Terms, Footer: sl.Footer, Signature: sig,
			BrandName: sl.BrandName,
		},
		BillTo: invoicepdf.Party{Name: in.BuyerName, GSTIN: in.BuyerGSTIN, Phone: in.BuyerPhone,
			Address: nonEmpty(in.BillLine1, in.BillLine2, place(in.BillCity, in.BillPincode, in.BillState))},
		PlaceCode: inv.PlaceOfSupply, PlaceName: inv.PlaceName, Interstate: inv.Interstate,
		Totals: inv.Totals, Words: inv.AmountWords, HSN: inv.HSNSummary, Notes: in.Notes,
	}
	if !in.ShipSame {
		d.ShipTo = &invoicepdf.Party{Name: firstNonEmpty(in.ShipName, in.BuyerName),
			Address: nonEmpty(in.ShipLine1, in.ShipLine2, place(in.ShipCity, in.ShipPincode, in.ShipState))}
	}
	if in.Reference != "" {
		d.Reference, d.ReferenceLabel = in.Reference, "Order"
		if in.Source == SourceAmazonOrder {
			d.ReferenceLabel = "Amazon order"
		}
	}
	for _, l := range inv.SavedLines {
		d.Lines = append(d.Lines, invoicepdf.Line{
			Description: l.Description, SKU: l.SKU, HSN: l.HSN, Quantity: l.Quantity, Unit: l.Unit, PricePaise: l.PricePaise,
			DiscountPaise: l.DiscountPaise, RateBP: l.RateApplied, TaxablePaise: l.TaxablePaise, CGSTPaise: l.CGSTPaise,
			SGSTPaise: l.SGSTPaise, IGSTPaise: l.IGSTPaise, TotalPaise: l.TotalPaise,
		})
	}
	return d
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

// printed returns the invoice's PDF. The copy stored when it was issued wins; without one it is printed now and
// stored (once, while the invoice is issued). A fresh print must match the fingerprint kept on the invoice, so a
// copy sent again is always the original.
func (s *Service) printed(ctx context.Context, id string) (PDF, dbq.FinanceInvoice, error) {
	if !auth.IsUUID(id) {
		return PDF{}, dbq.FinanceInvoice{}, errNotFound
	}
	row, err := s.q.GetInvoice(ctx, id)
	if noRows(err) {
		return PDF{}, row, errNotFound
	}
	if err != nil {
		return PDF{}, row, fmt.Errorf("read invoice: %w", err)
	}
	if row.Number == nil {
		return PDF{}, row, problem(http.StatusConflict, "NOT_ISSUED", "Issue the invoice first, then it can be printed.", nil)
	}
	out := PDF{Number: *row.Number, FileName: fileName(*row.Number)}
	if row.PdfKey != nil && s.files != nil {
		b, err := s.files.Get(ctx, s.bucket, *row.PdfKey, maxPDF)
		if err == nil && sum(b) == deref(row.PdfSha256) {
			out.Bytes = b
			return out, row, nil
		}
		slog.WarnContext(ctx, fmt.Sprintf("Stored PDF of invoice %s could not be read, printing it again", out.Number), "error", err)
	}
	lines, err := s.q.ListInvoiceLines(ctx, id)
	if err != nil {
		return PDF{}, row, fmt.Errorf("read invoice lines: %w", err)
	}
	d, err := s.docOf(ctx, row, lines)
	if err != nil {
		return PDF{}, row, err
	}
	b, err := invoicepdf.Render(d)
	if err != nil {
		return PDF{}, row, fmt.Errorf("print invoice %s: %w", out.Number, err)
	}
	fp := sum(b)
	if row.PdfSha256 != nil && *row.PdfSha256 != fp {
		slog.ErrorContext(ctx, fmt.Sprintf("Invoice %s printed differently from its stored original, it was not sent", out.Number))
		return PDF{}, row, problem(http.StatusInternalServerError, "PDF_MISMATCH", "The original PDF of this invoice could not be found. Nothing was sent.", nil)
	}
	out.Bytes = b
	if s.files == nil {
		return out, row, nil
	}
	key := deref(row.PdfKey)
	if key == "" {
		key = pdfKey(deref(row.Fy), id)
	}
	if err := s.files.Put(ctx, s.bucket, key, b, "application/pdf", "private, no-store"); err != nil {
		slog.WarnContext(ctx, fmt.Sprintf("PDF of invoice %s could not be stored, the next download tries again", out.Number), "error", err)
		return out, row, nil
	}
	if row.PdfKey == nil && row.Status == "issued" {
		if _, err := s.q.SetInvoicePDF(ctx, dbq.SetInvoicePDFParams{ID: id, PdfKey: &key, PdfSha256: &fp}); err != nil {
			slog.WarnContext(ctx, fmt.Sprintf("PDF of invoice %s was stored but not noted on the invoice", out.Number), "error", err)
		}
	}
	return out, row, nil
}

// AfterIssue prints and stores a newly issued invoice, once its save is committed. A failure is only logged: the first download tries
// again, and prints the same bytes. An order's invoice also leaves the shopper's copy for the store (13c-3).
func (s *Service) AfterIssue(ctx context.Context, id string) {
	if err := s.keepCopy(ctx, id); err != nil {
		slog.WarnContext(ctx, "A newly issued invoice could not be printed yet, the next download or dispatch tries again", "error", err)
	}
}

// keepCopy prints the invoice (or reads its stored original) and, for an order's invoice, keeps the shopper's copy.
func (s *Service) keepCopy(ctx context.Context, id string) error {
	p, row, err := s.printed(ctx, id)
	if err != nil {
		return err
	}
	if row.Source != "order" {
		return nil
	}
	if err := s.q.SaveInvoiceCopy(ctx, dbq.SaveInvoiceCopyParams{ID: id, Pdf: p.Bytes}); err != nil {
		return fmt.Errorf("keep the shopper's copy of invoice %s: %w", p.Number, err)
	}
	return nil
}

// ShopperCopy makes sure the shopper's copy of an order's issued invoice is there before the On its way email. A
// failure is only logged: the email then goes without the invoice, and the order page offers it once it is there.
func (s *Service) ShopperCopy(ctx context.Context, reference string) {
	id, err := s.q.OrderInvoiceWithoutCopy(ctx, reference)
	if noRows(err) {
		return
	}
	if err == nil {
		err = s.keepCopy(ctx, id)
	}
	if err != nil {
		slog.WarnContext(ctx, fmt.Sprintf("The shopper's copy of the invoice for %s could not be kept, the email goes without it", reference), "error", err)
	}
}

// Download returns the PDF and writes it in the invoice's history and the audit log. view is true when it is
// opened in the browser rather than saved.
func (s *Service) Download(ctx context.Context, actor Actor, id string, view bool) (PDF, error) {
	p, _, err := s.printed(ctx, id)
	if err != nil {
		return PDF{}, err
	}
	detail, verb := "Downloaded the PDF", "downloaded"
	if view {
		detail, verb = "Opened the PDF", "opened"
	}
	if err := s.q.InsertInvoiceEvent(ctx, dbq.InsertInvoiceEventParams{InvoiceID: id, Kind: "downloaded", Detail: detail, ActorID: uuidOrNil(actor.ID), ActorName: actor.Name}); err != nil {
		return PDF{}, fmt.Errorf("note download: %w", err)
	}
	if err := audit.Record(ctx, s.q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: audit.ActionInvoiceDownloaded, Entity: audit.EntityInvoice,
		EntityID: id, After: map[string]any{"name": p.Number, "opened": view}}); err != nil {
		return PDF{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Invoice %s PDF %s by %s", p.Number, verb, actor.Name))
	return p, nil
}
