package catalog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Pre-order batches (S8c): plan, open, close, go ahead, extend once, call off, arrive and dispatch. A batch is
// live, not a draft: each action changes it at once, with its audit row and, when the store must follow, a
// call to the store in the same transaction. Piece numbers are given out only by the store, at payment.

// Batch is one batch in the list.
type Batch struct {
	ID              string    `json:"id"`
	ProductID       string    `json:"product_id"`
	ProductName     string    `json:"product_name"`
	ProductSlug     string    `json:"product_slug"`
	Number          int       `json:"number"`
	Label           string    `json:"label"`
	Pieces          int       `json:"pieces"`
	GoAhead         int       `json:"go_ahead"`
	Held            int       `json:"held"`
	OpensOn         string    `json:"opens_on"`
	ClosesOn        string    `json:"closes_on"`
	DispatchBy      string    `json:"dispatch_by"`
	FirstDispatchBy *string   `json:"first_dispatch_by"`
	State           string    `json:"state"`
	Taking          bool      `json:"taking"`
	DaysToDispatch  int       `json:"days_to_dispatch"`
	ClockRed        bool      `json:"clock_red"`
	Actions         []string  `json:"actions"`
	Version         int       `json:"version"`
	CreatedAt       time.Time `json:"created_at"`
}

// BatchSize is a size of the product with the numbers it holds in the batch.
type BatchSize struct {
	VariantID string `json:"variant_id"`
	Size      string `json:"size"`
	Colour    string `json:"colour"`
	SKU       string `json:"sku"`
	Held      int    `json:"held"`
}

// BatchNumber is one piece number: who holds it and since when.
type BatchNumber struct {
	No        int        `json:"no"`
	VariantID string     `json:"variant_id"`
	Size      string     `json:"size"`
	Colour    string     `json:"colour"`
	OrderID   string     `json:"order_id"`
	State     string     `json:"state"`
	HeldAt    time.Time  `json:"held_at"`
	FreedAt   *time.Time `json:"freed_at"`
}

// BatchDetail is a batch with everything Mission Control shows on its page.
type BatchDetail struct {
	Batch
	MakerName    string        `json:"maker_name"`
	CostPaise    *int64        `json:"cost_paise"`
	Notes        string        `json:"notes"`
	OpenedAt     *time.Time    `json:"opened_at"`
	ClosedAt     *time.Time    `json:"closed_at"`
	WentAheadAt  *time.Time    `json:"went_ahead_at"`
	ExtendedAt   *time.Time    `json:"extended_at"`
	ArrivedAt    *time.Time    `json:"arrived_at"`
	DispatchedAt *time.Time    `json:"dispatched_at"`
	CalledOffAt  *time.Time    `json:"called_off_at"`
	Sizes        []BatchSize   `json:"sizes"`
	Numbers      []BatchNumber `json:"numbers"`
	ListPeople   int           `json:"list_people"`
	ListUntold   int           `json:"list_untold"`
	// PurchaseOrder is the PO that fills it (Phase 12a), or nil.
	PurchaseOrder *BatchPO `json:"purchase_order"`
}

// BatchPO is the purchase order a batch is filled by. ID is empty for someone who may not open purchase orders: they
// see its number only.
type BatchPO struct {
	ID     string `json:"id"`
	Number string `json:"number"`
	State  string `json:"state"`
	// VendorName fills Go ahead's maker.
	VendorName string `json:"vendor_name"`
	// BIS is the maker's BIS line (12d), for people who see purchase orders.
	BIS *BIS `json:"bis"`
}

func dayOf(d pgtype.Date) string {
	if !d.Valid {
		return ""
	}
	return d.Time.Format(batchDateLayout)
}

func dateOf(t time.Time) pgtype.Date {
	y, m, d := t.In(batchDay).Date()
	return pgtype.Date{Time: time.Date(y, m, d, 0, 0, 0, 0, time.UTC), Valid: true}
}

// lastDay is the closing day: the day before the moment reservations close.
func lastDay(closesAt time.Time) string {
	return closesAt.In(batchDay).Add(-time.Second).Format(batchDateLayout)
}

