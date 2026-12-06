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
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/eway"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Service reads and changes invoices. It keeps no state.
type Service struct {
	db     auth.DB
	q      *dbq.Queries
	now    func() time.Time
	files  Files  // nil: printed invoices are not stored
	bucket string // the private bucket
	mailer func(context.Context) (Mailer, error)
	// template writes the words of the invoice email (WithTemplate).
	template Template
}

// NewService builds the service. now is the clock (nil for the real one), so tests can stand on 31 March.
func NewService(d auth.DB, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{db: d, q: dbq.New(d), now: now}
}

func problem(status int, code, msg string, fields map[string]string) *httpapi.Problem {
	return &httpapi.Problem{Status: status, Code: code, Message: msg, Fields: fields}
}

func noRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

var errNotFound = problem(http.StatusNotFound, "NOT_FOUND", "That invoice was not found.", nil)

func checkFields(bad map[string]string) error {
	if len(bad) == 0 {
		return nil
	}
	return problem(http.StatusUnprocessableEntity, "VALIDATION", "Please check the highlighted fields.", bad)
}

func uuidOrNil(id string) *string {
	if auth.IsUUID(id) {
		return &id
	}
	return nil
}

func dateOf(s string) pgtype.Date {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return pgtype.Date{}
	}
	return pgtype.Date{Time: t, Valid: true}
}

func dateText(d pgtype.Date) string {
	if !d.Valid {
		return ""
	}
	return d.Time.Format(time.DateOnly)
}

// sellerState is the home state for working out tax on a draft: the current seller details, or the place of
// supply itself when there are none yet (the draft cannot be issued until they are filled in).
func (s *Service) sellerState(ctx context.Context, q *dbq.Queries, pos string) (string, error) {
	row, err := q.CurrentSellerProfile(ctx)
	if noRows(err) {
		return pos, nil
	}
	if err != nil {
		return "", fmt.Errorf("read seller details: %w", err)
	}
	if row.StateCode == nil {
		return pos, nil
	}
	return *row.StateCode, nil
}

// Preview works out the tax while the form is filled in. Nothing is saved.
func (s *Service) Preview(ctx context.Context, in Input) (Preview, error) {
	in, bad := in.Clean()
	if err := checkFields(bad); err != nil {
		return Preview{}, err
	}
	pos := in.PlaceOfSupply()
	home, err := s.sellerState(ctx, s.q, pos)
	if err != nil {
		return Preview{}, err
	}
	return preview(in, home, pos)
}

func preview(in Input, home, pos string) (Preview, error) {
	if pos == "" {
		pos = home // no address yet: show the tax as a sale inside the home state
	}
	r, err := gst.Compute(engineLines(in.Lines), home, pos)
	if err != nil {
		return Preview{}, err
	}
	hsn := make([]string, len(in.Lines))
	for i, l := range in.Lines {
		hsn[i] = l.HSN
	}
	return Preview{PlaceOfSupply: in.PlaceOfSupply(), PlaceName: gst.StateName(in.PlaceOfSupply()), SellerState: home,
		Interstate: r.Interstate, Lines: r.Lines, Totals: r.Totals, AmountWords: gst.AmountInWords(r.Totals.TotalPaise),
		HSNSummary: gst.SummaryByHSN(hsn, r.Lines)}, nil
}

// Create starts a draft.
func (s *Service) Create(ctx context.Context, actor Actor, in Input) (Invoice, error) {
	return s.saveDraft(ctx, actor, "", in)
}

// Update saves a draft again. An issued invoice cannot be changed.
func (s *Service) Update(ctx context.Context, actor Actor, id string, in Input) (Invoice, error) {
	if !auth.IsUUID(id) {
		return Invoice{}, errNotFound
	}
	return s.saveDraft(ctx, actor, id, in)
}

