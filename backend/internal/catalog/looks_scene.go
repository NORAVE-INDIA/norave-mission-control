package catalog

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Scenes (WOMENS-STORE-PLAN.md H4): a look whose photo is a whole place, not a cut-out, with a line under its title and
// up to four closer photos of it, each about one piece.
const (
	LookCutOut = "cut_out"
	LookScene  = "scene"

	MaxLookShots = 4
	MaxLookLine  = 160

	minSceneSide = 900 // pixels, the short side of the main photo
	minShotSide  = 560 // a closer photo is shown small
	minScene     = 0.6 // width over height
	maxScene     = 1.8
)

// LookShot is one closer photo of a scene.
type LookShot struct {
	AssetID     string  `json:"asset_id"`
	ProductID   *string `json:"product_id"`
	ProductName string  `json:"product_name"`
	ImageURL    *string `json:"image_url"`
	AltText     string  `json:"alt_text"`
	FocusX      int     `json:"focus_x"`
	FocusY      int     `json:"focus_y"`
}

// ShotInput is one closer photo as the editor saves it, in order.
type ShotInput struct {
	AssetID   string  `json:"asset_id"`
	ProductID *string `json:"product_id"`
	FocusX    int     `json:"focus_x"`
	FocusY    int     `json:"focus_y"`
}

// scenePhotoProblem says why a photo cannot be a scene or a closer photo, or nil when it can.
func scenePhotoProblem(field string, a dbq.ListImageAssetsRow, minSide int) *httpapi.Problem {
	if a.ContentType == nil || !strings.HasPrefix(*a.ContentType, "image/") || a.Width == nil || a.Height == nil || *a.Height == 0 {
		return unprocessable("LOOK_PHOTO_NOT_IMAGE", field, "A look needs a photo.")
	}
	w, h := int(*a.Width), int(*a.Height)
	if min(w, h) < minSide {
		return unprocessable("LOOK_PHOTO_SMALL", field, "This photo is too small and would look soft on large screens.")
	}
	if ratio := float64(w) / float64(h); ratio < minScene || ratio > maxScene {
		return unprocessable("LOOK_PHOTO_SHAPE", field, "This photo is too narrow a strip. Use a tall, square or wide photo.")
	}
	return nil
}

// sceneSide keeps a scene in the women's Lookbook: the men's runway and the clothing rail take cut-outs only.
func sceneSide(kind, side string) error {
	if kind == LookScene && side != SideWomen {
		return fieldProblem("side", "A whole scene belongs to the women's Lookbook. The men's takes cut-outs.")
	}
	return nil
}

func focusOK(n int) bool { return n >= 0 && n <= 100 }

// cleanShots checks the closer photos: at most 4, each photo once, its middle on the photo.
func cleanShots(in []ShotInput) ([]ShotInput, error) {
	if len(in) > MaxLookShots {
		return nil, unprocessable("TOO_MANY_SHOTS", "shots", fmt.Sprintf("A look can have at most %d closer photos.", MaxLookShots))
	}
	out := make([]ShotInput, 0, len(in))
	seen := []string{}
	for _, s := range in {
		s.AssetID = strings.ToLower(s.AssetID)
		if !auth.IsUUID(s.AssetID) || slices.Contains(seen, s.AssetID) {
			return nil, fieldProblem("shots", "Choose each closer photo once, from the media library.")
		}
		if s.ProductID != nil {
			id := strings.ToLower(*s.ProductID)
			if !auth.IsUUID(id) {
				return nil, fieldProblem("shots", "Choose the piece a closer photo shows from the list.")
			}
			s.ProductID = &id
		}
		if !focusOK(s.FocusX) || !focusOK(s.FocusY) {
			return nil, fieldProblem("shots", "Keep the middle of every photo on the photo.")
		}
		seen = append(seen, s.AssetID)
		out = append(out, s)
	}
	return out, nil
}

// lookMisfits refuses a side that some of the look's pieces are not made for, and names them.
func lookMisfits(ctx context.Context, q *dbq.Queries, lookID, side string) error {
	if side == SideBoth {
		return nil
	}
	names, err := q.LookMisfits(ctx, dbq.LookMisfitsParams{LookID: lookID, Side: side})
	if err != nil {
		return fmt.Errorf("read the look's pieces: %w", err)
	}
	if len(names) > 0 {
		return wrongSide("side", side, names)
	}
	return nil
}