// batchOf fills the shared part of a batch from its columns.
func (s *Service) batchOf(b Batch, opens, closes time.Time, dispatch, first pgtype.Date) Batch {
	now := s.now()
	b.Label = BatchLabel(b.Number)
	b.OpensOn = opens.In(batchDay).Format(batchDateLayout)
	b.ClosesOn = lastDay(closes)
	b.DispatchBy = dayOf(dispatch)
	if first.Valid {
		f := dayOf(first)
		b.FirstDispatchBy = &f
	}
	b.Taking = b.State == BatchOpen && now.Before(closes) && b.Held < b.Pieces
	b.DaysToDispatch, b.ClockRed = DispatchClock(dispatch.Time, b.State, now)
	b.Actions = BatchActionsFor(b.State, first.Valid)
	return b
}

// BatchTotals are the counts over every batch still moving, shown above the list whatever page is open.
type BatchTotals struct {
	Open     int `json:"open"`
	Reserved int `json:"reserved"`
	Due      int `json:"due"`
}

// BatchShows are the narrowings of the list, one per tile above it ("" lists every batch).
var BatchShows = map[string]bool{"": true, "open": true, "moving": true, "due": true}

// ListBatches lists one page of batches, or of one product's, the moving ones first, with the total. show (one of
// BatchShows) narrows it to the batches a tile counts, so each tile opens exactly its own number.
func (s *Service) ListBatches(ctx context.Context, productID, show string, page, size int) ([]Batch, int, error) {
	var pid *string
	if productID != "" {
		if !auth.IsUUID(productID) {
			return nil, 0, notFound("product")
		}
		pid = &productID
	}
	rows, err := s.q.ListBatches(ctx, dbq.ListBatchesParams{ProductID: pid, Show: show, RedDays: batchClockRedAt, Today: dateOf(s.now()), PageSize: int32(size), PageOffset: int32((page - 1) * size)}) //nolint:gosec // page and size are bounded by pageParams
	if err != nil {
		return nil, 0, fmt.Errorf("list batches: %w", err)
	}
	out := make([]Batch, 0, len(rows))
	total := 0
	for _, r := range rows {
		total = int(r.TotalRows)
		out = append(out, s.batchOf(Batch{
			ID: r.ID, ProductID: r.ProductID, ProductName: r.ProductName, ProductSlug: r.ProductSlug, Number: int(r.Number),
			Pieces: int(r.Pieces), GoAhead: int(r.GoAhead), Held: int(r.Held), State: r.State, Version: int(r.Version), CreatedAt: r.CreatedAt.UTC(),
		}, r.OpensAt, r.ClosesAt, r.DispatchBy, r.FirstDispatchBy))
	}
	return out, total, nil
}

// BatchTotalsNow counts open batches, reserved pieces and batches due within 3 days or late, over every moving batch.
func (s *Service) BatchTotalsNow(ctx context.Context) (BatchTotals, error) {
	rows, err := s.q.MovingBatches(ctx)
	if err != nil {
		return BatchTotals{}, fmt.Errorf("moving batches: %w", err)
	}
	var t BatchTotals
	for _, r := range rows {
		b := s.batchOf(Batch{State: r.State, Held: int(r.Held)}, r.OpensAt, r.ClosesAt, r.DispatchBy, r.FirstDispatchBy)
		if b.State == BatchOpen {
			t.Open++
		}
		t.Reserved += b.Held
		if b.ClockRed && b.State != BatchPlanned {
			t.Due++
		}
	}
	return t, nil
}

// ForViewer is the batch as this person may see it: what it cost only for money roles (Phase 11b). Every answer that
// carries a BatchDetail (the screens now, MCP tools later) passes through it.
func (d BatchDetail) ForViewer(role string, partner bool) BatchDetail {
	if !auth.Allowed(role, partner, auth.PermCostsView) {
		d.CostPaise = nil
	}
	if d.PurchaseOrder != nil && !auth.Allowed(role, partner, auth.PermPurchasesView) {
		po := *d.PurchaseOrder
		po.ID, po.BIS = "", nil
		d.PurchaseOrder = &po
	}
	return d
}

