package catalog

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// The clothing rail's cut-outs (S6g): a see-through front, and optionally a back and a side, for each piece.

// railSides names the three cut-outs in the order they are checked and recorded.
var railSides = []string{"front", "back", "side"}

func (in RailPicturesInput) ids() map[string]string {
	return map[string]string{"front": in.Front, "back": in.Back, "side": in.Side}
}

// cleanRailPictures checks the shape of the request.
func cleanRailPictures(in RailPicturesInput) (RailPicturesInput, error) {
	in.Hang = strings.TrimSpace(in.Hang)
	if in.Hang == "" {
		in.Hang = "strap"
	}
	bad := map[string]string{}
	if !hangs[in.Hang] {
		bad["hang"] = "Choose a hanger, a leather strap or the hanger in the photo."
	}
	ids := in.ids()
	for _, side := range railSides {
		id := strings.ToLower(strings.TrimSpace(ids[side]))
		if id != "" && !auth.IsUUID(id) {
			bad[side] = "Choose a picture from the media library."
		}
		ids[side] = id
	}
	in.Front, in.Back, in.Side = ids["front"], ids["back"], ids["side"]
	if in.Front == "" && (in.Back != "" || in.Side != "") {
		bad["front"] = "Add the front picture first."
	}
	if len(bad) > 0 {
		return RailPicturesInput{}, fieldsProblem(bad)
	}
	return in, nil
}

// checkRailAssets refuses a picture that cannot hang on the rail, with a sentence that says why.
func checkRailAssets(ctx context.Context, q *dbq.Queries, in RailPicturesInput) error {
	var ids []string
	for _, id := range []string{in.Front, in.Back, in.Side} {
		if id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := q.ListImageAssets(ctx, ids)
	if err != nil {
		return fmt.Errorf("read rail pictures: %w", err)
	}
	byID := map[string]dbq.ListImageAssetsRow{}
	for _, r := range rows {
		byID[r.ID] = r
	}
	for _, side := range railSides {
		id := in.ids()[side]
		if id == "" {
			continue
		}
		r, ok := byID[id]
		switch {
		case !ok || r.Status != "ready" || r.DeletedAt != nil:
			return unprocessable("RAIL_PICTURE_NOT_FOUND", side, "This picture is not in the media library.")
		case r.ContentType == nil || *r.ContentType != "image/png", r.HasAlpha == nil, !*r.HasAlpha:
			return unprocessable("RAIL_PICTURE_NOT_CUT_OUT", side, "The rail needs a cut-out with a see-through background, so the piece hangs on its own.")
		case r.Width == nil || r.Height == nil || min(*r.Width, *r.Height) < MinRailPictureSide:
			return unprocessable("RAIL_PICTURE_TOO_SMALL", side, "This picture is too small to look sharp on the rail. Use a larger cut-out.")
		}
	}
	return nil
}

// SetRailPictures saves the cut-outs a piece on the clothing rail hangs with, and what it hangs from. Live at once.
func (s *Service) SetRailPictures(ctx context.Context, actor Actor, productID string, in RailPicturesInput) (RailPictures, error) {
	in, err := cleanRailPictures(in)
	if err != nil {
		return RailPictures{}, err
	}
	var oid, name string
	err = s.inTx(ctx, func(q *dbq.Queries) error {
		p, err := lockProduct(ctx, q, productID)
		if err != nil {
			return err
		}
		name = p.Name
		before, err := q.GetClothingRailPictures(ctx, productID)
		if noRows(err) {
			return problem(http.StatusConflict, "NOT_ON_CLOTHING_RAIL", "Add the product to the clothing rail first, then give it its pictures.")
		}
		if err != nil {
			return err
		}
		old := map[string]string{"front": deref(before.FrontAssetID), "back": deref(before.BackAssetID), "side": deref(before.SideAssetID)}
		next := in.ids()
		if before.Hang == in.Hang && old["front"] == next["front"] && old["back"] == next["back"] && old["side"] == next["side"] {
			return nil
		}
		if err := checkRailAssets(ctx, q, in); err != nil {
			return err
		}
		for _, side := range railSides {
			if old[side] == next[side] {
				continue
			}
			if old[side] != "" {
				if err := media.Unuse(ctx, q, railUsage(productID, old[side], side, name)); err != nil {
					return err
				}
			}
			if next[side] != "" {
				if err := media.Use(ctx, q, railUsage(productID, next[side], side, name)); err != nil {
					return media.UsageProblem(err)
				}
			}
		}
		if err := q.UpdateClothingRailPictures(ctx, dbq.UpdateClothingRailPicturesParams{
			ProductID: productID, Hang: in.Hang, FrontAssetID: optional(in.Front), BackAssetID: optional(in.Back), SideAssetID: optional(in.Side), UpdatedByName: actor.Name,
		}); err != nil {
			return err
		}
		if oid, err = enqueueTrending(ctx, q, actor); err != nil {
			return err
		}
		return record(ctx, q, actor, audit.ActionTrendingPicturesSaved, audit.EntityProduct, productID,
			map[string]any{"name": name, "hang": before.Hang, "front": old["front"] != "", "back": old["back"] != "", "side": old["side"] != ""},
			map[string]any{"name": name, "hang": in.Hang, "front": in.Front != "", "back": in.Back != "", "side": in.Side != ""})
	})
	if err != nil {
		return RailPictures{}, err
	}
	if oid != "" {
		slog.InfoContext(ctx, fmt.Sprintf("Clothing rail pictures of %s saved by %s", name, actor.Name))
		s.dispatch(ctx, []string{oid})
	}
	t, err := s.Trending(ctx, SideMen)
	if err != nil {
		return RailPictures{}, err
	}
	for _, it := range t.Clothing {
		if it.ProductID == productID {
			return it.Pictures, nil
		}
	}
	return RailPictures{Hang: in.Hang}, nil
}

func railUsage(productID, assetID, side, name string) media.Usage {
	return media.Usage{AssetID: assetID, Entity: audit.EntityProduct, EntityID: productID, Field: "rail_" + side,
		Label: "Product: " + name + ", clothing rail " + side}
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
