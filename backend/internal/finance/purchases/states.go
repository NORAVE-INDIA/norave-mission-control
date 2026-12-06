package purchases

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// What happens to a purchase order after it is made: ordered, pieces received, closed short or cancelled (12a, 12b1).

// Order sends a draft to the maker: its lines are fixed from then on. It needs the day the maker said it will be ready.
// Footwear from a maker with no BIS licence in force today asks first (12d): bisOK confirms it, and the audit row says so.
func (s *Service) Order(ctx context.Context, a Actor, id string, version int, bisOK bool) (PO, error) {
	return s.change(ctx, a, id, version, audit.ActionPurchaseOrdered, func(q *dbq.Queries, p PO, note map[string]any) error {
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
		without, err := catalog.BISAsk(ctx, q, id, s.now(), bisOK)
		if err != nil {
			return err
		}
		if without {
			note["without_bis"] = true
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
	return s.change(ctx, a, id, version, audit.ActionPurchaseCancelled, func(q *dbq.Queries, p PO, _ map[string]any) error {
		if p.State != StateDraft && p.State != StateOrdered {
			return problem(http.StatusConflict, "ENDED", "This purchase order has already ended.", nil)
		}
		if p.Received > 0 {
			return problem(http.StatusConflict, "RECEIVED", "Some pieces came in already, so close it short instead.", nil)
		}
		n, err := q.CancelPurchaseOrder(ctx, dbq.CancelPurchaseOrderParams{ID: id, Version: int32(version), Reason: reason, ByName: a.Name}) //nolint:gosec // a version is small
		if err == nil && n == 0 {
			return errStale
		}
		return err
	})
}

// change runs one state change on a locked PO at the version the person read, with its audit row.
func (s *Service) change(ctx context.Context, a Actor, id string, version int, action string, do func(q *dbq.Queries, p PO, note map[string]any) error) (PO, error) {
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
		// What the action adds to its audit row, such as ordering without a BIS licence.
		note := map[string]any{}
		if err := do(q, before, note); err != nil {
			return err
		}
		after, err := s.read(ctx, q, a, id)
		if err != nil {
			return err
		}
		number = after.Number
		row := auditOf(after)
		for k, v := range note {
			row[k] = v
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: action, Entity: audit.EntityPurchase, EntityID: id,
			Before: map[string]any{"state": before.State}, After: row})
	})
	if err != nil {
		return PO{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Purchase order %s %s by %s", number, strings.TrimPrefix(action, "purchase_order."), a.Name), "purchase_order", id)
	return s.Get(ctx, a, id)
}

// CloseShort ends an ordered PO the maker will not finish, with a reason: what came in stays, the rest is no longer
// expected and the order is no longer late.
func (s *Service) CloseShort(ctx context.Context, a Actor, id string, version int, reason string) (PO, error) {
	if !mayManage(a) {
		return PO{}, errNoManage
	}
	reason = strings.TrimSpace(reason)
	if n := len([]rune(reason)); n == 0 || n > maxReason {
		return PO{}, fieldsProblem(map[string]string{"reason": "Say in a few words why the rest is not coming."})
	}
	return s.change(ctx, a, id, version, audit.ActionPurchaseClosed, func(q *dbq.Queries, p PO, _ map[string]any) error {
		if p.State != StateOrdered {
			return problem(http.StatusConflict, "NOT_ORDERED", "Only an ordered purchase order is closed short.", nil)
		}
		if p.BatchID != "" {
			return problem(http.StatusConflict, "BATCH_PO", "This order fills a batch: it ends with the batch's Arrived, or call the batch off on Batches.", nil)
		}
		n, err := q.ClosePurchaseOrderShort(ctx, dbq.ClosePurchaseOrderShortParams{ID: id, Version: int32(version), Reason: reason, ByName: a.Name}) //nolint:gosec // a version is small
		if err == nil && n == 0 {
			return errStale
		}
		return err
	})
}

// ReceiveLine is one size's pieces counted in.
type ReceiveLine struct {
	VariantID string `json:"variant_id" validate:"max=40"`
	Quantity  int    `json:"quantity" validate:"min=0,max=1000000"`
}

// ReceiveInput is one Receive: a key for the save (a retry with it adds nothing twice), the pieces per size, and Over
// when the person confirmed taking more than was ordered.
type ReceiveInput struct {
	Key   string        `json:"key" validate:"max=40"`
	Lines []ReceiveLine `json:"lines" validate:"max=500"`
	Over  bool          `json:"over"`
}

var errNoReceive = problem(http.StatusForbidden, "FORBIDDEN", "Only owners, admins and operations bring pieces into stock.", nil)

// Receive brings an ordered PO's pieces into stock (ready to ship stock; a batch's PO comes in with the batch's
// Arrived): part or all, each size a restock movement naming the PO and a receipt row, all in one save. More than was
// ordered asks first. Once every piece is in, the PO is received.
func (s *Service) Receive(ctx context.Context, a Actor, id string, in ReceiveInput) (PO, error) {
	if !mayView(a) || !auth.Can(a.Role, auth.PermStockAdjust) {
		return PO{}, errNoReceive
	}
	if !auth.IsUUID(id) {
		return PO{}, errNotFound
	}
	key := strings.ToLower(strings.TrimSpace(in.Key))
	if !auth.IsUUID(key) {
		return PO{}, problem(http.StatusUnprocessableEntity, "BAD_KEY", "This save has no key. Close it and try again.", nil)
	}
	bad := map[string]string{}
	if len(in.Lines) == 0 || len(in.Lines) > maxLines {
		bad["lines"] = "Count at least one size in."
	}
	want := map[string]int{}
	for i, l := range in.Lines {
		v := strings.ToLower(strings.TrimSpace(l.VariantID))
		switch {
		case !auth.IsUUID(v) || want[v] > 0:
			bad[fmt.Sprintf("lines.%d", i)] = "Each size once."
		case l.Quantity < 1 || l.Quantity > maxQuantity:
			bad[fmt.Sprintf("lines.%d", i)] = fmt.Sprintf("Count 1 to %d pieces.", maxQuantity)
		default:
			want[v] = l.Quantity
		}
	}
	if len(bad) > 0 {
		return PO{}, fieldsProblem(bad)
	}
	var number string
	var done bool
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		lock, err := q.LockPurchaseOrder(ctx, id)
		if noRows(err) {
			return errNotFound
		}
		if err != nil {
			return fmt.Errorf("lock purchase order: %w", err)
		}
		number = Number(lock.Number)
		if lock.BatchID != "" {
			return problem(http.StatusConflict, "BATCH_PO", "This order fills a batch, so its pieces come in with the batch's Arrived on Batches.", nil)
		}
		// The same save again (its answer was lost): nothing more is added (its yes to more than ordered was given the first
		// time, so it is not asked again). Changed counts under the same save are never
		// guessed at: the person checks what came in and saves the rest as a new count.
		if prior, err := q.PurchaseReceiptsOfKey(ctx, dbq.PurchaseReceiptsOfKeyParams{PoID: id, RequestKey: key}); err != nil {
			return fmt.Errorf("read the save's receipts: %w", err)
		} else if len(prior) > 0 {
			same := len(prior) == len(want)
			for _, r := range prior {
				same = same && want[r.VariantID] == int(r.Quantity)
			}
			if !same {
				return problem(http.StatusConflict, "COUNT_CHANGED", "These pieces were already taken in by this count. Close it, check what came in, and receive only what is left.", nil)
			}
			return nil
		}
		if lock.State != StateOrdered {
			return problem(http.StatusConflict, "NOT_ORDERED", "Only an ordered purchase order takes pieces in.", nil)
		}
		lines, err := q.PurchaseOrderLines(ctx, id)
		if err != nil {
			return fmt.Errorf("read purchase order lines: %w", err)
		}
		left := map[string]int{}
		names := map[string]string{}
		for _, l := range lines {
			left[l.VariantID] = int(l.Quantity - l.Received)
			names[l.VariantID] = l.ProductName + " " + strings.TrimSpace(l.Size+" "+l.Colour)
		}
		over := false
		for i, l := range in.Lines {
			v := strings.ToLower(strings.TrimSpace(l.VariantID))
			rest, on := left[v]
			switch {
			case !on:
				bad[fmt.Sprintf("lines.%d", i)] = "This size is not on the order."
			case l.Quantity > rest && !in.Over:
				over = true
				bad[fmt.Sprintf("lines.%d", i)] = fmt.Sprintf("Only %d more %s ordered. Take in more anyway?", max(rest, 0), map[bool]string{true: "was", false: "were"}[rest == 1])
			}
		}
		if len(bad) > 0 {
			if over {
				return problem(http.StatusUnprocessableEntity, "OVER_ORDERED", "More pieces than were ordered. Check the counts, or take them in anyway.", bad)
			}
			return fieldsProblem(bad)
		}
		ids := make([]string, 0, len(want))
		for v := range want {
			ids = append(ids, v)
		}
		slices.Sort(ids) // sizes are locked in one order, as Stock in does
		var by *string
		if auth.IsUUID(a.ID) {
			by = &a.ID
		}
		actor := catalog.Actor{ID: a.ID, Name: a.Name, Role: a.Role}
		came := make([]string, 0, len(ids))
		for _, v := range ids {
			_, replayed, err := catalog.ReceiveIn(ctx, q, actor, v, want[v], "Received on "+number, key)
			if err != nil {
				return err
			}
			// The key already added stock elsewhere (another order, or a Stock in): never a receipt without its pieces.
			if replayed {
				return problem(http.StatusConflict, "KEY_USED", "This count was already used. Close it and receive again.", nil)
			}
			qty := int32(want[v]) //nolint:gosec // checked to be at most 10,000 above
			if _, err := q.InsertPurchaseReceipt(ctx, dbq.InsertPurchaseReceiptParams{PoID: id, VariantID: v, Quantity: qty, Source: "stock",
				RequestKey: &key, ReceivedBy: by, ReceivedByName: a.Name}); err != nil {
				return fmt.Errorf("record the receipt: %w", err)
			}
			came = append(came, fmt.Sprintf("%s x %d", names[v], want[v]))
			left[v] -= want[v]
		}
		done = true
		for _, rest := range left {
			if rest > 0 {
				done = false
			}
		}
		if done {
			if err := q.MarkPurchaseReceived(ctx, dbq.MarkPurchaseReceivedParams{ID: id, ByName: a.Name}); err != nil {
				return fmt.Errorf("mark received: %w", err)
			}
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionPurchaseReceived, Entity: audit.EntityPurchase, EntityID: id,
			After: map[string]any{"po": number, "received": came, "all_in": done}})
	})
	if err != nil {
		return PO{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Pieces received on %s by %s", number, a.Name), "purchase_order", id, "all_in", done)
	return s.Get(ctx, a, id)
}