// GetBatch is one batch with its sizes, its numbers and its product's Notify me list.
func (s *Service) GetBatch(ctx context.Context, id string) (BatchDetail, error) {
	if !auth.IsUUID(id) {
		return BatchDetail{}, notFound("batch")
	}
	r, err := s.q.GetBatch(ctx, id)
	if noRows(err) {
		return BatchDetail{}, notFound("batch")
	}
	if err != nil {
		return BatchDetail{}, fmt.Errorf("read batch: %w", err)
	}
	d := BatchDetail{
		Batch: s.batchOf(Batch{
			ID: r.ID, ProductID: r.ProductID, ProductName: r.ProductName, ProductSlug: r.ProductSlug, Number: int(r.Number),
			Pieces: int(r.Pieces), GoAhead: int(r.GoAhead), Held: int(r.Held), State: r.State, Version: int(r.Version), CreatedAt: r.CreatedAt.UTC(),
		}, r.OpensAt, r.ClosesAt, r.DispatchBy, r.FirstDispatchBy),
		MakerName: deref(r.MakerName), CostPaise: r.CostPaise, Notes: deref(r.Notes),
		OpenedAt: utc(r.OpenedAt), ClosedAt: utc(r.ClosedAt), WentAheadAt: utc(r.WentAheadAt), ExtendedAt: utc(r.ExtendedAt),
		ArrivedAt: utc(r.ArrivedAt), DispatchedAt: utc(r.DispatchedAt), CalledOffAt: utc(r.CalledOffAt),
		Sizes: []BatchSize{}, Numbers: []BatchNumber{},
	}
	sizes, err := s.q.BatchSizes(ctx, dbq.BatchSizesParams{BatchID: id, ProductID: r.ProductID})
	if err != nil {
		return BatchDetail{}, fmt.Errorf("read batch sizes: %w", err)
	}
	for _, z := range sizes {
		d.Sizes = append(d.Sizes, BatchSize{VariantID: z.ID, Size: z.Size, Colour: z.Colour, SKU: z.Sku, Held: int(z.Held)})
	}
	nums, err := s.q.BatchPieceList(ctx, id)
	if err != nil {
		return BatchDetail{}, fmt.Errorf("read batch numbers: %w", err)
	}
	for _, n := range nums {
		d.Numbers = append(d.Numbers, BatchNumber{
			No: int(n.PieceNo), VariantID: n.VariantID, Size: n.Size, Colour: n.Colour, OrderID: n.OrderID, State: n.State,
			HeldAt: n.HeldAt.UTC(), FreedAt: utc(n.FreedAt),
		})
	}
	list, err := s.q.ProductListCount(ctx, r.ProductID)
	if err != nil {
		return BatchDetail{}, fmt.Errorf("read the product list: %w", err)
	}
	d.ListPeople, d.ListUntold = int(list.People), int(list.Untold)
	po, err := s.q.PurchaseOrderOfBatch(ctx, id)
	switch {
	case err == nil:
		d.PurchaseOrder = &BatchPO{ID: po.ID, Number: fmt.Sprintf("PO-%04d", po.Number), State: po.State, VendorName: po.VendorName}
		if d.PurchaseOrder.BIS, err = VendorBIS(ctx, s.q, po.VendorID, s.now()); err != nil {
			return BatchDetail{}, err
		}
		// A batch with an order costs what the order does (12b2); ForViewer hides it as it hides any batch cost.
		v := po.ValuePaise
		d.CostPaise = &v
	case !noRows(err):
		return BatchDetail{}, fmt.Errorf("read the batch's purchase order: %w", err)
	}
	return d, nil
}

// CreateBatch plans the next batch of a product. Nothing shows on the store until it opens.
func (s *Service) CreateBatch(ctx context.Context, actor Actor, productID string, in BatchInput) (BatchDetail, error) {
	plan, bad := checkBatch(in, s.now())
	if bad != nil {
		return BatchDetail{}, fieldsProblem(bad)
	}
	var id, label, name string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		p, err := lockProduct(ctx, q, productID)
		if err != nil {
			return err
		}
		if p.Status == "archived" {
			return archivedProblem()
		}
		n, err := q.NextBatchNumber(ctx, productID)
		if err != nil {
			return fmt.Errorf("next batch number: %w", err)
		}
		if n > maxBatchNumber {
			return problem(http.StatusConflict, "TOO_MANY_BATCHES", "This product already has 99 batches.")
		}
		id, err = q.InsertBatch(ctx, dbq.InsertBatchParams{
			ProductID: productID, Number: n, Pieces: int32(plan.Pieces), GoAhead: int32(plan.GoAhead), //nolint:gosec // bounded by checkBatch
			OpensAt: plan.OpensAt, ClosesAt: plan.ClosesAt, DispatchBy: dateOf(plan.DispatchBy), Notes: nilIfEmpty(plan.Notes),
			CreatedBy: nilIfEmpty(actor.ID),
		})
		if err != nil {
			return fmt.Errorf("insert batch: %w", err)
		}
		label, name = BatchLabel(int(n)), p.Name
		return record(ctx, q, actor, audit.ActionBatchCreated, audit.EntityBatch, id, nil, map[string]any{
			"product": p.Name, "batch": label, "pieces": plan.Pieces, "go_ahead": plan.GoAhead,
			"closes_on": in.ClosesOn, "dispatch_by": in.DispatchBy,
		})
	})
	if err != nil {
		return BatchDetail{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("%s of %s planned by %s", label, name, actor.Name))
	return s.GetBatch(ctx, id)
}

