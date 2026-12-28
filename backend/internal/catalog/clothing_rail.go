package catalog

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// The clothing rail (S6g): a second trending rail with its own products. Each piece hangs as a see-through
// cut-out from a leather shoulder hanger (clothes) or a leather strap (anything else); without a front cut-out it
// hangs as its normal photo in a leather frame, so any product can go on it. A toggle picks which rail the home
// page shows. Everything here is live at once and tells the store in the same transaction.

var railStyles = map[string]bool{"hanging": true, "clothing": true}

var hangs = map[string]bool{"hanger": true, "strap": true, "photo": true}

// MinRailPictureSide is the shortest side a cut-out may have and still look sharp on the rail.
const MinRailPictureSide = 400

// RailPicture is one cut-out as the Trending page shows it.
type RailPicture struct {
	AssetID  string  `json:"asset_id"`
	ThumbURL *string `json:"thumb_url"`
}

// RailPictures are a piece's cut-outs and what it hangs from. Back and side are optional and need a front.
type RailPictures struct {
	Hang  string       `json:"hang"`
	Front *RailPicture `json:"front"`
	Back  *RailPicture `json:"back"`
	Side  *RailPicture `json:"side"`
}

// ClothingItem is one product on the clothing rail as the Trending page shows it.
type ClothingItem struct {
	ProductID   string       `json:"product_id"`
	Name        string       `json:"name"`
	Slug        string       `json:"slug"`
	Status      string       `json:"status"`
	ImageURL    *string      `json:"image_url"`
	OnStore     bool         `json:"on_store"`
	AddedByName string       `json:"added_by_name"`
	AddedAt     time.Time    `json:"added_at"`
	Pictures    RailPictures `json:"pictures"`
	// Model is the piece's 3D model, which the store shows instead of the cut-outs. Nil when it has none.
	Model *RailModel `json:"model"`
	// Show is what the store shows: "pictures" or "model".
	Show string `json:"show"`
}

// RailPicturesInput is what the Trending page saves for one piece. An empty id takes the picture away.
type RailPicturesInput struct {
	Hang  string `json:"hang" validate:"max=20"`
	Front string `json:"front" validate:"max=40"`
	Back  string `json:"back" validate:"max=40"`
	Side  string `json:"side" validate:"max=40"`
}

func (s *Service) picture(id *string, variants []byte) *RailPicture {
	if id == nil {
		return nil
	}
	return &RailPicture{AssetID: *id, ThumbURL: s.imageURLPtr(variants, 320)}
}

func (s *Service) clothingItems(ctx context.Context) ([]ClothingItem, error) {
	rows, err := s.q.ListClothingRail(ctx)
	if err != nil {
		return nil, fmt.Errorf("list clothing rail: %w", err)
	}
	out := make([]ClothingItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, ClothingItem{
			ProductID: r.ProductID, Name: r.Name, Slug: r.Slug, Status: r.Status, ImageURL: s.imageURLPtr(r.ImageVariants, 320), OnStore: r.OnStore,
			AddedByName: r.AddedByName, AddedAt: r.AddedAt.UTC(),
			Pictures: RailPictures{Hang: r.Hang, Front: s.picture(r.FrontAssetID, r.FrontVariants), Back: s.picture(r.BackAssetID, r.BackVariants), Side: s.picture(r.SideAssetID, r.SideVariants)},
			Model:    s.railModel(r.ModelKey, r.ModelName, r.ModelCredit),
			Show:     r.Show,
		})
	}
	return out, nil
}

// SetRailStyle switches the home page between the hanging rail and the clothing rail.
func (s *Service) SetRailStyle(ctx context.Context, actor Actor, style string) (TrendingRail, error) {
	if !railStyles[style] {
		return TrendingRail{}, fieldProblem("style", "Choose the hanging rail or the clothing rail.")
	}
	var oid string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		before, err := q.GetTrendingRail(ctx, SideMen)
		if err != nil || before.Style == style {
			return err
		}
		if err := q.SetRailStyle(ctx, dbq.SetRailStyleParams{Style: style, UpdatedByName: &actor.Name}); err != nil {
			return err
		}
		if oid, err = enqueueTrending(ctx, q, actor); err != nil {
			return err
		}
		return record(ctx, q, actor, audit.ActionTrendingRailSaved, audit.EntityTrending, "rail",
			map[string]any{"name": "Trending rail", "enabled": before.Enabled, "style": before.Style},
			map[string]any{"name": "Trending rail", "enabled": before.Enabled, "style": style})
	})
	if err != nil {
		return TrendingRail{}, err
	}
	if oid != "" {
		slog.InfoContext(ctx, fmt.Sprintf("Home page switched to the %s rail by %s", style, actor.Name))
		s.dispatch(ctx, []string{oid})
	}
	t, err := s.Trending(ctx, SideMen)
	return t.Rail, err
}

