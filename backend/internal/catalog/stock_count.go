package catalog

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Stock count (Phase 3): the pieces on a shelf are scanned, then compared with Mission Control's stock, and the
// differences are applied in one save as adjustments with the reason "Stock count". Only the sizes scanned are
// counted; a size not scanned is left as it is.

// maxCountSizes is the most sizes one count takes.
const maxCountSizes = 300

// CountItem is one size and how many pieces were found of it.
type CountItem struct {
	VariantID string `json:"variant_id" validate:"required,uuid"`
	Counted   int    `json:"counted" validate:"min=0,max=100000"`
}

// CountRow is one counted size beside what Mission Control has.
type CountRow struct {
	VariantID   string `json:"variant_id"`
	ProductName string `json:"product_name"`
	Size        string `json:"size"`
	SKU         string `json:"sku"`
	OnHand      int    `json:"on_hand"`
	Counted     int    `json:"counted"`
	Change      int    `json:"change"`
	Reserved    int    `json:"reserved"`
	// Problem says why this size cannot take the count (fewer pieces found than are held for orders).
	Problem string `json:"problem,omitempty"`
}

// StockCount is the comparison, or what was applied.
type StockCount struct {
	Rows    []CountRow `json:"rows"`
	Applied int        `json:"applied"` // sizes changed, 0 for a check
}

func checkCountItems(items []CountItem) (map[string]int, []string, error) {
	if len(items) == 0 || len(items) > maxCountSizes {
		return nil, nil, unprocessable("BAD_ITEMS", "items", "Scan at least one piece first.")
	}
	byID := map[string]int{}
	for _, it := range items {
		id := strings.ToLower(it.VariantID)
		if _, seen := byID[id]; !auth.IsUUID(id) || seen || it.Counted < 0 || it.Counted > maxStockQuantity {
			return nil, nil, unprocessable("BAD_ITEMS", "items", "Each size once, with a count from 0 up.")
		}
		byID[id] = it.Counted
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	slices.Sort(ids) // a fixed order, so two saves at once never wait on each other
	return byID, ids, nil
}

// CountStock compares the counted sizes with Mission Control's stock (apply false), or applies the differences in one
// save, all or none (apply true). A retry with the same key changes nothing twice.
func (s *Service) CountStock(ctx context.Context, actor Actor, items []CountItem, apply bool, requestKey string) (StockCount, error) {
	if !auth.Can(actor.Role, auth.PermStockAdjust) {
		return StockCount{}, problem(http.StatusForbidden, "FORBIDDEN", "Only owners, admins and operations change stock.")
	}
	byID, ids, err := checkCountItems(items)
	if err != nil {
		return StockCount{}, err
	}
	if apply && !auth.IsUUID(requestKey) {
		return StockCount{}, unprocessable("BAD_KEY", "idempotency_key", "The Idempotency-Key must be a UUID.")
	}
	key := strings.ToLower(requestKey)
	out := StockCount{Rows: []CountRow{}}
	err = s.inTx(ctx, func(q *dbq.Queries) error {
		for _, id := range ids {
			v, err := q.LockVariant(ctx, id)
			if noRows(err) || (err == nil && v.ProductDeletedAt != nil) {
				return notFound("variant")
			}
			if err != nil {
				return err
			}
			nums, err := q.VariantStockNumbers(ctx, id)
			if err != nil {
				return err
			}
			row := CountRow{VariantID: id, ProductName: v.ProductName, Size: sizeName(v.Size, v.Colour), SKU: v.Sku,
				OnHand: int(nums.StockOnHand), Counted: byID[id], Reserved: int(nums.Reserved)}
			row.Change = row.Counted - row.OnHand
			if row.Counted < row.Reserved {
				row.Problem = fmt.Sprintf("%d %s held for orders, so the count cannot go below %d.", row.Reserved, pieceWord(row.Reserved), row.Reserved)
			}
			if apply && row.Change != 0 {
				if row.Problem != "" {
					return problem(http.StatusConflict, "BELOW_HELD", row.Size+" of "+row.ProductName+": "+row.Problem)
				}
				in := AdjustInput{Mode: ModeSet, Quantity: row.Counted, Reason: ReasonAdjustment, Note: "Stock count"}
				if _, _, _, err := adjustOne(ctx, q, actor, id, in, in.Note, &key); err != nil {
					return err
				}
				out.Applied++
			}
			out.Rows = append(out.Rows, row)
		}
		return nil
	})
	if err != nil {
		return StockCount{}, err
	}
	if apply {
		slog.InfoContext(ctx, fmt.Sprintf("Stock count by %s, %d of %d sizes changed", actor.Name, out.Applied, len(ids)))
	}
	return out, nil
}

func pieceWord(n int) string {
	if n == 1 {
		return "piece is"
	}
	return "pieces are"
}