// UpdateBatch changes a planned batch.
func (s *Service) UpdateBatch(ctx context.Context, actor Actor, id string, version int, in BatchInput) (BatchDetail, error) {
	plan, bad := checkBatch(in, s.now())
	if bad != nil {
		return BatchDetail{}, fieldsProblem(bad)
	}
	err := s.batchAction(ctx, actor, id, version, BatchActEdit, func(q *dbq.Queries, b dbq.LockBatchRow) (int64, any, any, error) {
		n, err := q.UpdatePlannedBatch(ctx, dbq.UpdatePlannedBatchParams{
			ID: id, Version: b.Version, Pieces: int32(plan.Pieces), GoAhead: int32(plan.GoAhead), //nolint:gosec // bounded by checkBatch
			OpensAt: plan.OpensAt, ClosesAt: plan.ClosesAt, DispatchBy: dateOf(plan.DispatchBy), Notes: nilIfEmpty(plan.Notes),
		})
		before := map[string]any{"pieces": b.Pieces, "go_ahead": b.GoAhead, "closes_on": lastDay(b.ClosesAt), "dispatch_by": dayOf(b.DispatchBy)}
		after := map[string]any{"pieces": plan.Pieces, "go_ahead": plan.GoAhead, "closes_on": in.ClosesOn, "dispatch_by": in.DispatchBy}
		return n, before, after, err
	})
	if err != nil {
		return BatchDetail{}, err
	}
	return s.GetBatch(ctx, id)
}

// OpenBatch opens a planned batch: the product turns Pre-order on the store at once, and its working copy stops
// carrying a selling state of its own, so a later publish cannot undo it.
func (s *Service) OpenBatch(ctx context.Context, actor Actor, id string, version int) (BatchDetail, error) {
	return s.runBatch(ctx, actor, id, version, BatchActOpen, func(q *dbq.Queries, b dbq.LockBatchRow) (int64, any, any, error) {
		// The product row is locked too, so a publish or restore running now waits and then meets the guard.
		if _, err := q.LockProduct(ctx, b.ProductID); err != nil {
			return 0, nil, nil, fmt.Errorf("lock product: %w", err)
		}
		if b.ProductStatus != "active" || b.ProductDeletedAt != nil {
			return 0, nil, nil, problem(http.StatusUnprocessableEntity, "PRODUCT_NOT_LIVE", "Publish the product first, then open its batch.")
		}
		if !s.now().Before(b.ClosesAt) {
			return 0, nil, nil, unprocessable("CLOSING_DAY_PASSED", "closes_on", "The last day of reservations has passed. Change it first.")
		}
		// A piece may be on the store as Coming soon without a price or its legal facts. Taking money needs them all.
		p, err := s.with(q).GetProduct(ctx, b.ProductID)
		if err != nil {
			return 0, nil, nil, err
		}
		p.SellState = SellPreorder
		p.Readiness = Readiness(p)
		if items, blocked := blockers(p); blocked {
			return 0, nil, nil, &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "NOT_READY", Message: "Finish the items below on the product before opening its batch.", Items: items}
		}
		n, err := q.OpenBatch(ctx, dbq.OpenBatchParams{ID: id, Version: b.Version})
		if uniqueOn(err, "batches_one_open") {
			return 0, nil, nil, problem(http.StatusConflict, "ANOTHER_BATCH_OPEN", "Another batch of this product is open. Close it first.")
		}
		if err != nil || n == 0 {
			return n, nil, nil, err
		}
		if err := s.keepPreOrder(ctx, q, actor, b.ProductID, b.ProductSellState); err != nil {
			return 0, nil, nil, err
		}
		return n, map[string]any{"state": b.State, "sell_state": b.ProductSellState}, map[string]any{"state": BatchOpen, "sell_state": SellPreorder}, nil
	})
}

