package catalog

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"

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
// it had no day of its own. An order already sent is left as it is. Answers the order's number for the audit row.
func orderBatchPO(ctx context.Context, q *dbq.Queries, actor Actor, po *dbq.LockPurchaseOrderOfBatchRow, dispatch pgtype.Date) (string, error) {
	if po == nil {
		return "", nil
	}
	if po.State == "draft" {
		if err := q.OrderBatchPurchaseOrder(ctx, dbq.OrderBatchPurchaseOrderParams{ID: po.ID, ByName: actor.Name, DispatchBy: dispatch}); err != nil {
			return "", fmt.Errorf("order the batch's purchase order: %w", err)
		}
	}
	return fmt.Sprintf("PO-%04d", po.Number), nil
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
		if _, err := orderBatchPO(ctx, q, actor, po, dispatch); err != nil {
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
	return number, nil
}