// AddToClothingRail hangs products at the end of the clothing rail, in the order given. Products already on it
// are skipped. All or none: a full rail refuses the whole request.
func (s *Service) AddToClothingRail(ctx context.Context, actor Actor, productIDs []string) error {
	if len(productIDs) == 0 || len(productIDs) > MaxTrending {
		return fieldProblem("ids", fmt.Sprintf("Choose 1 to %d products.", MaxTrending))
	}
	var oid string
	var names []string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		if err := q.LockClothingRail(ctx); err != nil {
			return err
		}
		ids, err := q.ClothingRailIDs(ctx)
		if err != nil {
			return err
		}
		var by *string
		if auth.IsUUID(actor.ID) {
			by = &actor.ID
		}
		for _, id := range productIDs {
			id = strings.ToLower(id)
			if contains(ids, id) {
				continue
			}
			p, err := lockProduct(ctx, q, id)
			if err != nil {
				return err
			}
			if err := starSide(SideMen, p); err != nil {
				return err
			}
			if len(ids) >= MaxTrending {
				return problem(http.StatusConflict, "CLOTHING_RAIL_FULL", fmt.Sprintf("The clothing rail holds %d. Take one off to add another.", MaxTrending))
			}
			if err := q.InsertClothingRail(ctx, dbq.InsertClothingRailParams{ProductID: id, Position: int32(len(ids)), AddedBy: by, AddedByName: actor.Name}); err != nil { //nolint:gosec // at most 12
				return err
			}
			ids = append(ids, id)
			names = append(names, p.Name)
			if err := record(ctx, q, actor, audit.ActionClothingRailAdded, audit.EntityProduct, id, nil, map[string]any{"name": p.Name, "position": len(ids)}); err != nil {
				return err
			}
		}
		if len(names) == 0 {
			return nil
		}
		oid, err = enqueueTrending(ctx, q, actor)
		return err
	})
	if err != nil {
		return err
	}
	if oid != "" {
		slog.InfoContext(ctx, fmt.Sprintf("%s hung on the clothing rail by %s", strings.Join(names, ", "), actor.Name))
		s.dispatch(ctx, []string{oid})
	}
	return nil
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// RemoveFromClothingRail takes a product off the clothing rail and closes the gap. Its cut-outs are freed for the
// media library. Removing a product that is not on it changes nothing.
func (s *Service) RemoveFromClothingRail(ctx context.Context, actor Actor, productID string) error {
	if !auth.IsUUID(productID) {
		return notFound("product")
	}
	var oid, name, modelKey string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		if err := q.LockClothingRail(ctx); err != nil {
			return err
		}
		gone, err := q.DeleteClothingRail(ctx, productID)
		if noRows(err) {
			return nil
		}
		if err != nil {
			return err
		}
		np, err := q.ProductNameSlug(ctx, productID)
		if err != nil {
			return err
		}
		name = np.Name
		modelKey = deref(gone.ModelKey)
		for side, id := range map[string]*string{"front": gone.FrontAssetID, "back": gone.BackAssetID, "side": gone.SideAssetID} {
			if id != nil {
				if err := media.Unuse(ctx, q, railUsage(productID, *id, side, name)); err != nil {
					return err
				}
			}
		}
		ids, err := q.ClothingRailIDs(ctx)
		if err != nil {
			return err
		}
		if err := setClothingOrder(ctx, q, ids); err != nil {
			return err
		}
		if oid, err = enqueueTrending(ctx, q, actor); err != nil {
			return err
		}
		return record(ctx, q, actor, audit.ActionClothingRailRemoved, audit.EntityProduct, productID, map[string]any{"name": name}, nil)
	})
	if err != nil {
		return err
	}
	if oid != "" {
		if modelKey != "" && s.models != nil {
			s.models.DropModel(ctx, modelKey)
		}
		slog.InfoContext(ctx, fmt.Sprintf("%s taken off the clothing rail by %s", name, actor.Name))
		s.dispatch(ctx, []string{oid})
	}
	return nil
}

func setClothingOrder(ctx context.Context, q *dbq.Queries, ids []string) error {
	for i, id := range ids {
		if err := q.SetClothingRailPosition(ctx, dbq.SetClothingRailPositionParams{ProductID: id, Position: int32(i)}); err != nil { //nolint:gosec // at most 12
			return err
		}
	}
	return nil
}

// ReorderClothingRail puts the clothing rail in the given order. The list must hold exactly the products on it.
func (s *Service) ReorderClothingRail(ctx context.Context, actor Actor, ids []string) error {
	var oid string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		if err := q.LockClothingRail(ctx); err != nil {
			return err
		}
		current, err := q.ClothingRailIDs(ctx)
		if err != nil {
			return err
		}
		if !sameSet(current, ids) {
			return problem(http.StatusConflict, "STALE_ORDER", "The list changed. Reload and try again.")
		}
		if err := setClothingOrder(ctx, q, ids); err != nil {
			return err
		}
		if oid, err = enqueueTrending(ctx, q, actor); err != nil {
			return err
		}
		return record(ctx, q, actor, audit.ActionClothingRailReordered, audit.EntityTrending, "clothing",
			map[string]any{"name": "Clothing rail", "order": current}, map[string]any{"name": "Clothing rail", "order": ids})
	})
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, "Clothing rail reordered by "+actor.Name)
	s.dispatch(ctx, []string{oid})
	return nil
}
