package catalog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

const (
	maxStockQuantity = 100000
	minNoteLen       = 3
	maxNoteLen       = 200
)

// AdjustInput is a stock change for one variant.
type AdjustInput struct {
	Mode       string
	Quantity   int
	Reason     string
	Note       string
	RequestKey string // the Idempotency-Key, or ""
}

func (in AdjustInput) check() (map[string]string, string) {
	bad := map[string]string{}
	if in.Mode != ModeAdd && in.Mode != ModeRemove && in.Mode != ModeSet {
		bad["mode"] = "Choose add, remove or set."
	}
	lowest := 1
	if in.Mode == ModeSet {
		lowest = 0
	}
	if in.Quantity < lowest || in.Quantity > maxStockQuantity {
		bad["quantity"] = fmt.Sprintf("Use a number from %d to %d.", lowest, maxStockQuantity)
	}
	switch {
	case in.Reason != ReasonRestock && in.Reason != ReasonAdjustment:
		bad["reason"] = "Choose restock or adjustment."
	case in.Reason == ReasonRestock && in.Mode != ModeAdd:
		bad["reason"] = "Restock can only add stock."
	}
	note, ok := CleanText(in.Note, false)
	needNote := in.Mode != ModeAdd || in.Reason == ReasonAdjustment
	switch {
	case !ok || tooLong(note, maxNoteLen):
		bad["note"] = fmt.Sprintf("Keep the note to %d characters, without special characters.", maxNoteLen)
	case needNote && len([]rune(note)) < minNoteLen:
		bad["note"] = "Say why the stock changes, in a few words."
	}
	if in.RequestKey != "" && !auth.IsUUID(in.RequestKey) {
		bad["idempotency_key"] = "The Idempotency-Key must be a UUID."
	}
	return bad, note
}

// stockResult builds the answer from the numbers after a change.
func stockResult(onHand, delta, reserved, threshold int) StockResult {
	avail := Available(onHand, reserved)
	return StockResult{StockOnHand: onHand, Delta: delta, Reserved: reserved, Available: avail, StockState: VariantStockState(avail, threshold)}
}

// AdjustStock adds, removes or sets the stock of a variant through the database function, the only thing that
// changes stock. Stock is live by nature, so it works on any product that is not in the trash. A retry with the
// same Idempotency-Key returns the first result and adds no second movement.
func (s *Service) AdjustStock(ctx context.Context, actor Actor, variantID string, in AdjustInput) (StockResult, error) {
	if !auth.IsUUID(variantID) {
		return StockResult{}, notFound("variant")
	}
	bad, note := in.check()
	if len(bad) > 0 {
		return StockResult{}, fieldsProblem(bad)
	}
	var key *string
	if in.RequestKey != "" {
		key = &in.RequestKey
	}
	var res StockResult
	replayed := false
	var sku string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		v, err := q.LockVariant(ctx, variantID)
		if noRows(err) || (err == nil && v.ProductDeletedAt != nil) {
			return notFound("variant")
		}
		if err != nil {
			return err
		}
		sku = v.Sku
		nums, err := q.VariantStockNumbers(ctx, variantID)
		if err != nil {
			return err
		}
		if key != nil {
			if delta, err := q.MovementByRequestKey(ctx, dbq.MovementByRequestKeyParams{VariantID: variantID, RequestKey: key}); err == nil {
				res, replayed = stockResult(int(nums.StockOnHand), int(delta), int(nums.Reserved), int(nums.LowStockThreshold)), true
				return nil
			} else if !noRows(err) {
				return err
			}
		}
		_, err = AdjustStockBy(in.Mode, int(nums.StockOnHand), int(nums.Reserved), in.Quantity)
		if err != nil {
			return calcProblem(err, int(nums.Reserved))
		}
		out, err := q.AdjustStock(ctx, dbq.AdjustStockParams{
			VariantID: variantID, Mode: in.Mode, Quantity: int32(in.Quantity), Reason: in.Reason, Actor: actor.Name, //nolint:gosec // bounded above
			Note: nilIfEmpty(note), RequestKey: key,
		})
		if err != nil {
			return stockProblem(err)
		}
		res = stockResult(int(out.StockOnHand), int(out.Delta), int(nums.Reserved), int(nums.LowStockThreshold))
		return record(ctx, q, actor, audit.ActionStockAdjusted, audit.EntityVariant, variantID,
			map[string]any{"name": v.ProductName, "sku": sku, "stock_on_hand": nums.StockOnHand},
			map[string]any{"name": v.ProductName, "sku": sku, "stock_on_hand": out.StockOnHand, "delta": out.Delta, "reason": in.Reason, "note": note})
	})
	if err != nil {
		return StockResult{}, err
	}
	if !replayed {
		slog.InfoContext(ctx, fmt.Sprintf("Stock adjusted by %s, %s for %s", actor.Name, signed(res.Delta), sku))
	}
	return res, nil
}

func signed(n int) string {
	if n >= 0 {
		return fmt.Sprintf("plus %d", n)
	}
	return fmt.Sprintf("minus %d", -n)
}

// calcProblem turns a refused adjustment (checked in Go) into the same answers the database function gives.
func calcProblem(err error, held int) error {
	switch {
	case errors.Is(err, ErrNoChange):
		return unprocessable("NO_CHANGE", "quantity", "The stock already has that number.")
	case errors.Is(err, ErrBelowZero):
		return unprocessable("STOCK_BELOW_ZERO", "quantity", "You cannot remove more than is in stock.")
	case errors.Is(err, ErrAboveMax):
		p := stockTooHigh()
		p.Fields = map[string]string{"quantity": p.Message}
		return p
	case errors.Is(err, ErrBelowReserved):
		p := belowReservedProblem(held)
		p.Fields = map[string]string{"quantity": p.Message}
		return p
	}
	return err
}

// ListMovements returns one page of a variant's stock log with the current numbers.
func (s *Service) ListMovements(ctx context.Context, variantID string, page, size int) (MovementPage, error) {
	if !auth.IsUUID(variantID) {
		return MovementPage{}, notFound("variant")
	}
	nums, err := s.q.VariantStockNumbers(ctx, variantID)
	if noRows(err) {
		return MovementPage{}, notFound("variant")
	}
	if err != nil {
		return MovementPage{}, err
	}
	total, err := s.q.CountStockMovements(ctx, variantID)
	if err != nil {
		return MovementPage{}, err
	}
	rows, err := s.q.ListStockMovements(ctx, dbq.ListStockMovementsParams{
		VariantID: variantID, PageSize: int32(size), PageOffset: int32((page - 1) * size), //nolint:gosec // bounded by the handler
	})
	if err != nil {
		return MovementPage{}, fmt.Errorf("list movements: %w", err)
	}
	out := MovementPage{
		Items: make([]MovementItem, 0, len(rows)), Total: total, StockOnHand: int(nums.StockOnHand), Reserved: int(nums.Reserved),
		Available: Available(int(nums.StockOnHand), int(nums.Reserved)),
	}
	for _, r := range rows {
		out.Items = append(out.Items, MovementItem{
			ID: r.ID, Delta: int(r.Delta), Reason: r.Reason, Actor: r.Actor, Note: deref(r.Note), OrderID: r.OrderID, CreatedAt: r.CreatedAt.UTC(),
		})
	}
	return out, nil
}