func (s *Service) saveDraft(ctx context.Context, actor Actor, id string, in Input) (Invoice, error) {
	in, bad := in.Clean()
	if err := checkFields(bad); err != nil {
		return Invoice{}, err
	}
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		var err error
		id, err = s.draftIn(ctx, dbq.New(tx), actor, id, in)
		return err
	})
	if err != nil {
		return Invoice{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Invoice draft saved by %s, %d lines", actor.Name, len(in.Lines)))
	return s.Get(ctx, id)
}

// draftIn saves a cleaned draft inside the caller's transaction, a new one when id is "", and answers its id.
func (s *Service) draftIn(ctx context.Context, q *dbq.Queries, actor Actor, id string, in Input) (string, error) {
	created := id == ""
	pos := in.PlaceOfSupply()
	home, err := s.sellerState(ctx, q, pos)
	if err != nil {
		return "", err
	}
	p, err := preview(in, home, pos)
	if err != nil {
		return "", err
	}
	if created {
		id, err = q.InsertInvoice(ctx, insertParams(in, p, actor))
		if err != nil {
			return "", err
		}
	} else {
		cur, err := q.LockInvoice(ctx, id)
		if noRows(err) {
			return "", errNotFound
		}
		if err != nil {
			return "", err
		}
		if cur.Status != "draft" {
			return "", problem(http.StatusConflict, "NOT_DRAFT", "An issued invoice cannot be changed. Cancel it and issue a new one.", nil)
		}
		if _, err := q.UpdateInvoiceDraft(ctx, updateParams(id, in, p, actor)); err != nil {
			return "", err
		}
		if err := q.DeleteInvoiceLines(ctx, id); err != nil {
			return "", err
		}
	}
	if err := writeLines(ctx, q, id, in.Lines, p.Lines); err != nil {
		return "", err
	}
	kind, detail, action := "edited", "Draft saved", audit.ActionInvoiceDraftSaved
	if created {
		kind, detail = "created", "Draft started"
	}
	if err := q.InsertInvoiceEvent(ctx, dbq.InsertInvoiceEventParams{InvoiceID: id, Kind: kind, Detail: detail, ActorID: uuidOrNil(actor.ID), ActorName: actor.Name}); err != nil {
		return "", err
	}
	return id, audit.Record(ctx, q, audit.Entry{ActorID: actor.ID, ActorLabel: actor.Name, Action: action, Entity: audit.EntityInvoice, EntityID: id,
		After: map[string]any{"name": draftName(in), "lines": len(in.Lines), "total": p.Totals.TotalPaise, "created": created}})
}

// draftName is how the audit log names a draft: the buyer when known.
func draftName(in Input) string {
	if in.BuyerName != "" {
		return "Draft invoice for " + in.BuyerName
	}
	return "Draft invoice"
}

func insertParams(in Input, p Preview, a Actor) dbq.InsertInvoiceParams {
	return dbq.InsertInvoiceParams{
		Source: in.Source, Reference: in.Reference, InvoiceDate: dateOf(in.InvoiceDate), BuyerName: in.BuyerName, BuyerGstin: in.BuyerGSTIN,
		BuyerPhone: in.BuyerPhone, BuyerEmail: in.BuyerEmail, BillLine1: in.BillLine1, BillLine2: in.BillLine2, BillCity: in.BillCity,
		BillPincode: in.BillPincode, BillState: in.BillState, ShipSame: in.ShipSame, ShipName: in.ShipName, ShipLine1: in.ShipLine1,
		ShipLine2: in.ShipLine2, ShipCity: in.ShipCity, ShipPincode: in.ShipPincode, ShipState: in.ShipState, PlaceOfSupply: in.PlaceOfSupply(),
		Notes: in.Notes, Interstate: p.Interstate, TaxablePaise: p.Totals.TaxablePaise, CgstPaise: p.Totals.CGSTPaise, SgstPaise: p.Totals.SGSTPaise,
		IgstPaise: p.Totals.IGSTPaise, TotalPaise: p.Totals.TotalPaise, AmountWords: p.AmountWords, CreatedBy: uuidOrNil(a.ID), CreatedByName: a.Name,
	}
}

func updateParams(id string, in Input, p Preview, a Actor) dbq.UpdateInvoiceDraftParams {
	ip := insertParams(in, p, a)
	return dbq.UpdateInvoiceDraftParams{
		Source: ip.Source, Reference: ip.Reference, InvoiceDate: ip.InvoiceDate, BuyerName: ip.BuyerName, BuyerGstin: ip.BuyerGstin,
		BuyerPhone: ip.BuyerPhone, BuyerEmail: ip.BuyerEmail, BillLine1: ip.BillLine1, BillLine2: ip.BillLine2, BillCity: ip.BillCity,
		BillPincode: ip.BillPincode, BillState: ip.BillState, ShipSame: ip.ShipSame, ShipName: ip.ShipName, ShipLine1: ip.ShipLine1,
		ShipLine2: ip.ShipLine2, ShipCity: ip.ShipCity, ShipPincode: ip.ShipPincode, ShipState: ip.ShipState, PlaceOfSupply: ip.PlaceOfSupply,
		Notes: ip.Notes, Interstate: ip.Interstate, TaxablePaise: ip.TaxablePaise, CgstPaise: ip.CgstPaise, SgstPaise: ip.SgstPaise,
		IgstPaise: ip.IgstPaise, TotalPaise: ip.TotalPaise, AmountWords: ip.AmountWords, UpdatedByName: a.Name, ID: id,
	}
}

func i32p(p *int) *int32 {
	if p == nil {
		return nil
	}
	v := int32(*p) //nolint:gosec // a GST rate in basis points, checked by Clean
	return &v
}

func writeLines(ctx context.Context, q *dbq.Queries, id string, lines []LineInput, taxes []gst.LineTax) error {
	for i, l := range lines {
		t := taxes[i]
		if err := q.InsertInvoiceLine(ctx, dbq.InsertInvoiceLineParams{
			InvoiceID: id, Position: int32(i), ProductID: l.ProductID, VariantID: l.VariantID, Sku: l.SKU, Description: l.Description, //nolint:gosec // at most 100 lines
			Hsn: l.HSN, Quantity: int32(l.Quantity), Unit: l.Unit, PricePaise: l.PricePaise, DiscountPaise: l.DiscountPaise, //nolint:gosec // checked by Clean
			BaseRateBp: int32(l.RateBP), OverRateBp: i32p(l.OverRateBP), BandLimitPaise: l.BandLimitPaise, RateBp: int32(t.RateBP), //nolint:gosec // GST rates
			TaxablePaise: t.TaxablePaise, CgstPaise: t.CGSTPaise, SgstPaise: t.SGSTPaise, IgstPaise: t.IGSTPaise, TotalPaise: t.GrossPaise,
		}); err != nil {
			return err
		}
	}
	return nil
}

// Get reads one invoice with its lines and history. A draft also says what issuing it would do now.
func (s *Service) Get(ctx context.Context, id string) (Invoice, error) {
	if !auth.IsUUID(id) {
		return Invoice{}, errNotFound
	}
	row, err := s.q.GetInvoice(ctx, id)
	if noRows(err) {
		return Invoice{}, errNotFound
	}
	if err != nil {
		return Invoice{}, fmt.Errorf("read invoice: %w", err)
	}
	lines, err := s.q.ListInvoiceLines(ctx, id)
	if err != nil {
		return Invoice{}, fmt.Errorf("read invoice lines: %w", err)
	}
	events, err := s.q.ListInvoiceEvents(ctx, id)
	if err != nil {
		return Invoice{}, fmt.Errorf("read invoice history: %w", err)
	}
	out := invoiceOf(row, lines)
	out.Events = make([]Event, 0, len(events))
	for _, e := range events {
		out.Events = append(out.Events, Event{Kind: e.Kind, Detail: e.Detail, ActorName: e.ActorName, At: e.CreatedAt.UTC()})
	}
	if row.Status == "issued" {
		out.EmailReady = s.EmailReady(ctx)
		limits, err := eway.Limits(ctx, s.q)
		if err != nil {
			return Invoice{}, err
		}
		out.EwayNeeded = eway.Needed(out.Totals.TotalPaise, out.Interstate, limits)
	}
	if row.Status == "draft" {
		ip, err := s.issuePreview(ctx, out)
		if err != nil {
			return Invoice{}, err
		}
		out.Issue = &ip
	}
	return out, nil
}

func invoiceOf(r dbq.FinanceInvoice, lines []dbq.FinanceInvoiceLine) Invoice {
	in := Input{
		Source: r.Source, Reference: r.Reference, InvoiceDate: dateText(r.InvoiceDate), BuyerName: r.BuyerName, BuyerGSTIN: r.BuyerGstin,
		BuyerPhone: r.BuyerPhone, BuyerEmail: r.BuyerEmail, BillLine1: r.BillLine1, BillLine2: r.BillLine2, BillCity: r.BillCity,
		BillPincode: r.BillPincode, BillState: r.BillState, ShipSame: r.ShipSame, ShipName: r.ShipName, ShipLine1: r.ShipLine1,
		ShipLine2: r.ShipLine2, ShipCity: r.ShipCity, ShipPincode: r.ShipPincode, ShipState: r.ShipState, Notes: r.Notes,
		Lines: make([]LineInput, 0, len(lines)),
	}
	saved := make([]Line, 0, len(lines))
	hsn := make([]string, 0, len(lines))
	taxes := make([]gst.LineTax, 0, len(lines))
	for _, l := range lines {
		li := LineInput{ProductID: l.ProductID, VariantID: l.VariantID, SKU: l.Sku, Description: l.Description, HSN: l.Hsn,
			Quantity: int(l.Quantity), Unit: l.Unit, PricePaise: l.PricePaise, DiscountPaise: l.DiscountPaise, RateBP: int(l.BaseRateBp),
			BandLimitPaise: l.BandLimitPaise}
		if l.OverRateBp != nil {
			v := int(*l.OverRateBp)
			li.OverRateBP = &v
		}
		in.Lines = append(in.Lines, li)
		t := gst.LineTax{GrossPaise: l.TotalPaise, RateBP: int(l.RateBp), TaxablePaise: l.TaxablePaise, CGSTPaise: l.CgstPaise, SGSTPaise: l.SgstPaise, IGSTPaise: l.IgstPaise}
		saved = append(saved, Line{LineInput: li, Barcode: l.Barcode, RateApplied: t.RateBP, TaxablePaise: t.TaxablePaise, CGSTPaise: t.CGSTPaise,
			SGSTPaise: t.SGSTPaise, IGSTPaise: t.IGSTPaise, TotalPaise: t.GrossPaise})
		hsn = append(hsn, l.Hsn)
		taxes = append(taxes, t)
	}
	out := Invoice{
		ID: r.ID, Status: r.Status, Number: r.Number, FY: r.Fy, Input: in, PlaceOfSupply: r.PlaceOfSupply, PlaceName: gst.StateName(r.PlaceOfSupply),
		Interstate: r.Interstate, AmountWords: r.AmountWords, SavedLines: saved, HSNSummary: gst.SummaryByHSN(hsn, taxes),
		Totals:       gst.Totals{TaxablePaise: r.TaxablePaise, CGSTPaise: r.CgstPaise, SGSTPaise: r.SgstPaise, IGSTPaise: r.IgstPaise, TotalPaise: r.TotalPaise},
		CancelReason: r.CancelReason, CreatedByName: r.CreatedByName, CreatedAt: r.CreatedAt.UTC(), UpdatedByName: r.UpdatedByName,
		UpdatedAt: r.UpdatedAt.UTC(), IssuedByName: r.IssuedByName, IssuedAt: utcp(r.IssuedAt), CancelledByName: r.CancelledByName,
		CancelledAt: utcp(r.CancelledAt),
	}
	if len(r.Seller) > 0 {
		var sl Seller
		if json.Unmarshal(r.Seller, &sl) == nil {
			out.Seller = &sl
		}
	}
	return out
}

func utcp(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// List finds invoices with the one search box and the filters.
func (s *Service) List(ctx context.Context, f Filter) ([]Row, int, error) {
	q := strings.TrimSpace(f.Q)
	p := dbq.ListInvoicesParams{Status: f.Status, DateFrom: dateOf(f.DateFrom), DateTo: dateOf(f.DateTo), Q: q, Pattern: likeEscape(q),
		PageSize: int32(f.Size), PageOffset: int32((f.Page - 1) * f.Size)} //nolint:gosec // checked by the handler
	if d := Phone(q); len(d) == 10 && len(strings.TrimLeft(q, "+0123456789 -")) == 0 {
		p.Phone = d
	}
	if amt, ok := catalog.ParseRupees(q); ok && amt > 0 {
		p.Amount = &amt
	}
	rows, err := s.q.ListInvoices(ctx, p)
	if err != nil {
		return nil, 0, fmt.Errorf("list invoices: %w", err)
	}
	limits, err := eway.Limits(ctx, s.q)
	if err != nil {
		return nil, 0, err
	}
	out := make([]Row, 0, len(rows))
	total := 0
	for _, r := range rows {
		total = int(r.Total)
		var d *string
		if t := dateText(r.InvoiceDate); t != "" {
			d = &t
		}
		out = append(out, Row{ID: r.ID, Status: r.Status, Source: r.Source, Reference: r.Reference, Number: r.Number, InvoiceDate: d,
			BuyerName: r.BuyerName, TotalPaise: r.TotalPaise, UpdatedAt: r.UpdatedAt.UTC(), IssuedAt: utcp(r.IssuedAt),
			EwayNeeded: r.Status == "issued" && eway.Needed(r.TotalPaise, r.Interstate, limits)})
	}
	return out, total, nil
}

// UnitOf maps a product's net quantity unit to the unit printed on invoices.
func UnitOf(u *string) string {
	if u == nil {
		return "NOS"
	}
	switch *u {
	case "pair":
		return "PRS"
	case "set":
		return "SET"
	}
	return "NOS"
}

// Products finds sizes to put on an invoice, by product name or SKU, with today's price and the GST rule.
func (s *Service) Products(ctx context.Context, q string) ([]ProductSize, error) {
	rows, err := s.q.InvoiceProducts(ctx, likeEscape(strings.TrimSpace(q)))
	if err != nil {
		return nil, fmt.Errorf("find products for an invoice: %w", err)
	}
	out := make([]ProductSize, 0, len(rows))
	for _, r := range rows {
		label := strings.TrimSpace(strings.Join(nonEmpty(r.Size, r.Colour), ", "))
		desc := r.ProductName
		if label != "" {
			desc += ", " + label
		}
		ps := ProductSize{ProductID: r.ProductID, VariantID: r.VariantID, Description: desc, ProductName: r.ProductName, SizeLabel: label,
			SKU: r.Sku, Unit: UnitOf(r.NetQuantityUnit), PricePaise: r.PricePaise, BandLimit: r.GstBandLimitPaise, Draft: r.ProductStatus != "active"}
		if r.HsnCode != nil {
			ps.HSN = *r.HsnCode
		}
		if r.GstRateBp != nil {
			v := int(*r.GstRateBp)
			ps.RateBP = &v
		}
		if r.GstOverRateBp != nil {
			v := int(*r.GstOverRateBp)
			ps.OverRateBP = &v
		}
		switch {
		case ps.HSN == "" && ps.RateBP == nil:
			ps.Problem = "Add the HSN code and GST rate in the product first."
		case ps.HSN == "":
			ps.Problem = "Add the HSN code in the product first."
		case ps.RateBP == nil:
			ps.Problem = "Add the GST rate in the product first."
		case ps.PricePaise <= 0:
			ps.Problem = "Set a price for this size in the product first."
		}
		out = append(out, ps)
	}
	return out, nil
}

func nonEmpty(v ...string) []string {
	out := v[:0:0]
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			out = append(out, s)
		}
	}
	return out
}
