package catalog

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/publish"
)

// SetPriceInput is a price change for one or more variants of a product.
type SetPriceInput struct {
	VariantIDs []string
	Kind       string
	PricePaise int64
	MRPPaise   int64 // regular only, a sale takes the regular price's MRP
	StartsAt   *time.Time
	EndsAt     *time.Time // sale only
	Note       string
	RequestKey string // the Idempotency-Key, or ""
}

func (in SetPriceInput) check() (map[string]string, string) {
	bad := map[string]string{}
	if n := len(in.VariantIDs); n < 1 || n > MaxVariants {
		bad["variant_ids"] = fmt.Sprintf("Choose 1 to %d variants.", MaxVariants)
	}
	seen := map[string]bool{}
	for _, id := range in.VariantIDs {
		if !auth.IsUUID(id) || seen[id] {
			bad["variant_ids"] = "Send each variant once, by its id."
		}
		seen[id] = true
	}
	switch {
	case in.Kind != KindRegular && in.Kind != KindSale:
		bad["kind"] = "Choose regular or sale."
	case in.Kind == KindRegular && in.EndsAt != nil:
		bad["ends_at"] = "A regular price has no end."
	case in.Kind == KindSale && in.EndsAt == nil:
		bad["ends_at"] = "A sale needs an end."
	}
	if in.PricePaise < 1 {
		bad["price_paise"] = "Enter a price above zero."
	}
	if in.Kind == KindRegular && in.MRPPaise < 1 {
		bad["mrp_paise"] = "Enter the MRP."
	}
	if in.RequestKey != "" && !auth.IsUUID(in.RequestKey) {
		bad["idempotency_key"] = "The Idempotency-Key must be a UUID."
	}
	note, ok := CleanText(in.Note, false)
	if !ok || tooLong(note, 200) {
		bad["note"] = "Keep the note to 200 characters, without special characters."
	}
	return bad, note
}

// SetPrices writes a regular price or a sale for the variants, all or nothing. A repeat with the same
// Idempotency-Key returns the first result and writes nothing.
func (s *Service) SetPrices(ctx context.Context, actor Actor, productID string, in SetPriceInput) ([]CreatedPrice, error) {
	bad, note := in.check()
	if len(bad) > 0 {
		return nil, fieldsProblem(bad)
	}
	var out []CreatedPrice
	var productName string
	var queued []string
	replayed := false
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		p, err := lockEditableProduct(ctx, q, productID)
		if err != nil {
			return err
		}
		productName = p.Name
		locked, err := q.LockVariants(ctx, in.VariantIDs)
		if err != nil {
			return err
		}
		byID := map[string]dbq.LockVariantsRow{}
		for _, v := range locked {
			byID[v.ID] = v
		}
		for _, id := range in.VariantIDs {
			if v, ok := byID[id]; !ok || v.ProductID != productID || v.Status != "active" {
				return fieldProblem("variant_ids", "Every variant must be an active variant of this product.")
			}
		}
		if in.RequestKey != "" {
			again, err := replayPrices(ctx, q, in, byID)
			if err != nil {
				return err
			}
			if again != nil {
				out, replayed = again, true
				return nil
			}
		}
		out, err = s.writePrices(ctx, q, actor, in, note, byID, p.Name)
		if err != nil {
			return err
		}
		return s.liveAfterPrice(ctx, q, actor, p.Status, productID, &queued)
	})
	if err != nil {
		return nil, err
	}
	s.dispatch(ctx, queued)
	if !replayed {
		slog.InfoContext(ctx, fmt.Sprintf("Price set by %s, %s for %d variants of %s", actor.Name, FormatRupees(in.PricePaise), len(out), productName))
	}
	return out, nil
}

// replayPrices returns the rows an earlier call with the same Idempotency-Key wrote, or nil when there are none.
func replayPrices(ctx context.Context, q *dbq.Queries, in SetPriceInput, byID map[string]dbq.LockVariantsRow) ([]CreatedPrice, error) {
	rows, err := q.PriceRowsByRequestKey(ctx, dbq.PriceRowsByRequestKeyParams{RequestKey: &in.RequestKey, VariantIds: in.VariantIDs})
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	out := make([]CreatedPrice, 0, len(rows))
	for _, r := range rows {
		out = append(out, CreatedPrice{
			ID: r.ID, VariantID: r.VariantID, SKU: byID[r.VariantID].Sku, Kind: r.Kind, PricePaise: r.PricePaise,
			MRPPaise: r.MrpPaise, StartsAt: r.StartsAt.UTC(), EndsAt: utc(r.EndsAt),
		})
	}
	return out, nil
}

// priceRows turns the database rows of one variant into the rows the rules work on.
func priceRows(rows []dbq.ListLivePriceRowsRow) []PriceRow {
	out := make([]PriceRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, PriceRow{ID: r.ID, Kind: r.Kind, Price: r.PricePaise, MRP: r.MrpPaise, Starts: r.StartsAt, Ends: r.EndsAt})
	}
	return out
}