// keepPreOrder makes the product Pre-order live and takes the selling state out of its working copy. It is written
// every time, under the product lock, so the state read before the lock can never leave it off Pre-order.
func (s *Service) keepPreOrder(ctx context.Context, q *dbq.Queries, actor Actor, productID, _ string) error {
	if err := q.SetProductSellState(ctx, dbq.SetProductSellStateParams{ID: productID, SellState: SellPreorder}); err != nil {
		return fmt.Errorf("set pre-order: %w", err)
	}
	wc, has, err := s.with(q).loadWorkCopy(ctx, entityProduct, productID)
	if err != nil || !has {
		return err
	}
	if _, ok := wc["sell_state"]; !ok {
		return nil
	}
	delete(wc, "sell_state")
	row, err := q.GetEntityDraft(ctx, dbq.GetEntityDraftParams{Entity: entityProduct, EntityID: productID})
	if err != nil {
		return fmt.Errorf("read working copy: %w", err)
	}
	if !wc.hasContent() {
		wc = workCopy{}
	}
	return saveWorkCopy(ctx, q, actor, entityProduct, productID, wc, row.BaseVersion)
}

// CloseBatch stops reservations before the closing day.
func (s *Service) CloseBatch(ctx context.Context, actor Actor, id string, version int) (BatchDetail, error) {
	return s.runBatch(ctx, actor, id, version, BatchActClose, func(q *dbq.Queries, b dbq.LockBatchRow) (int64, any, any, error) {
		n, err := q.CloseBatch(ctx, dbq.CloseBatchParams{ID: id, Version: b.Version})
		return n, map[string]any{"state": b.State}, map[string]any{"state": BatchClosed}, err
	})
}

// GoAheadInput is the maker and what the batch costs, typed by hand.
type GoAheadInput struct {
	MakerName string `json:"maker_name"`
	CostPaise *int64 `json:"cost_paise"`
	// BISOk confirms ordering footwear from a maker with no BIS licence in force (12d), after being asked.
	BISOk bool `json:"bis_ok"`
}

// GoAhead records that the maker starts the batch. Reservations close if they were still open.
func (s *Service) GoAhead(ctx context.Context, actor Actor, id string, version int, in GoAheadInput) (BatchDetail, error) {
	maker, ok := CleanText(in.MakerName, false)
	bad := map[string]string{}
	if !ok || len([]rune(maker)) < 2 || tooLong(maker, maxMakerName) {
		bad["maker_name"] = fmt.Sprintf("Write the maker's name, up to %d characters.", maxMakerName)
	}
	if in.CostPaise != nil && (*in.CostPaise < 0 || *in.CostPaise > maxBatchCost) {
		bad["cost_paise"] = "Use the batch cost in rupees, or leave it empty."
	}
	if in.CostPaise != nil && actor.Role != "" && !auth.Can(actor.Role, auth.PermCostsManage) {
		bad["cost_paise"] = "Only owners, admins and finance write what a batch costs."
	}
	if len(bad) > 0 {
		return BatchDetail{}, fieldsProblem(bad)
	}
	return s.runBatch(ctx, actor, id, version, BatchActGoAhead, func(q *dbq.Queries, b dbq.LockBatchRow) (int64, any, any, error) {
		po, err := batchPO(ctx, q, id)
		if err != nil {
			return 0, nil, nil, err
		}
		// A batch with an order takes its cost from the order (12b2), never a second figure typed here; checked under
		// the batch's lock, so an order attached a moment ago counts.
		if po != nil && in.CostPaise != nil {
			return 0, nil, nil, fieldsProblem(map[string]string{"cost_paise": fmt.Sprintf("This batch's cost comes from PO-%04d.", po.Number)})
		}
		n, err := q.GoAheadBatch(ctx, dbq.GoAheadBatchParams{ID: id, Version: b.Version, MakerName: &maker, CostPaise: in.CostPaise})
		if err != nil || n == 0 {
			return n, nil, nil, err
		}
		// Its purchase order goes to the maker with it (12b1), asking first when it is footwear with no BIS licence (12d).
		number, withoutBIS, err := orderBatchPO(ctx, q, actor, po, b.DispatchBy, true, s.now(), in.BISOk)
		after := map[string]any{"state": BatchBeingMade, "maker": maker, "cost_paise": in.CostPaise}
		if number != "" {
			after["purchase_order"] = number
		}
		if withoutBIS {
			after["without_bis"] = true
		}
		return n, map[string]any{"state": b.State}, after, err
	})
}

