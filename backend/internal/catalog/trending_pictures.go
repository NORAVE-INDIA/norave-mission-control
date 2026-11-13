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

// The clothing rail (S6g): a second style for the trending rail. Each starred product hangs as a see-through
// cut-out, from a shoulder hanger (clothes) or a leather strap (hats, belts, boots, wallets, anything else). A
// product without a front cut-out hangs as its normal photo in a leather frame, so any product can go on it.

// railStyles are the rails the home page can show.
var railStyles = map[string]bool{"hanging": true, "clothing": true}

// hangs are what a piece hangs from on the clothing rail.
var hangs = map[string]bool{"hanger": true, "strap": true}

// MinRailPictureSide is the shortest side a cut-out may have and still look sharp on the rail.
const MinRailPictureSide = 400

// RailPicture is one cut-out as the Trending page shows it.
type RailPicture struct {
	AssetID  string  `json:"asset_id"`
	ThumbURL *string `json:"thumb_url"`
}

// RailPictures are a product's cut-outs. Back and side are optional and need a front.
type RailPictures struct {
	Hang  string       `json:"hang"`
	Front *RailPicture `json:"front"`
	Back  *RailPicture `json:"back"`
	Side  *RailPicture `json:"side"`
}

// RailPicturesInput is what the Trending page saves for one product. An empty id takes the picture away.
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

func (s *Service) picturesOf(r dbq.ListTrendingRow) RailPictures {
	return RailPictures{Hang: r.Hang, Front: s.picture(r.FrontAssetID, r.FrontVariants), Back: s.picture(r.BackAssetID, r.BackVariants), Side: s.picture(r.SideAssetID, r.SideVariants)}
}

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
		bad["hang"] = "Choose a hanger or a leather strap."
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

// SetRailPictures saves the cut-outs a starred product hangs with on the clothing rail. It is live at once.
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
		starred, err := q.IsTrending(ctx, productID)
		if err != nil {
			return err
		}
		if !starred {
			return problem(http.StatusConflict, "NOT_TRENDING", "Star the product first, then give it its rail pictures.")
		}
		before, err := q.GetRailPictures(ctx, productID)
		if err != nil && !noRows(err) {
			return err
		}
		if noRows(err) {
			before = dbq.GetRailPicturesRow{Hang: "strap"}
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
		if err := q.UpsertRailPictures(ctx, dbq.UpsertRailPicturesParams{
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
	t, err := s.Trending(ctx)
	if err != nil {
		return RailPictures{}, err
	}
	for _, it := range t.Items {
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
