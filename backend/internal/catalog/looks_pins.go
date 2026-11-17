package catalog

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// cleanPins checks the shape of the pins: at most 8, each product once, positions on the photo (0 to 1), and
// rounds them to the 4 decimals the database keeps.
func cleanPins(in []PinInput) ([]PinInput, error) {
	if len(in) > MaxLookPins {
		return nil, unprocessable("TOO_MANY_PINS", "pins", fmt.Sprintf("A look can tag at most %d products.", MaxLookPins))
	}
	out := make([]PinInput, 0, len(in))
	seen := []string{}
	for _, p := range in {
		id := strings.ToLower(p.ProductID)
		switch {
		case !auth.IsUUID(id) || slices.Contains(seen, id):
			return nil, fieldProblem("pins", "Tag each product once, by its product id.")
		case math.IsNaN(p.X) || math.IsNaN(p.Y) || p.X < 0 || p.X > 1 || p.Y < 0 || p.Y > 1:
			return nil, fieldProblem("pins", "Keep every pin on the photo.")
		}
		seen = append(seen, id)
		out = append(out, PinInput{ProductID: id, X: math.Round(p.X*10000) / 10000, Y: math.Round(p.Y*10000) / 10000})
	}
	return out, nil
}

// SetLookPins replaces the products tagged in a look, in pin order.
func (s *Service) SetLookPins(ctx context.Context, actor Actor, id string, in []PinInput) (LookItem, error) {
	pins, err := cleanPins(in)
	if err != nil {
		return LookItem{}, err
	}
	var oid string
	err = s.inTx(ctx, func(q *dbq.Queries) error {
		if err := q.LockLooks(ctx); err != nil {
			return err
		}
		cur, err := lockLook(ctx, q, id)
		if err != nil {
			return err
		}
		if len(pins) == 0 && cur.Visible {
			return unprocessable("LOOK_NEEDS_PIECE", "pins", "Hide this look before taking off its last product.")
		}
		want := make([]string, 0, len(pins))
		for _, p := range pins {
			want = append(want, p.ProductID)
		}
		if len(want) > 0 {
			found, err := q.ListProductsForLooks(ctx, want)
			if err != nil {
				return err
			}
			if len(found) != len(want) {
				return unprocessable("PIECE_NOT_FOUND", "pins", "A tagged product is not in the catalog any more.")
			}
		}
		before, err := lookProducts(ctx, q, id)
		if err != nil {
			return err
		}
		if err := q.DeleteLookPieces(ctx, id); err != nil {
			return err
		}
		for i, p := range pins {
			if err := q.InsertLookPiece(ctx, dbq.InsertLookPieceParams{LookID: id, ProductID: p.ProductID, X: p.X, Y: p.Y, Position: int32(i)}); err != nil { //nolint:gosec // at most 8
				return fmt.Errorf("save pin: %w", err)
			}
		}
		after, err := lookProducts(ctx, q, id)
		if err != nil {
			return err
		}
		if cur.Visible {
			for k, v := range before {
				after[k] = v // a product taken off the look must clear its page too
			}
			if oid, err = enqueueLooks(ctx, q, actor, after); err != nil {
				return err
			}
		}
		return record(ctx, q, actor, audit.ActionLookPins, audit.EntityLook, id,
			map[string]any{"title": cur.Title, "products": len(before)}, map[string]any{"title": cur.Title, "products": len(pins), "pins": pins})
	})
	if err != nil {
		return LookItem{}, err
	}
	s.dispatch(ctx, ids(oid))
	slog.InfoContext(ctx, fmt.Sprintf("Look pins saved by %s: %d products", actor.Name, len(pins)))
	return s.Look(ctx, id)
}