// ExtendBatch moves the dispatch date later, once. The first promise is kept.
func (s *Service) ExtendBatch(ctx context.Context, actor Actor, id string, version int, newDay string) (BatchDetail, error) {
	var notices []string // the shoppers' new date emails, sent once the change is saved
	detail, err := s.runBatch(ctx, actor, id, version, BatchActExtend, func(q *dbq.Queries, b dbq.LockBatchRow) (int64, any, any, error) {
		d, bad := checkExtend(b.DispatchBy.Time, newDay, s.now())
		if bad != nil {
			return 0, nil, nil, fieldsProblem(bad)
		}
		n, err := q.ExtendBatch(ctx, dbq.ExtendBatchParams{ID: id, Version: b.Version, DispatchBy: dateOf(d)})
		if err != nil || n == 0 {
			return n, nil, nil, err
		}
		// The new date reaches every order holding the batch's pieces (13b-2c): their lines take it, each paid one
		// gets a line on its timeline, and the store emails each of those shoppers once, with the choice to cancel.
		orders, err := q.BatchNewDate(ctx, dbq.BatchNewDateParams{BatchID: id, Actor: "mc:" + strings.ToLower(actor.ID), DispatchBy: dateOf(d)})
		if err != nil {
			return 0, nil, nil, fmt.Errorf("move the orders to the new date: %w", err)
		}
		for _, o := range orders {
			oid, err := outbox.Enqueue(ctx, q, outbox.Event{Name: outbox.OrderNewDate, Entity: outbox.EntityOrder, EntityID: o, Tags: []string{"orders"},
				DedupeKey: outbox.OrderNewDate + ":" + o + ":" + id, ActorID: actor.ID})
			if err != nil {
				return 0, nil, nil, err
			}
			if oid != "" {
				notices = append(notices, oid)
			}
		}
		return n, map[string]any{"dispatch_by": dayOf(b.DispatchBy)}, map[string]any{"dispatch_by": newDay, "orders_to_email": len(orders)}, nil
	})
	if err == nil {
		s.dispatch(ctx, notices)
	}
	return detail, err
}

// CallOffBatch ends a batch for good. While pieces are reserved it is refused: the screen first refunds every
// order holding one (orders.RefundBatch), then calls off. The product goes back to Notify me when it was Pre-order.
func (s *Service) CallOffBatch(ctx context.Context, actor Actor, id string, version int, reason string) (BatchDetail, error) {
	why, ok := CleanText(reason, true)
	if !ok || len([]rune(why)) < 3 || tooLong(why, maxBatchNotes) {
		return BatchDetail{}, fieldsProblem(map[string]string{"reason": "Say why the batch is called off, in a few words."})
	}
	return s.runBatch(ctx, actor, id, version, BatchActCallOff, func(q *dbq.Queries, b dbq.LockBatchRow) (int64, any, any, error) {
		held, err := q.BatchHeldCount(ctx, id)
		if err != nil {
			return 0, nil, nil, fmt.Errorf("count reserved pieces: %w", err)
		}
		if held > 0 {
			return 0, nil, nil, problem(http.StatusConflict, "PIECES_RESERVED", fmt.Sprintf(
				"%d pieces are still reserved, so their orders are refunded first. Try calling off again.", held))
		}
		notes := strings.TrimSpace(deref(b.Notes) + "\n\nCalled off: " + why)
		n, err := q.CallOffBatch(ctx, dbq.CallOffBatchParams{ID: id, Version: b.Version, Notes: nilIfEmpty(tail(notes, maxBatchNotes))})
		if err != nil || n == 0 {
			return n, nil, nil, err
		}
		sell := b.ProductSellState
		other, err := q.OtherOpenBatch(ctx, dbq.OtherOpenBatchParams{ProductID: b.ProductID, ID: id})
		if err != nil {
			return 0, nil, nil, fmt.Errorf("look for another open batch: %w", err)
		}
		// Back to Notify me only when this batch was the product's live one and no other batch is open.
		if b.State != BatchPlanned && sell == SellPreorder && !other {
			if err := q.SetProductSellState(ctx, dbq.SetProductSellStateParams{ID: b.ProductID, SellState: SellNotify}); err != nil {
				return 0, nil, nil, batchOpenOr(fmt.Errorf("set notify me: %w", err))
			}
			sell = SellNotify
		}
		return n, map[string]any{"state": b.State, "sell_state": b.ProductSellState}, map[string]any{"state": BatchCalledOff, "sell_state": sell, "reason": why}, nil
	})
}

