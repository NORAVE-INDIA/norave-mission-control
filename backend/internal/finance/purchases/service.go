package purchases

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Service reads and changes purchase orders. It keeps no state.
type Service struct {
	db  auth.DB
	q   *dbq.Queries
	now func() time.Time
}

// NewService builds the service. A nil clock is time.Now.
func NewService(d auth.DB, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{db: d, q: dbq.New(d), now: now}
}

func problem(status int, code, msg string, fields map[string]string) *httpapi.Problem {
	return &httpapi.Problem{Status: status, Code: code, Message: msg, Fields: fields}
}

func fieldsProblem(bad map[string]string) error {
	return problem(http.StatusUnprocessableEntity, "VALIDATION", "Please check the highlighted fields.", bad)
}

var (
	errNotFound = problem(http.StatusNotFound, "NOT_FOUND", "That purchase order is not here.", nil)
	errNoView   = problem(http.StatusForbidden, "FORBIDDEN", "Only owners, admins, finance and operations see purchase orders.", nil)
	errNoManage = problem(http.StatusForbidden, "FORBIDDEN", "Only owners, admins and finance make, order and cancel purchase orders.", nil)
	errStale    = problem(http.StatusConflict, "STALE_VERSION", "Someone changed this purchase order since you opened it. Close it and open it again to see their changes.", nil)
)

func noRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

func uniqueViolation(err error, index string) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == index
}

func mayView(a Actor) bool    { return auth.Can(a.Role, auth.PermPurchasesView) }
func mayManage(a Actor) bool  { return auth.Can(a.Role, auth.PermPurchasesManage) }
func seesPrices(a Actor) bool { return auth.Can(a.Role, auth.PermCostsView) }

func shown(a Actor, p int64) *int64 {
	if !seesPrices(a) {
		return nil
	}
	return &p
}

