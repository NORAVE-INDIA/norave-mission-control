package catalog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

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
		var err error
		res, replayed, sku, err = adjustOne(ctx, q, actor, variantID, in, note, key)
		return err
	})
	if err != nil {
		return StockResult{}, err
	}
	if !replayed {
		slog.InfoContext(ctx, fmt.Sprintf("Stock adjusted by %s, %s for %s", actor.Name, signed(res.Delta), sku))
	}
	return res, nil
}

// adjustOne changes one size's stock inside the caller's transaction, with its audit row: the one place a person's
// stock change is made, for Adjust stock and for Stock in by scanning. A retry key already used on this size answers
// the first result (replayed) and changes nothing.
func adjustOne(ctx context.Context, q *dbq.Queries, actor Actor, variantID string, in AdjustInput, note string, key *string) (StockResult, bool, string, error) {
	v, err := q.LockVariant(ctx, variantID)
	if noRows(err) || (err == nil && v.ProductDeletedAt != nil) {
		return StockResult{}, false, "", notFound("variant")
	}
	if err != nil {
		return StockResult{}, false, "", err
	}
	nums, err := q.VariantStockNumbers(ctx, variantID)
	if err != nil {
		return StockResult{}, false, "", err
	}
	if key != nil {
		delta, err := q.MovementByRequestKey(ctx, dbq.MovementByRequestKeyParams{VariantID: variantID, RequestKey: key})
		if err == nil {
			return stockResult(int(nums.StockOnHand), int(delta), int(nums.Reserved), int(nums.LowStockThreshold)), true, v.Sku, nil
		}
		if !noRows(err) {
			return StockResult{}, false, "", err
		}
	}
	if _, err := AdjustStockBy(in.Mode, int(nums.StockOnHand), int(nums.Reserved), in.Quantity); err != nil {
		return StockResult{}, false, "", calcProblem(err, int(nums.Reserved))
	}
	out, err := q.AdjustStock(ctx, dbq.AdjustStockParams{
		VariantID: variantID, Mode: in.Mode, Quantity: int32(in.Quantity), Reason: in.Reason, Actor: actor.Name, //nolint:gosec // bounded above
		Note: nilIfEmpty(note), RequestKey: key,
	})
	if err != nil {
		return StockResult{}, false, "", stockProblem(err)
	}
	res := stockResult(int(out.StockOnHand), int(out.Delta), int(nums.Reserved), int(nums.LowStockThreshold))
	err = record(ctx, q, actor, audit.ActionStockAdjusted, audit.EntityVariant, variantID,
		map[string]any{"name": v.ProductName, "sku": v.Sku, "stock_on_hand": nums.StockOnHand},
		map[string]any{"name": v.ProductName, "sku": v.Sku, "stock_on_hand": out.StockOnHand, "delta": out.Delta, "reason": in.Reason, "note": note})
	return res, false, v.Sku, err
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

// ReceiveIn adds pieces of one size to stock inside the caller's transaction (a purchase order's Receive, Phase 12b1):
// a restock movement with its note and audit sentence, as Stock in. A size not on sale is refused. The same request key
// for the size adds nothing twice and answers what it added the first time, and that it was there already.
func ReceiveIn(ctx context.Context, q *dbq.Queries, actor Actor, variantID string, qty int, note, key string) (int, bool, error) {
	v, err := q.LockVariant(ctx, variantID)
	if noRows(err) || (err == nil && v.ProductDeletedAt != nil) {
		return 0, false, notFound("variant")
	}
	if err != nil {
		return 0, false, err
	}
	if v.Status != "active" {
		return 0, false, problem(http.StatusConflict, "VARIANT_ARCHIVED", sizeName(v.Size, v.Colour)+" of "+v.ProductName+" is archived, so it takes no stock in.")
	}
	k := strings.ToLower(key)
	res, replayed, _, err := adjustOne(ctx, q, actor, variantID, AdjustInput{Mode: ModeAdd, Quantity: qty, Reason: ReasonRestock, Note: note}, note, &k)
	return res.Delta, replayed, err
}

// maxReceivePerSize is the most pieces of one size one Stock in takes.
const maxReceivePerSize = 1000

// ReceiveItem is one size and how many of its pieces came in.
type ReceiveItem struct {
	VariantID string `json:"variant_id" validate:"required,uuid"`
	Quantity  int    `json:"quantity" validate:"required,min=1,max=1000"`
}

// ReceivedStock is what Stock in did: each size's stock after it, and how many pieces were added in all.
type ReceivedStock struct {
	Sizes  map[string]StockResult `json:"sizes"`
	Pieces int                    `json:"pieces"`
}

// ReceiveStock adds the pieces counted by scanning (S17 Stock in) to their sizes in one save, all or none, each as a
// restock movement with its audit sentence, like Adjust stock. The same request key sent again (a retried save)
// adds nothing twice. Sizes are changed in a fixed order so two saves at once never wait on each other.
func (s *Service) ReceiveStock(ctx context.Context, actor Actor, items []ReceiveItem, requestKey string) (ReceivedStock, error) {
	if !auth.Can(actor.Role, auth.PermStockAdjust) {
		return ReceivedStock{}, problem(http.StatusForbidden, "FORBIDDEN", "Only owners, admins and operations change stock.")
	}
	if len(items) == 0 || len(items) > 200 {
		return ReceivedStock{}, unprocessable("BAD_ITEMS", "items", "Scan at least one piece before saving.")
	}
	if !auth.IsUUID(requestKey) {
		return ReceivedStock{}, unprocessable("BAD_KEY", "idempotency_key", "The Idempotency-Key must be a UUID.")
	}
	byID := map[string]int{}
	for _, it := range items {
		id := strings.ToLower(it.VariantID)
		if !auth.IsUUID(id) || byID[id] > 0 || it.Quantity < 1 || it.Quantity > maxReceivePerSize {
			return ReceivedStock{}, unprocessable("BAD_ITEMS", "items", fmt.Sprintf("Each size once, with 1 to %d pieces.", maxReceivePerSize))
		}
		byID[id] = it.Quantity
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	out := ReceivedStock{Sizes: map[string]StockResult{}}
	key := strings.ToLower(requestKey)
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		for _, id := range ids {
			// Only a size on sale takes stock in; an archived one is refused, as the screen says.
			v, err := q.LockVariant(ctx, id)
			if noRows(err) || (err == nil && v.ProductDeletedAt != nil) {
				return notFound("variant")
			}
			if err != nil {
				return err
			}
			if v.Status != "active" {
				return problem(http.StatusConflict, "VARIANT_ARCHIVED", sizeName(v.Size, v.Colour)+" of "+v.ProductName+" is archived, so it takes no stock in.")
			}
			in := AdjustInput{Mode: ModeAdd, Quantity: byID[id], Reason: ReasonRestock, Note: "Stock in by scanning"}
			res, replayed, _, err := adjustOne(ctx, q, actor, id, in, in.Note, &key)
			if err != nil {
				return err
			}
			// The same count saved before (an answer that was lost) with a different number since: never guess, say so.
			if replayed && res.Delta != byID[id] {
				return problem(http.StatusConflict, "COUNT_CHANGED", fmt.Sprintf(
					"%s of %s was already added by this count, %d pieces. Close, check its stock, and scan only what is left in a new count.",
					sizeName(v.Size, v.Colour), v.ProductName, res.Delta))
			}
			out.Sizes[id] = res
			out.Pieces += byID[id]
		}
		return nil
	})
	if err != nil {
		return ReceivedStock{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Stock in by %s, %d pieces to %d sizes", actor.Name, out.Pieces, len(ids)))
	return out, nil
}