// tail keeps the last max runes of s, so a long history of notes keeps its newest part.
func tail(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[len(r)-max:])
}

// ArriveBatch records the good pieces per size: the reserved ones stay with their orders and the rest enters
// stock, one movement per size naming the batch.
func (s *Service) ArriveBatch(ctx context.Context, actor Actor, id string, version int, in []ArrivalSize) (BatchDetail, error) {
	return s.runBatch(ctx, actor, id, version, BatchActArrive, func(q *dbq.Queries, b dbq.LockBatchRow) (int64, any, any, error) {
		rows, err := q.BatchSizes(ctx, dbq.BatchSizesParams{BatchID: id, ProductID: b.ProductID})
		if err != nil {
			return 0, nil, nil, fmt.Errorf("read batch sizes: %w", err)
		}
		sizes := make([]sizeHeld, 0, len(rows))
		names := map[string]string{}
		for _, z := range rows {
			label := sizeLabel(z.Size, z.Colour)
			sizes = append(sizes, sizeHeld{VariantID: z.ID, Label: label, Held: int(z.Held)})
			names[z.ID] = label
		}
		toStock, bad := arrivalStock(sizes, in)
		if bad != nil {
			return 0, nil, nil, &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "ARRIVAL_COUNTS", Message: "Please check the counts.", Fields: bad}
		}
		// Its purchase order is locked now, after the batch and before any size (12b1).
		po, err := batchPO(ctx, q, id)
		if err != nil {
			return 0, nil, nil, err
		}
		into := map[string]int{}
		// Sizes in one order, as Stock in and Receive lock them, so two saves never wait on each other.
		vids := make([]string, 0, len(toStock))
		for vid := range toStock {
			vids = append(vids, vid)
		}
		slices.Sort(vids)
		for _, vid := range vids {
			qty := toStock[vid]
			if _, err := q.ReceiveBatchStock(ctx, dbq.ReceiveBatchStockParams{BatchID: id, VariantID: vid, Quantity: int32(qty), Actor: actor.Name}); err != nil { //nolint:gosec // bounded by arrivalStock
				return 0, nil, nil, stockProblem(err)
			}
			into[names[vid]] = qty
		}
		n, err := q.ArriveBatch(ctx, dbq.ArriveBatchParams{ID: id, Version: b.Version})
		if err != nil || n == 0 {
			return n, nil, nil, err
		}
		good := map[string]int{}
		for _, a := range in {
			good[a.VariantID] += a.Good // a size listed twice counts twice, as its stock does
		}
		number, err := receiveBatchPO(ctx, q, actor, po, good, b.DispatchBy)
		after := map[string]any{"state": BatchReady, "into_stock": into}
		if number != "" {
			after["purchase_order"] = number
		}
		return n, map[string]any{"state": b.State}, after, err
	})
}

// DispatchBatch marks every piece of the batch dispatched.
func (s *Service) DispatchBatch(ctx context.Context, actor Actor, id string, version int) (BatchDetail, error) {
	return s.runBatch(ctx, actor, id, version, BatchActDispatch, func(q *dbq.Queries, b dbq.LockBatchRow) (int64, any, any, error) {
		// A batch is dispatched only when every order holding its pieces has left us (S10a1-1).
		waiting, err := q.BatchOrdersWaiting(ctx, id)
		if err != nil {
			return 0, nil, nil, fmt.Errorf("count orders to send: %w", err)
		}
		if waiting.Waiting > 0 {
			word := "orders"
			if waiting.Waiting == 1 {
				word = "order"
			}
			msg := fmt.Sprintf("%d %s of this batch %s not left us yet. Dispatch them from Orders first.", waiting.Waiting, word,
				map[bool]string{true: "has", false: "have"}[waiting.Waiting == 1])
			if waiting.OnOther > 0 {
				msg += fmt.Sprintf(" %d of them also %s for another batch to arrive.", waiting.OnOther, map[bool]string{true: "waits", false: "wait"}[waiting.OnOther == 1])
			}
			return 0, nil, nil, problem(http.StatusConflict, "ORDERS_WAITING", msg)
		}
		n, err := q.DispatchBatch(ctx, dbq.DispatchBatchParams{ID: id, Version: b.Version})
		return n, map[string]any{"state": b.State}, map[string]any{"state": BatchDispatched}, err
	})
}