func batchLabel(product string, number int32) string {
	if product == "" {
		return ""
	}
	return product + ", " + catalog.BatchLabel(int(number))
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func day(s string) pgtype.Date {
	t, err := time.ParseInLocation(time.DateOnly, s, gst.IST)
	return pgtype.Date{Time: t, Valid: err == nil && s != ""}
}

var likeEscape = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// List answers a page of POs, newest first. Operations see quantities and days, never prices.
func (s *Service) List(ctx context.Context, a Actor, f Filter) (List, error) {
	if !mayView(a) {
		return List{}, errNoView
	}
	if f.Size != 10 && f.Size != 20 && f.Size != 50 && f.Size != 100 {
		f.Size = 20
	}
	f.Page = max(1, min(f.Page, 10000))
	switch f.State {
	case StateDraft, StateOrdered, StateReceived, StateClosedShort, StateCancelled:
	default:
		f.State = ""
	}
	if !auth.IsUUID(f.VendorID) {
		f.VendorID = ""
	}
	q := strings.TrimSpace(f.Q)
	if len([]rune(q)) > 100 {
		q = string([]rune(q)[:100])
	}
	pattern, number := likeEscape.Replace(q), numberOf(q)
	rows, err := s.q.ListPurchaseOrders(ctx, dbq.ListPurchaseOrdersParams{State: f.State, VendorID: f.VendorID, Q: q, Number: number, Pattern: pattern,
		Lim: int32(f.Size), Off: int32((f.Page - 1) * f.Size)}) //nolint:gosec // a page is small
	if err != nil {
		return List{}, fmt.Errorf("list purchase orders: %w", err)
	}
	total, err := s.q.CountPurchaseOrders(ctx, dbq.CountPurchaseOrdersParams{State: f.State, VendorID: f.VendorID, Q: q, Number: number, Pattern: pattern})
	if err != nil {
		return List{}, fmt.Errorf("count purchase orders: %w", err)
	}
	out := List{Items: make([]Row, 0, len(rows)), Total: int(total), Amounts: seesPrices(a), CanManage: mayManage(a)}
	now := s.now()
	for _, r := range rows {
		out.Items = append(out.Items, Row{ID: r.ID, Number: Number(r.Number), State: r.State, VendorName: r.VendorName,
			BatchLabel: batchLabel(r.BatchProduct, r.BatchNumber), ExpectedOn: r.ExpectedOn, Late: late(r.State, r.ExpectedOn, now),
			Lines: int(r.Lines), Pieces: int(r.Pieces), ValuePaise: shown(a, r.ValuePaise)})
	}
	return out, nil
}

// Get answers one PO in full.
func (s *Service) Get(ctx context.Context, a Actor, id string) (PO, error) {
	if !mayView(a) {
		return PO{}, errNoView
	}
	if !auth.IsUUID(id) {
		return PO{}, errNotFound
	}
	return s.read(ctx, s.q, a, id)
}

func (s *Service) read(ctx context.Context, q *dbq.Queries, a Actor, id string) (PO, error) {
	r, err := q.GetPurchaseOrder(ctx, id)
	if noRows(err) {
		return PO{}, errNotFound
	}
	if err != nil {
		return PO{}, fmt.Errorf("read purchase order: %w", err)
	}
	p := PO{ID: r.ID, Number: Number(r.Number), State: r.State, VendorID: r.VendorID, VendorName: r.VendorName, VendorActive: r.VendorActive,
		BatchID: r.BatchID, BatchLabel: batchLabel(r.BatchProduct, r.BatchNumber), ExpectedOn: r.ExpectedOn, Late: late(r.State, r.ExpectedOn, s.now()),
		Note: r.Note, OrderedAt: r.OrderedAt, OrderedByName: r.OrderedByName, EndReason: r.EndReason, EndedAt: r.EndedAt, EndedByName: r.EndedByName,
		Version: int(r.Version), CreatedByName: r.CreatedByName, CreatedAt: r.CreatedAt, UpdatedByName: r.UpdatedByName, UpdatedAt: r.UpdatedAt,
		Lines: []Line{}, CanManage: mayManage(a)}
	lines, err := q.PurchaseOrderLines(ctx, id)
	if err != nil {
		return PO{}, fmt.Errorf("read purchase order lines: %w", err)
	}
	var value int64
	for _, l := range lines {
		p.Lines = append(p.Lines, Line{VariantID: l.VariantID, ProductID: l.ProductID, ProductName: l.ProductName, SKU: l.Sku, Size: l.Size,
			Colour: l.Colour, Quantity: int(l.Quantity), PricePaise: shown(a, l.PricePaise)})
		p.Pieces += int(l.Quantity)
		value += int64(l.Quantity) * l.PricePaise
	}
	p.ValuePaise = shown(a, value)
	return p, nil
}

// FormFor answers what the PO sheet picks from: active vendors, the batches a PO may fill and the sizes it may order,
// each with the price a new line starts at. self is the draft being changed ("" for a new one): its own batch and
// sizes stay offered.
func (s *Service) FormFor(ctx context.Context, a Actor, self string) (Form, error) {
	if !mayManage(a) {
		return Form{}, errNoManage
	}
	also := []string{}
	if auth.IsUUID(self) {
		lines, err := s.q.PurchaseOrderLines(ctx, self)
		if err != nil {
			return Form{}, fmt.Errorf("read draft lines: %w", err)
		}
		for _, l := range lines {
			also = append(also, l.VariantID)
		}
	} else {
		self = ""
	}
	out := Form{Vendors: []VendorPick{}, Batches: []BatchPick{}, Sizes: []SizePick{}}
	vs, err := s.q.VendorPicks(ctx, nil)
	if err != nil {
		return Form{}, fmt.Errorf("read vendors: %w", err)
	}
	for _, v := range vs {
		out.Vendors = append(out.Vendors, VendorPick{ID: v.ID, Name: v.Name})
	}
	bs, err := s.q.PurchaseBatches(ctx, self)
	if err != nil {
		return Form{}, fmt.Errorf("read batches: %w", err)
	}
	for _, b := range bs {
		out.Batches = append(out.Batches, BatchPick{ID: b.ID, ProductID: b.ProductID, Label: batchLabel(b.ProductName, b.Number), State: b.State})
	}
	sizes, err := s.q.PurchaseSizes(ctx, also)
	if err != nil {
		return Form{}, fmt.Errorf("read sizes: %w", err)
	}
	for _, z := range sizes {
		var start *int64
		if z.StartPrice >= 0 {
			start = shown(a, z.StartPrice)
		}
		out.Sizes = append(out.Sizes, SizePick{VariantID: z.VariantID, ProductID: z.ProductID, ProductName: z.ProductName, SKU: z.Sku, Size: z.Size,
			Colour: z.Colour, Orderable: z.Orderable, StartPricePaise: start, CostVendorID: z.CostVendorID})
	}
	return out, nil
}

// Save makes a draft PO (no id) or saves over a draft. Only a draft changes; an ordered PO's lines are fixed.
func (s *Service) Save(ctx context.Context, a Actor, id string, in Input) (PO, error) {
	if !mayManage(a) {
		return PO{}, errNoManage
	}
	if id != "" && !auth.IsUUID(id) {
		return PO{}, errNotFound
	}
	kept := ""
	if id != "" {
		if r, err := s.q.GetPurchaseOrder(ctx, id); err == nil {
			kept = r.ExpectedOn
		}
	}
	in, bad := clean(in, kept, s.now())
	if len(bad) > 0 {
		return PO{}, fieldsProblem(bad)
	}
	saved, number := id, ""
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		var before *PO
		if id != "" {
			lock, err := q.LockPurchaseOrder(ctx, id)
			if noRows(err) {
				return errNotFound
			}
			if err != nil {
				return fmt.Errorf("lock purchase order: %w", err)
			}
			if lock.State != StateDraft {
				return problem(http.StatusConflict, "NOT_DRAFT", "This purchase order was sent to the maker, so it no longer changes. Cancel it and make a new one.", nil)
			}
			if int(lock.Version) != in.Version {
				return errStale
			}
			was, err := s.read(ctx, q, a, id)
			if err != nil {
				return err
			}
			before = &was
		}
		if err := s.check(ctx, q, in, before); err != nil {
			return err
		}
		var by *string
		if auth.IsUUID(a.ID) {
			by = &a.ID
		}
		if id == "" {
			row, err := q.InsertPurchaseOrder(ctx, dbq.InsertPurchaseOrderParams{VendorID: in.VendorID, BatchID: optional(in.BatchID),
				ExpectedOn: day(in.ExpectedOn), Note: in.Note, CreatedBy: by, ByName: a.Name})
			if err != nil {
				return batchTaken(err)
			}
			saved = row.ID
		} else {
			n, err := q.UpdatePurchaseOrderDraft(ctx, dbq.UpdatePurchaseOrderDraftParams{ID: id, Version: int32(in.Version), VendorID: in.VendorID, //nolint:gosec // a version is small
				BatchID: optional(in.BatchID), ExpectedOn: day(in.ExpectedOn), Note: in.Note, ByName: a.Name})
			if err != nil {
				return batchTaken(err)
			}
			if n == 0 {
				return errStale
			}
			if err := q.ClearPurchaseOrderLines(ctx, id); err != nil {
				return err
			}
		}
		for i, l := range in.Lines {
			if err := q.AddPurchaseOrderLine(ctx, dbq.AddPurchaseOrderLineParams{PoID: saved, VariantID: l.VariantID, Position: int32(i), //nolint:gosec // at most 200 lines
				Quantity: int32(l.Quantity), PricePaise: l.PricePaise}); err != nil { //nolint:gosec // at most 10,000
				return fmt.Errorf("save purchase order line: %w", err)
			}
		}
		after, err := s.read(ctx, q, a, saved)
		if err != nil {
			return err
		}
		number = after.Number
		action, prev := audit.ActionPurchaseAdded, any(nil)
		if before != nil {
			action, prev = audit.ActionPurchaseChanged, auditOf(*before)
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: action, Entity: audit.EntityPurchase, EntityID: saved,
			Before: prev, After: auditOf(after)})
	})
	if err != nil {
		return PO{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Purchase order %s saved by %s", number, a.Name), "purchase_order", saved)
	return s.Get(ctx, a, saved)
}

// check reads the vendor, the batch and the sizes a PO names: an active vendor (or the one a draft already had), a batch
// still being planned, taken or made, and sizes that may be ordered (or that the draft already had), all of the batch's
// product when it names one.
func (s *Service) check(ctx context.Context, q *dbq.Queries, in Input, before *PO) error {
	bad := map[string]string{}
	v, err := q.PurchaseVendor(ctx, in.VendorID)
	switch {
	case noRows(err):
		bad["vendor_id"] = "Choose the vendor."
	case err != nil:
		return fmt.Errorf("read vendor: %w", err)
	case !v.Active && (before == nil || before.VendorID != in.VendorID):
		bad["vendor_id"] = v.Name + " is switched off on Vendors. Choose another, or switch it on first."
	}
	product := ""
	if in.BatchID != "" {
		b, err := q.PurchaseBatch(ctx, in.BatchID)
		switch {
		case noRows(err):
			bad["batch_id"] = "Choose a batch from the list, or none."
		case err != nil:
			return fmt.Errorf("read batch: %w", err)
		case (b.State == "dispatched" || b.State == "called_off") && (before == nil || before.BatchID != in.BatchID):
			bad["batch_id"] = "That batch is " + map[string]string{"dispatched": "dispatched", "called_off": "called off"}[b.State] + ", so it needs no order."
		default:
			product = b.ProductID
			// One live PO per batch: named here, so the person sees which (the unique index catches a save at the same moment).
			other, err := q.PurchaseOrderOfBatch(ctx, in.BatchID)
			switch {
			case err == nil && (before == nil || other.ID != before.ID):
				bad["batch_id"] = "That batch already has " + Number(other.Number) + ". Change that one, or cancel it first."
			case err != nil && !noRows(err):
				return fmt.Errorf("read the batch's purchase order: %w", err)
			}
		}
	}
	had := map[string]bool{}
	if before != nil {
		for _, l := range before.Lines {
			had[l.VariantID] = true
		}
	}
	ids := make([]string, len(in.Lines))
	for i, l := range in.Lines {
		ids[i] = l.VariantID
	}
	sizes, err := q.PurchaseSizes(ctx, ids)
	if err != nil {
		return fmt.Errorf("read sizes: %w", err)
	}
	known := map[string]dbq.PurchaseSizesRow{}
	for _, z := range sizes {
		known[z.VariantID] = z
	}
	for i, l := range in.Lines {
		z, ok := known[l.VariantID]
		key := fmt.Sprintf("lines.%d", i)
		switch {
		case !ok || (!z.Orderable && !had[l.VariantID]):
			bad[key] = "This size is archived or gone. Take it off the order."
		case product != "" && z.ProductID != product:
			bad[key] = "A purchase order for a batch holds that product's sizes only."
		}
	}
	if len(bad) > 0 {
		return fieldsProblem(bad)
	}
	return nil
}

// batchTaken turns the one-PO-per-batch index refusing a save made at the same moment as another into a field error.
func batchTaken(err error) error {
	if !uniqueViolation(err, "purchase_orders_batch_key") {
		return fmt.Errorf("save purchase order: %w", err)
	}
	return fieldsProblem(map[string]string{"batch_id": "That batch got a purchase order a moment ago. Close this and open it again to see it."})
}

// Order sends a draft to the maker: its lines are fixed from then on. It needs the day the maker said it will be ready.
func (s *Service) Order(ctx context.Context, a Actor, id string, version int) (PO, error) {
	return s.change(ctx, a, id, version, audit.ActionPurchaseOrdered, func(q *dbq.Queries, p PO) error {
		switch {
		case p.State != StateDraft:
			return problem(http.StatusConflict, "NOT_DRAFT", "This purchase order was already sent to the maker.", nil)
		case p.ExpectedOn == "":
			return fieldsProblem(map[string]string{"expected_on": "Give the day the maker said it will be ready before ordering."})
		case day(p.ExpectedOn).Time.Before(today(s.now())):
			return fieldsProblem(map[string]string{"expected_on": "That day has gone by. Change it to the day the maker says now, then order."})
		case !p.VendorActive:
			return fieldsProblem(map[string]string{"vendor_id": p.VendorName + " is switched off on Vendors. Switch it on, or choose another vendor."})
		case len(p.Lines) == 0:
			return fieldsProblem(map[string]string{"lines": "Add at least one size."})
		}
		// A draft saved days ago is checked again as it is sent: its batch still open, its sizes still sold.
		in := Input{VendorID: p.VendorID, BatchID: p.BatchID, Lines: make([]LineInput, len(p.Lines))}
		for i, l := range p.Lines {
			in.Lines[i] = LineInput{VariantID: l.VariantID, Quantity: l.Quantity}
		}
		if err := s.check(ctx, q, in, &PO{ID: p.ID}); err != nil {
			return err
		}
		n, err := q.OrderPurchaseOrder(ctx, dbq.OrderPurchaseOrderParams{ID: id, Version: int32(version), ByName: a.Name}) //nolint:gosec // a version is small
		if err == nil && n == 0 {
			return errStale
		}
		return err
	})
}

// Cancel ends a draft or ordered PO with a reason; it keeps its number and stays readable.
func (s *Service) Cancel(ctx context.Context, a Actor, id string, version int, reason string) (PO, error) {
	if !mayManage(a) {
		return PO{}, errNoManage
	}
	reason = strings.TrimSpace(reason)
	if n := len([]rune(reason)); n == 0 || n > maxReason {
		return PO{}, fieldsProblem(map[string]string{"reason": "Say in a few words why it is cancelled."})
	}
	return s.change(ctx, a, id, version, audit.ActionPurchaseCancelled, func(q *dbq.Queries, p PO) error {
		if p.State != StateDraft && p.State != StateOrdered {
			return problem(http.StatusConflict, "ENDED", "This purchase order has already ended.", nil)
		}
		n, err := q.CancelPurchaseOrder(ctx, dbq.CancelPurchaseOrderParams{ID: id, Version: int32(version), Reason: reason, ByName: a.Name}) //nolint:gosec // a version is small
		if err == nil && n == 0 {
			return errStale
		}
		return err
	})
}

// change runs one state change on a locked PO at the version the person read, with its audit row.
func (s *Service) change(ctx context.Context, a Actor, id string, version int, action string, do func(q *dbq.Queries, p PO) error) (PO, error) {
	if !mayManage(a) {
		return PO{}, errNoManage
	}
	if !auth.IsUUID(id) {
		return PO{}, errNotFound
	}
	var number string
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		lock, err := q.LockPurchaseOrder(ctx, id)
		if noRows(err) {
			return errNotFound
		}
		if err != nil {
			return fmt.Errorf("lock purchase order: %w", err)
		}
		if int(lock.Version) != version {
			return errStale
		}
		before, err := s.read(ctx, q, a, id)
		if err != nil {
			return err
		}
		if err := do(q, before); err != nil {
			return err
		}
		after, err := s.read(ctx, q, a, id)
		if err != nil {
			return err
		}
		number = after.Number
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: action, Entity: audit.EntityPurchase, EntityID: id,
			Before: map[string]any{"state": before.State}, After: auditOf(after)})
	})
	if err != nil {
		return PO{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Purchase order %s %s by %s", number, strings.TrimPrefix(action, "purchase_order."), a.Name), "purchase_order", id)
	return s.Get(ctx, a, id)
}

// auditOf is a PO as the audit log keeps it: who and what, in words, with its value.
func auditOf(p PO) map[string]any {
	lines := make([]string, len(p.Lines))
	var value int64
	for i, l := range p.Lines {
		lines[i] = fmt.Sprintf("%s %s x %d", l.ProductName, strings.TrimSpace(l.Size+" "+l.Colour), l.Quantity)
		if l.PricePaise != nil {
			value += *l.PricePaise * int64(l.Quantity)
		}
	}
	out := map[string]any{"po": p.Number, "vendor": p.VendorName, "state": p.State, "pieces": p.Pieces, "lines": lines, "expected_on": p.ExpectedOn,
		"value": catalog.FormatRupees(value)}
	if p.BatchLabel != "" {
		out["batch"] = p.BatchLabel
	}
	if p.EndReason != "" {
		out["reason"] = p.EndReason
	}
	return out
}
