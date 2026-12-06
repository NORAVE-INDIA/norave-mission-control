package catalog

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// A batch and the purchase order that fills it (Phase 12b1). The batch's actions move its order: Go ahead sends a draft
// order to the maker, Arrived records the good pieces as received. The order is locked right after the batch row and
// before any size, so the lock order is always the batch, its order, then the sizes.

// batchPO is the batch's live purchase order, locked, or nil when it has none.
func batchPO(ctx context.Context, q *dbq.Queries, batchID string) (*dbq.LockPurchaseOrderOfBatchRow, error) {
	po, err := q.LockPurchaseOrderOfBatch(ctx, batchID)
	if noRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("lock the batch's purchase order: %w", err)
	}
	return &po, nil
}

// orderBatchPO sends the batch's draft order to the maker as the batch goes ahead, ready by the batch's dispatch day when
// it had no day of its own (or one gone by). As Order on the order itself, a switched off vendor or a size no longer
// sold stops it (checked when going ahead; at arrival the pieces came, so it is sent as it is). An order already sent
// is left as it is. Answers the order's number for the batch's audit row; the order gets its own.
//
// When checked (Go ahead), footwear from a maker with no BIS licence in force asks first (12d), after the other checks,
// so nobody is asked about a licence for an order that could not go anyway; bisOK is the person's yes. It answers whether
// it went with no licence, for the batch's audit row too.
func orderBatchPO(ctx context.Context, q *dbq.Queries, actor Actor, po *dbq.LockPurchaseOrderOfBatchRow, dispatch pgtype.Date, check bool, now time.Time, bisOK bool) (string, bool, error) {
	if po == nil {
		return "", false, nil
	}
	number := fmt.Sprintf("PO-%04d", po.Number)
	if po.State != "draft" {
		return number, false, nil
	}
	withoutBIS := false
	if check {
		if err := batchPOReady(ctx, q, po.ID, number); err != nil {
			return "", false, err
		}
		var err error
		if withoutBIS, err = BISAsk(ctx, q, po.ID, now, bisOK); err != nil {
			return "", false, err
		}
	}
	if err := q.OrderBatchPurchaseOrder(ctx, dbq.OrderBatchPurchaseOrderParams{ID: po.ID, ByName: actor.Name, DispatchBy: dispatch}); err != nil {
		return "", false, fmt.Errorf("order the batch's purchase order: %w", err)
	}
	after := map[string]any{"po": number, "state": "ordered", "by": "the batch going ahead"}
	if withoutBIS {
		after["without_bis"] = true
	}
	return number, withoutBIS, record(ctx, q, actor, audit.ActionPurchaseOrdered, audit.EntityPurchase, po.ID, map[string]any{"state": "draft"}, after)
}

// BISAsk asks first before footwear is ordered from a maker with no BIS licence in force today (12d): a 409 BIS_ASK in
// plain words, which the person confirms by sending the same call again with ok. It answers whether the order goes
// without one, for the order's audit row. Purchase orders' Order and a batch's Go ahead both use it.
func BISAsk(ctx context.Context, q *dbq.Queries, poID string, today time.Time, ok bool) (bool, error) {
	r, err := q.PurchaseOrderBIS(ctx, dbq.PurchaseOrderBISParams{Today: dateOf(batchToday(today)), PoID: poID})
	if err != nil {
		return false, fmt.Errorf("read the maker's BIS licences: %w", err)
	}
	if !r.Footwear || r.InForce {
		return false, nil
	}
	if !ok {
		return false, problem(http.StatusConflict, "BIS_ASK", r.VendorName+" has no BIS licence in force today, and footwear must come from a BIS licensed maker. Order anyway?")
	}
	return true, nil
}

// batchPOReady refuses Go ahead while its draft order names a switched off vendor or a size no longer sold.
func batchPOReady(ctx context.Context, q *dbq.Queries, poID, number string) error {
	p, err := q.GetPurchaseOrder(ctx, poID)
	if err != nil {
		return fmt.Errorf("read the batch's purchase order: %w", err)
	}
	if !p.VendorActive {
		return problem(http.StatusConflict, "PO_NOT_READY", number+" names "+p.VendorName+", who is switched off on Vendors. Change the order first, then go ahead.")
	}
	lines, err := q.PurchaseOrderLines(ctx, poID)
	if err != nil {
		return fmt.Errorf("read the batch's purchase order: %w", err)
	}
	ids := make([]string, len(lines))
	for i, l := range lines {
		ids[i] = l.VariantID
	}
	sizes, err := q.PurchaseSizes(ctx, ids)
	if err != nil {
		return fmt.Errorf("read the batch's sizes: %w", err)
	}
	for _, z := range sizes {
		if !z.Orderable {
			return problem(http.StatusConflict, "PO_NOT_READY", number+" has a size no longer sold. Take it off the order first, then go ahead.")
		}
	}
	return nil
}