func sizeLabel(size, colour string) string {
	l := strings.TrimSpace(strings.TrimSpace(size) + " " + strings.TrimSpace(colour))
	if l == "" {
		return "One size"
	}
	return l
}

// batchChange is one action's write: rows changed, and the audit before and after.
type batchChange func(q *dbq.Queries, b dbq.LockBatchRow) (int64, any, any, error)

// runBatch runs an action and answers with the batch as it is now.
func (s *Service) runBatch(ctx context.Context, actor Actor, id string, version int, action string, change batchChange) (BatchDetail, error) {
	if err := s.batchAction(ctx, actor, id, version, action, change); err != nil {
		return BatchDetail{}, err
	}
	return s.GetBatch(ctx, id)
}

// batchActionAudit names each action in the audit log.
var batchActionAudit = map[string]string{
	BatchActEdit: audit.ActionBatchUpdated, BatchActOpen: audit.ActionBatchOpened, BatchActClose: audit.ActionBatchClosed,
	BatchActGoAhead: audit.ActionBatchWentAhead, BatchActExtend: audit.ActionBatchExtended, BatchActCallOff: audit.ActionBatchCalledOff,
	BatchActArrive: audit.ActionBatchArrived, BatchActDispatch: audit.ActionBatchDispatched,
}

// batchActionWords is how the log line says it.
var batchActionWords = map[string]string{
	BatchActEdit: "changed", BatchActOpen: "opened", BatchActClose: "closed", BatchActGoAhead: "sent ahead to the maker",
	BatchActExtend: "given a new dispatch date", BatchActCallOff: "called off", BatchActArrive: "received", BatchActDispatch: "dispatched",
}

// storeFollows lists the actions the store must hear about: what it shows changes.
var storeFollows = map[string]bool{
	BatchActOpen: true, BatchActClose: true, BatchActGoAhead: true, BatchActExtend: true, BatchActCallOff: true, BatchActArrive: true,
}

// batchAction locks the batch, checks the version and the state, runs the change, writes the audit row and
// queues the store call, all in one transaction, then sends the call.
func (s *Service) batchAction(ctx context.Context, actor Actor, id string, version int, action string, change batchChange) error {
	if !auth.IsUUID(id) {
		return notFound("batch")
	}
	var queued []string
	var label, name string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		b, err := q.LockBatch(ctx, id)
		if noRows(err) {
			return notFound("batch")
		}
		if err != nil {
			return fmt.Errorf("lock batch: %w", err)
		}
		if int(b.Version) != version {
			return stale(b.Version)
		}
		if !BatchCan(b.State, action, b.ExtendedAt != nil) {
			return badTransition(batchStateWords(b.State))
		}
		n, before, after, err := change(q, b)
		if err != nil {
			return err
		}
		if n == 0 {
			return stale(b.Version)
		}
		label, name = BatchLabel(int(b.Number)), b.ProductName
		if storeFollows[action] {
			oid, err := enqueueProduct(ctx, q, outbox.ProductChanged, b.ProductID, actor.ID, 0)
			if err != nil {
				return fmt.Errorf("queue the store call: %w", err)
			}
			if oid != "" {
				queued = append(queued, oid)
			}
		}
		withName := func(v any) any {
			m, ok := v.(map[string]any)
			if !ok {
				return v
			}
			m["product"], m["batch"] = name, label
			return m
		}
		return record(ctx, q, actor, batchActionAudit[action], audit.EntityBatch, id, withName(before), withName(after))
	})
	if err != nil {
		return err
	}
	s.dispatch(ctx, queued)
	slog.InfoContext(ctx, fmt.Sprintf("%s of %s %s by %s", label, name, batchActionWords[action], actor.Name))
	return nil
}

// batchStateWords is a state as the screen says it.
func batchStateWords(state string) string {
	switch state {
	case BatchPlanned:
		return "planned"
	case BatchOpen:
		return "open"
	case BatchClosed:
		return "closed"
	case BatchBeingMade:
		return "being made"
	case BatchReady:
		return "ready"
	case BatchDispatched:
		return "dispatched"
	case BatchCalledOff:
		return "called off"
	}
	return state
}

// batchOpenOr turns the database's refusal to move a product off Pre-order while its batch is open into words.
func batchOpenOr(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "NR043" {
		return problem(http.StatusConflict, "BATCH_OPEN", "A batch of this product is open, so it stays Pre-order. Close the batch first.")
	}
	return err
}