// writePrices checks the price against each variant's history and writes it. The variants are locked.
func (s *Service) writePrices(ctx context.Context, q *dbq.Queries, actor Actor, in SetPriceInput, note string, byID map[string]dbq.LockVariantsRow, productName string) ([]CreatedPrice, error) {
	now := s.now()
	start := now
	if in.StartsAt != nil {
		start = *in.StartsAt
	}
	by := nilIfEmpty(actor.ID)
	var key *string
	if in.RequestKey != "" {
		key = &in.RequestKey
	}
	out := make([]CreatedPrice, 0, len(in.VariantIDs))
	skus := make([]string, 0, len(in.VariantIDs))
	olds := make([]any, 0, len(in.VariantIDs))
	mrps := make([]int64, 0, len(in.VariantIDs))
	for _, id := range in.VariantIDs {
		v := byID[id]
		rows, err := q.ListLivePriceRows(ctx, id)
		if err != nil {
			return nil, err
		}
		history := priceRows(rows)
		plan, rerr := PlanPrice(history, PriceInput{Kind: in.Kind, Price: in.PricePaise, MRP: in.MRPPaise, Start: start, End: in.EndsAt}, now)
		if rerr != nil {
			p := rerr.Problem()
			p.Message = v.Sku + ": " + p.Message
			return nil, p
		}
		if plan.CloseID != "" {
			if err := q.SetPriceEnd(ctx, dbq.SetPriceEndParams{ID: plan.CloseID, EndsAt: &plan.Start}); err != nil {
				return nil, err
			}
		}
		row, err := q.InsertVariantPrice(ctx, dbq.InsertVariantPriceParams{
			VariantID: id, Kind: in.Kind, PricePaise: in.PricePaise, MrpPaise: plan.MRP, StartsAt: plan.Start, EndsAt: in.EndsAt,
			Note: nilIfEmpty(note), CreatedBy: by, RequestKey: key,
		})
		if err != nil {
			return nil, fmt.Errorf("save price: %w", err)
		}
		// The one S5a write to the live columns: the very first regular price, starting now, on a draft.
		if in.Kind == KindRegular && plan.FirstRegular && v.PricePaise == nil && !plan.Start.After(now) {
			if err := q.SetFirstLivePrice(ctx, dbq.SetFirstLivePriceParams{ID: id, PricePaise: &in.PricePaise, MrpPaise: &plan.MRP}); err != nil {
				return nil, err
			}
		}
		skus = append(skus, v.Sku)
		mrps = append(mrps, plan.MRP)
		olds = append(olds, oldPrice(EffectivePrice(history, now)))
		out = append(out, CreatedPrice{
			ID: row.ID, VariantID: id, SKU: v.Sku, Kind: in.Kind, PricePaise: in.PricePaise, MRPPaise: plan.MRP,
			StartsAt: row.StartsAt.UTC(), EndsAt: utc(row.EndsAt),
		})
	}
	err := record(ctx, q, actor, audit.ActionPriceSet, audit.EntityPrice, out[0].ID,
		map[string]any{"name": productName, "skus": skus, "old_prices": olds},
		// A sale takes the MRP of each variant's own regular price, so the MRPs are listed per variant (same order as skus).
		map[string]any{"name": productName, "skus": skus, "kind": in.Kind, "price_paise": in.PricePaise, "mrps": mrps, "starts_at": out[0].StartsAt, "ends_at": out[0].EndsAt, "price_ids": priceIDs(out)})
	return out, err
}

func priceIDs(rows []CreatedPrice) []string {
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	return ids
}

// oldPrice is what the audit row shows for the price that was in force: a number, or null.
func oldPrice(r *PriceRow) any {
	if r == nil {
		return nil
	}
	return r.Price
}

// lockPriceRow reads a price row, locks its variant, then reads the row again, so the checks run on what is
// really there. Locking the variant first is the same order every price write uses.
func lockPriceRow(ctx context.Context, q *dbq.Queries, id string) (dbq.LockPriceRowRow, error) {
	if !auth.IsUUID(id) {
		return dbq.LockPriceRowRow{}, notFound("price")
	}
	first, err := q.LockPriceRow(ctx, id)
	if noRows(err) {
		return dbq.LockPriceRowRow{}, notFound("price")
	}
	if err != nil {
		return dbq.LockPriceRowRow{}, err
	}
	if _, err := q.LockVariants(ctx, []string{first.VariantID}); err != nil {
		return dbq.LockPriceRowRow{}, err
	}
	row, err := q.LockPriceRow(ctx, id)
	if err != nil {
		return dbq.LockPriceRowRow{}, err
	}
	if row.ProductDeletedAt != nil || row.CancelledAt != nil {
		return dbq.LockPriceRowRow{}, notFound("price")
	}
	if row.ProductStatus == publish.Archived {
		return dbq.LockPriceRowRow{}, archivedProblem()
	}
	return row, nil
}

