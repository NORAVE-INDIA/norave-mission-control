package catalog

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Why the live price changed, written in the audit row.
const (
	whyScheduled = "scheduled"
	whySaleEnded = "sale_ended"
)

// SystemActor is who the audit log names for changes made by the tick job.
var SystemActor = Actor{Name: "System"}

// applyLivePrices makes the live price columns of an active product match the price in force at the moment.
// It is the one function both the request path (a price starting now) and the tick job use, so they can never
// disagree. It returns the outbox row it queued, or "" when nothing changed. dedupe makes a rerun queue
// nothing twice (the tick uses it).
func (s *Service) applyLivePrices(ctx context.Context, q *dbq.Queries, actor Actor, productID string, at time.Time, dedupe bool) (string, error) {
	vars, err := q.LockProductVariantsForSwitch(ctx, productID)
	if err != nil {
		return "", err
	}
	var skus []string
	var olds, news []int64
	why := whyScheduled
	for _, v := range vars {
		ep, err := q.EffectivePriceAt(ctx, dbq.EffectivePriceAtParams{VariantID: v.ID, At: at})
		if noRows(err) {
			slog.WarnContext(ctx, "No price in force for SKU", "sku", v.Sku)
			continue
		}
		if err != nil {
			return "", err
		}
		if v.PricePaise != nil && v.MrpPaise != nil && *v.PricePaise == ep.PricePaise && *v.MrpPaise == ep.MrpPaise {
			continue
		}
		if err := q.SetLivePrice(ctx, dbq.SetLivePriceParams{ID: v.ID, PricePaise: &ep.PricePaise, MrpPaise: &ep.MrpPaise}); err != nil {
			return "", err
		}
		old := int64(0)
		if v.PricePaise != nil {
			old = *v.PricePaise
			ended, err := q.SaleJustEnded(ctx, dbq.SaleJustEndedParams{VariantID: v.ID, OldPricePaise: old, At: at})
			if err != nil {
				return "", err
			}
			if ended {
				why = whySaleEnded
			}
		}
		skus, olds, news = append(skus, v.Sku), append(olds, old), append(news, ep.PricePaise)
	}
	if len(skus) == 0 {
		return "", nil
	}
	ev := outbox.Event{Name: outbox.PriceChanged, Entity: outbox.EntityProduct, EntityID: productID, Tags: outbox.PriceTags(productID), ActorID: actor.ID}
	if dedupe {
		boundary, err := q.LastPriceBoundary(ctx, dbq.LastPriceBoundaryParams{ProductID: productID, At: at})
		if err != nil {
			return "", err
		}
		ev.DedupeKey = fmt.Sprintf("price:%s:%d", productID, boundary)
	}
	oid, err := outbox.Enqueue(ctx, q, ev)
	if err != nil {
		return "", err
	}
	np, err := q.ProductNameSlug(ctx, productID)
	if err != nil {
		return "", err
	}
	err = record(ctx, q, actor, audit.ActionPriceApplied, audit.EntityProduct, productID,
		map[string]any{"name": np.Name, "skus": skus, "old_prices": olds},
		map[string]any{"name": np.Name, "skus": skus, "new_prices": news, "why": why})
	return oid, err
}

// SwitchPrices is the tick job: it finds live products whose price in force differs from the live columns,
// switches each in its own transaction and sends the store calls. A product that fails does not stop the
// others. It returns how many products it switched.
func (s *Service) SwitchPrices(ctx context.Context) (int, error) {
	ids, err := s.q.ListSwitchProducts(ctx, s.now())
	if err != nil {
		return 0, fmt.Errorf("find price switches: %w", err)
	}
	switched, failed := 0, 0
	for _, id := range ids {
		var queued string
		err := s.inTx(ctx, func(q *dbq.Queries) error {
			var err error
			queued, err = s.applyLivePrices(ctx, q, SystemActor, id, s.now(), true)
			return err
		})
		if err != nil {
			failed++
			slog.ErrorContext(ctx, "Price switch failed for a product", "product_id", id, "error", err)
			continue
		}
		switched++
		if queued != "" {
			s.dispatch(ctx, []string{queued})
		}
	}
	slog.InfoContext(ctx, "Price switch finished", "products_switched", switched, "products_failed", failed)
	if failed > 0 {
		return switched, fmt.Errorf("%d products could not be switched", failed)
	}
	return switched, nil
}