// receiveBatchPO records the batch's good pieces against its purchase order, a receipt per size on the order, and marks
// the order received: the batch's arrival is the order's. A draft made after the batch went ahead is sent first (the
// pieces came, so it was ordered); an order already ended is left.
func receiveBatchPO(ctx context.Context, q *dbq.Queries, actor Actor, po *dbq.LockPurchaseOrderOfBatchRow, good map[string]int, dispatch pgtype.Date) (string, error) {
	if po == nil {
		return "", nil
	}
	number := fmt.Sprintf("PO-%04d", po.Number)
	switch po.State {
	case "draft":
		if _, _, err := orderBatchPO(ctx, q, actor, po, dispatch, false, time.Time{}, false); err != nil {
			return "", err
		}
	case "ordered":
	default:
		return number, nil
	}
	lines, err := q.PurchaseOrderLines(ctx, po.ID)
	if err != nil {
		return "", fmt.Errorf("read the batch's purchase order: %w", err)
	}
	var by *string
	if auth.IsUUID(actor.ID) {
		by = &actor.ID
	}
	for _, l := range lines {
		n := good[l.VariantID]
		if n <= 0 {
			continue
		}
		if _, err := q.InsertPurchaseReceipt(ctx, dbq.InsertPurchaseReceiptParams{PoID: po.ID, VariantID: l.VariantID, Quantity: int32(n), Source: "batch", //nolint:gosec // a batch holds at most 500
			ReceivedBy: by, ReceivedByName: actor.Name}); err != nil {
			return "", fmt.Errorf("record the batch's receipt: %w", err)
		}
	}
	if err := q.MarkPurchaseReceived(ctx, dbq.MarkPurchaseReceivedParams{ID: po.ID, ByName: actor.Name}); err != nil {
		return "", fmt.Errorf("mark the batch's purchase order received: %w", err)
	}
	return number, record(ctx, q, actor, audit.ActionPurchaseReceived, audit.EntityPurchase, po.ID, map[string]any{"state": "ordered"},
		map[string]any{"po": number, "all_in": true, "by": "the batch arriving"})
}

// BIS is a maker's BIS line (12d): valid or ending (Until is the last day a licence in force runs to), ended, or none
// on record. Vendors, purchase orders and batches all show it.
type BIS struct {
	State string `json:"state"`
	Until string `json:"until"`
}

// LicenceEndingDays is how close to its end a licence is called ending.
const LicenceEndingDays = 30

// LicenceState is a licence's state on a day (IST days): not_yet, valid, ending (its last 30 days) or ended.
func LicenceState(from, until, today time.Time) string {
	day := func(t time.Time) string { return t.In(batchDay).Format(time.DateOnly) }
	switch {
	case day(today) < day(from):
		return "not_yet"
	case day(today) > day(until):
		return "ended"
	case day(until) <= day(today.AddDate(0, 0, LicenceEndingDays)):
		return "ending"
	}
	return "valid"
}

// BISOf is a maker's BIS line from the last day a licence in force today runs to ("" when none) and whether one ended.
func BISOf(until string, ended bool, now time.Time) BIS {
	if u, err := time.ParseInLocation(time.DateOnly, until, batchDay); err == nil {
		return BIS{State: LicenceState(now, u, now), Until: until}
	}
	if ended {
		return BIS{State: "ended"}
	}
	return BIS{State: "none"}
}

// VendorBIS reads a maker's BIS line today, or nil when the vendor is not there.
func VendorBIS(ctx context.Context, q *dbq.Queries, vendorID string, now time.Time) (*BIS, error) {
	r, err := q.VendorBIS(ctx, dbq.VendorBISParams{Today: dateOf(batchToday(now)), VendorID: vendorID})
	if noRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the maker's BIS licences: %w", err)
	}
	b := BISOf(r.BisUntil, r.BisEnded, now)
	return &b, nil
}