// EndSale ends a sale that is running now.
func (s *Service) EndSale(ctx context.Context, actor Actor, id string) error {
	now := s.now()
	var queued []string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		row, err := lockPriceRow(ctx, q, id)
		if err != nil {
			return err
		}
		if row.Kind != KindSale || row.StartsAt.After(now) || row.EndsAt == nil || !row.EndsAt.After(now) {
			return problem(http.StatusUnprocessableEntity, "NOT_A_CURRENT_SALE", "Only a sale that is running now can be ended.")
		}
		end := now
		if !end.After(row.StartsAt) {
			// Ended the very instant it began: the end must still be after the start.
			end = row.StartsAt.Add(time.Microsecond)
		}
		if err := q.SetPriceEnd(ctx, dbq.SetPriceEndParams{ID: id, EndsAt: &end}); err != nil {
			return err
		}
		slog.InfoContext(ctx, fmt.Sprintf("Sale ended by %s for %s", actor.Name, row.Sku))
		if err := record(ctx, q, actor, audit.ActionPriceSaleEnded, audit.EntityPrice, id,
			map[string]any{"name": row.ProductName, "sku": row.Sku, "ends_at": row.EndsAt}, map[string]any{"name": row.ProductName, "sku": row.Sku, "ends_at": end}); err != nil {
			return err
		}
		return s.liveAfterPrice(ctx, q, actor, row.ProductStatus, row.ProductID, &queued)
	})
	s.dispatch(ctx, queued)
	return err
}

// CancelPrice cancels a price change that has not started. A cancelled regular change opens the earlier
// regular price again.
func (s *Service) CancelPrice(ctx context.Context, actor Actor, id string) error {
	now := s.now()
	return s.inTx(ctx, func(q *dbq.Queries) error {
		row, err := lockPriceRow(ctx, q, id)
		if err != nil {
			return err
		}
		if !row.StartsAt.After(now) {
			return problem(http.StatusUnprocessableEntity, "PRICE_ALREADY_STARTED", "A price that has started stays in the history. Add a new price instead.")
		}
		if row.Kind == KindRegular {
			live, err := q.ListLivePriceRows(ctx, row.VariantID)
			if err != nil {
				return err
			}
			rows, gone := priceRows(live), PriceRow{ID: id, Kind: row.Kind, Starts: row.StartsAt}
			if prev := PreviousRegular(rows, gone); prev != "" {
				if err := q.SetPriceEnd(ctx, dbq.SetPriceEndParams{ID: prev, EndsAt: NextRegularStart(rows, gone)}); err != nil {
					return err
				}
			}
		}
		if err := q.CancelPriceRow(ctx, dbq.CancelPriceRowParams{ID: id, By: nilIfEmpty(actor.ID)}); err != nil {
			return err
		}
		slog.InfoContext(ctx, fmt.Sprintf("Scheduled price cancelled by %s for %s", actor.Name, row.Sku))
		return record(ctx, q, actor, audit.ActionPriceCancelled, audit.EntityPrice, id,
			map[string]any{"name": row.ProductName, "sku": row.Sku, "kind": row.Kind, "price_paise": row.PricePaise, "starts_at": row.StartsAt}, nil)
	})
}

// ListPrices returns one page of a variant's price history, newest start first.
func (s *Service) ListPrices(ctx context.Context, variantID string, page, size int) (PriceHistory, error) {
	if !auth.IsUUID(variantID) {
		return PriceHistory{}, notFound("variant")
	}
	if _, err := s.q.VariantStockNumbers(ctx, variantID); err != nil {
		if noRows(err) {
			return PriceHistory{}, notFound("variant")
		}
		return PriceHistory{}, err
	}
	total, err := s.q.CountVariantPrices(ctx, variantID)
	if err != nil {
		return PriceHistory{}, err
	}
	rows, err := s.q.ListVariantPrices(ctx, dbq.ListVariantPricesParams{
		VariantID: variantID, PageSize: int32(size), PageOffset: int32((page - 1) * size), //nolint:gosec // bounded by the handler
	})
	if err != nil {
		return PriceHistory{}, fmt.Errorf("list prices: %w", err)
	}
	out := PriceHistory{Items: make([]PriceHistoryItem, 0, len(rows)), Total: total}
	for _, r := range rows {
		out.Items = append(out.Items, PriceHistoryItem{
			ID: r.ID, Kind: r.Kind, PricePaise: r.PricePaise, MRPPaise: r.MrpPaise, StartsAt: r.StartsAt.UTC(), EndsAt: utc(r.EndsAt),
			Status: r.Status, Note: deref(r.Note), CreatedByName: r.CreatedByName, CreatedAt: r.CreatedAt.UTC(), CancelledAt: utc(r.CancelledAt),
		})
	}
	return out, nil
}

// liveAfterPrice switches the live price of an active product at once when a price change already applies, and
// remembers the store call it queued. A draft keeps its prices until it is published.
func (s *Service) liveAfterPrice(ctx context.Context, q *dbq.Queries, actor Actor, status, productID string, queued *[]string) error {
	if status != publish.Active {
		return nil
	}
	oid, err := s.applyLivePrices(ctx, q, actor, productID, s.now(), false)
	if err != nil {
		return err
	}
	if oid != "" {
		*queued = append(*queued, oid)
	}
	return nil
}