func wrongSide(field, side string, names []string) error {
	return unprocessable("WRONG_SIDE", field, fmt.Sprintf("Not made for %s: %s. Change who it is made for on its page first, or take it off this look.", madeForName(side), strings.Join(names, ", ")))
}

// lookPieces reads the products by id and refuses one that is gone or not made for the look's side.
func lookPieces(ctx context.Context, q *dbq.Queries, field, side string, want []string) error {
	if len(want) == 0 {
		return nil
	}
	found, err := q.ListProductsForLooks(ctx, want)
	if err != nil {
		return err
	}
	if len(found) != len(want) {
		return unprocessable("PIECE_NOT_FOUND", field, "A tagged product is not in the catalog any more.")
	}
	var bad []string
	for _, p := range found {
		if !FitsSide(p.MadeFor, side) {
			bad = append(bad, p.Name)
		}
	}
	if len(bad) > 0 {
		return wrongSide(field, side, bad)
	}
	return nil
}

func lookUsageShot(lookID, assetID, title string, i int) media.Usage {
	u := lookUsagePhoto(lookID, assetID, title)
	u.Field = fmt.Sprintf("look_shot_%d", i+1)
	return u
}

// SetLookShots replaces the closer photos of a scene.
func (s *Service) SetLookShots(ctx context.Context, actor Actor, id string, in []ShotInput) (LookItem, error) {
	shots, err := cleanShots(in)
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
		if cur.Kind != LookScene && len(shots) > 0 {
			return unprocessable("LOOK_NOT_A_SCENE", "shots", "Closer photos go with a whole scene. This look is a model cut out for the runway.")
		}
		before, err := q.ListLookShots(ctx, id)
		if err != nil {
			return err
		}
		var assets, pieces []string
		for _, sh := range shots {
			assets = append(assets, sh.AssetID)
			if sh.ProductID != nil && !slices.Contains(pieces, *sh.ProductID) {
				pieces = append(pieces, *sh.ProductID)
			}
		}
		rows, err := q.ListImageAssets(ctx, assets)
		if err != nil {
			return err
		}
		for _, a := range assets {
			i := slices.IndexFunc(rows, func(r dbq.ListImageAssetsRow) bool { return r.ID == a })
			if i < 0 || rows[i].Status != "ready" || rows[i].DeletedAt != nil {
				return unprocessable("LOOK_PHOTO_MISSING", "shots", "One of these photos is not in the media library any more.")
			}
			if p := scenePhotoProblem("shots", rows[i], minShotSide); p != nil {
				return p
			}
		}
		if err := lookPieces(ctx, q, "shots", cur.Side, pieces); err != nil {
			return err
		}
		for i, b := range before {
			if err := media.Unuse(ctx, q, lookUsageShot(id, b.AssetID, cur.Title, i)); err != nil {
				return err
			}
		}
		if err := q.DeleteLookShots(ctx, id); err != nil {
			return err
		}
		for i, sh := range shots {
			if err := q.InsertLookShot(ctx, dbq.InsertLookShotParams{LookID: id, Position: int32(i), AssetID: sh.AssetID, ProductID: sh.ProductID, FocusX: int32(sh.FocusX), FocusY: int32(sh.FocusY)}); err != nil { //nolint:gosec // at most 4, and 0 to 100
				return fmt.Errorf("save closer photo: %w", err)
			}
			if err := media.Use(ctx, q, lookUsageShot(id, sh.AssetID, cur.Title, i)); err != nil {
				return mediaProblem(err, sh.AssetID)
			}
		}
		if cur.Visible {
			products, err := lookProducts(ctx, q, id)
			if err != nil {
				return err
			}
			if oid, err = enqueueLooks(ctx, q, actor, products); err != nil {
				return err
			}
		}
		return record(ctx, q, actor, audit.ActionLookShots, audit.EntityLook, id,
			map[string]any{"title": cur.Title, "photos": len(before)}, map[string]any{"title": cur.Title, "photos": len(shots), "shots": shots})
	})
	if err != nil {
		return LookItem{}, err
	}
	s.dispatch(ctx, ids(oid))
	slog.InfoContext(ctx, fmt.Sprintf("Closer photos of a look saved by %s: %d", actor.Name, len(shots)))
	return s.Look(ctx, id)
}
