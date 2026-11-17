package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media/process"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/publish"
)

// The runway lookbook of a product (S6a): a switch and up to 12 looks, each a see-through PNG of the model
// wearing the product plus the pieces worn in it. Looks travel with the product like its photographs: a draft
// keeps them in its columns, a live product keeps unpublished ones in its working copy until someone publishes.

// Limits of a lookbook.
const (
	MinLooks      = 2                     // a runway needs more than one look
	MaxLooks      = 12                    // the carousel's limit
	MaxLookPieces = 6                     // pieces shown beside one look
	MinLookHeight = process.LookMinHeight // pixels: a full body look must be tall enough
)

// LookInput is one look as the editor sends it and as the working copy and a snapshot store it.
type LookInput struct {
	AssetID         string   `json:"asset_id"`
	PieceProductIDs []string `json:"piece_product_ids"`
}

// LookbookInput is the body of PUT /products/{id}/lookbook.
type LookbookInput struct {
	Enabled bool        `json:"enabled"`
	Looks   []LookInput `json:"looks"`
}

// looks reads the looks of a working copy.
func (wc workCopy) looks() ([]LookInput, bool) {
	raw, ok := wc[keyLooks]
	if !ok {
		return nil, false
	}
	var out []LookInput
	if json.Unmarshal(raw, &out) != nil {
		return nil, false
	}
	return out, true
}

// cleanLooks checks the shape of the input: ids in lower case, no repeats, within the limits.
func cleanLooks(in []LookInput) ([]LookInput, error) {
	if len(in) > MaxLooks {
		return nil, unprocessable("TOO_MANY_LOOKS", "looks", fmt.Sprintf("A lookbook can have at most %d looks.", MaxLooks))
	}
	out := make([]LookInput, 0, len(in))
	seen := map[string]bool{}
	for _, l := range in {
		id := strings.ToLower(l.AssetID)
		if !auth.IsUUID(id) || seen[id] {
			return nil, fieldProblem("looks", "Send each look once, by the id of its picture.")
		}
		seen[id] = true
		if len(l.PieceProductIDs) > MaxLookPieces {
			return nil, unprocessable("TOO_MANY_PIECES", "looks", fmt.Sprintf("A look can show at most %d pieces.", MaxLookPieces))
		}
		pieces := make([]string, 0, len(l.PieceProductIDs))
		for _, p := range l.PieceProductIDs {
			p = strings.ToLower(p)
			if !auth.IsUUID(p) || slices.Contains(pieces, p) {
				return nil, fieldProblem("looks", "Send each piece once, by its product id.")
			}
			pieces = append(pieces, p)
		}
		out = append(out, LookInput{AssetID: id, PieceProductIDs: pieces})
	}
	return out, nil
}

// checkLookAssets refuses a picture that cannot be a look, with a sentence that says why.
func checkLookAssets(ctx context.Context, q *dbq.Queries, looks []LookInput) error {
	if len(looks) == 0 {
		return nil
	}
	ids := make([]string, 0, len(looks))
	for _, l := range looks {
		ids = append(ids, l.AssetID)
	}
	rows, err := q.ListImageAssets(ctx, ids)
	if err != nil {
		return fmt.Errorf("read look pictures: %w", err)
	}
	byID := map[string]dbq.ListImageAssetsRow{}
	for _, r := range rows {
		byID[r.ID] = r
	}
	for _, id := range ids {
		r, ok := byID[id]
		switch {
		case !ok || r.Status != "ready" || r.DeletedAt != nil:
			return unprocessable("LOOK_NOT_FOUND", "looks", "A look picture is not in the media library.")
		case r.ContentType == nil || *r.ContentType != "image/png":
			return unprocessable("LOOK_NOT_PNG", "looks", "Looks need a see-through PNG of the model. This file is not a PNG.")
		case r.HasAlpha == nil:
			return unprocessable("LOOK_NOT_CHECKED", "looks", "This picture was uploaded before the lookbook existed. Upload it again to use it as a look.")
		case !*r.HasAlpha:
			return unprocessable("LOOK_NOT_CUT_OUT", "looks", "Looks need a see-through PNG of the model. This picture has a solid background.")
		case r.Height == nil || r.Width == nil || int(*r.Height) < MinLookHeight || *r.Height <= *r.Width:
			return unprocessable("LOOK_TOO_SMALL", "looks", fmt.Sprintf("A look must be portrait and at least %d pixels tall.", MinLookHeight))
		}
	}
	return nil
}

// checkLookPieces refuses a piece that is not a product in the catalog.
func checkLookPieces(ctx context.Context, q *dbq.Queries, looks []LookInput) error {
	ids := pieceIDs(looks)
	if len(ids) == 0 {
		return nil
	}
	rows, err := q.LookPieceNames(ctx, ids)
	if err != nil {
		return fmt.Errorf("read pieces: %w", err)
	}
	if len(rows) != len(ids) {
		return unprocessable("PIECE_NOT_FOUND", "looks", "A piece is not a product in the catalog any more.")
	}
	return nil
}

func pieceIDs(looks []LookInput) []string {
	var ids []string
	for _, l := range looks {
		for _, p := range l.PieceProductIDs {
			if !slices.Contains(ids, p) {
				ids = append(ids, p)
			}
		}
	}
	return ids
}

// SetLookbook replaces the switch and the looks of a product. Like SetImages it saves at once, takes the row
// lock and never changes the version.
func (s *Service) SetLookbook(ctx context.Context, actor Actor, productID string, in LookbookInput) (*Product, error) {
	looks, err := cleanLooks(in.Looks)
	if err != nil {
		return nil, err
	}
	err = s.inTx(ctx, func(q *dbq.Queries) error {
		row, err := lockEditableProduct(ctx, q, productID)
		if err != nil {
			return err
		}
		if err := checkLookAssets(ctx, q, looks); err != nil {
			return err
		}
		if err := checkLookPieces(ctx, q, looks); err != nil {
			return err
		}
		if row.Status == publish.Active {
			return s.setDraftLookbook(ctx, q, actor, row, in.Enabled, looks)
		}
		if row, err = s.foldWorkCopy(ctx, q, actor, row); err != nil {
			return err
		}
		old, err := liveLooks(ctx, q, productID)
		if err != nil {
			return err
		}
		if err := q.SetProductLookbookEnabled(ctx, dbq.SetProductLookbookEnabledParams{ID: productID, LookbookEnabled: in.Enabled}); err != nil {
			return fmt.Errorf("save lookbook switch: %w", err)
		}
		if err := replaceLiveLooks(ctx, q, productID, row.Name, looks); err != nil {
			return err
		}
		if err := q.TouchProduct(ctx, productID); err != nil {
			return err
		}
		return recordLookbook(ctx, q, actor, row, row.LookbookEnabled, old, in.Enabled, looks)
	})
	if err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Lookbook saved by %s: %d looks on product %s, shown %t", actor.Name, len(looks), productID, in.Enabled))
	return s.GetProduct(ctx, productID)
}

// setDraftLookbook saves the switch and the looks of a live product into its working copy.
func (s *Service) setDraftLookbook(ctx context.Context, q *dbq.Queries, actor Actor, row dbq.CatalogProduct, enabled bool, looks []LookInput) error {
	wc, has, err := s.with(q).loadWorkCopy(ctx, entityProduct, row.ID)
	if err != nil {
		return err
	}
	if !has {
		wc = workCopy{}
	}
	live := editFromRow(row)
	before := mergeEdit(live, wc)
	desired := before
	desired.LookbookEnabled = enabled
	next := editPayload(live, desired)
	for k, v := range wc {
		if !editKeys[k] {
			next[k] = v
		}
	}
	liveList, err := liveLooks(ctx, q, row.ID)
	if err != nil {
		return err
	}
	shown, ok := wc.looks()
	if !ok {
		shown = liveList
	}
	if err := useDraftLooks(ctx, q, row.ID, row.Name, shown, looks); err != nil {
		return err
	}
	if sameLooks(looks, liveList) {
		delete(next, keyLooks)
		if err := useDraftLooks(ctx, q, row.ID, row.Name, looks, nil); err != nil {
			return err
		}
	} else {
		next.set(keyLooks, looks)
	}
	if err := saveWorkCopy(ctx, q, actor, entityProduct, row.ID, next, row.PublishedVersion); err != nil {
		return err
	}
	if err := q.TouchProduct(ctx, row.ID); err != nil {
		return err
	}
	return recordLookbook(ctx, q, actor, row, before.LookbookEnabled, shown, enabled, looks)
}

func recordLookbook(ctx context.Context, q *dbq.Queries, actor Actor, row dbq.CatalogProduct, wasOn bool, old []LookInput, on bool, looks []LookInput) error {
	return record(ctx, q, actor, audit.ActionProductLookbookUpdated, audit.EntityProduct, row.ID,
		map[string]any{"name": row.Name, "enabled": wasOn, "looks": len(old)},
		map[string]any{"name": row.Name, "enabled": on, "looks": len(looks)})
}

func sameLooks(a, b []LookInput) bool {
	return slices.EqualFunc(a, b, func(x, y LookInput) bool {
		return x.AssetID == y.AssetID && slices.Equal(x.PieceProductIDs, y.PieceProductIDs)
	})
}

// Media usage of looks: one field for every position, so a look and a photograph of the same picture both count.
const (
	lookField      = "look"
	draftLookField = "draft_look"
)

func lookUsage(productID, assetID, name string, position int) media.Usage {
	return media.Usage{AssetID: assetID, Entity: audit.EntityProduct, EntityID: productID, Field: lookField, Label: "Product: " + name + ", look " + itoa(position+1)}
}

func draftLookUsage(productID, assetID, name string) media.Usage {
	return media.Usage{AssetID: assetID, Entity: audit.EntityProduct, EntityID: productID, Field: draftLookField, Label: "Product: " + name + ", unpublished look"}
}

// liveLooks lists the published looks of a product, in runway order.
func liveLooks(ctx context.Context, q *dbq.Queries, productID string) ([]LookInput, error) {
	rows, err := q.ListProductLooks(ctx, productID)
	if err != nil {
		return nil, fmt.Errorf("read looks: %w", err)
	}
	out := make([]LookInput, 0, len(rows))
	for _, r := range rows {
		pieces := r.PieceProductIds
		if pieces == nil {
			pieces = []string{}
		}
		out = append(out, LookInput{AssetID: r.AssetID, PieceProductIDs: pieces})
	}
	return out, nil
}

// replaceLiveLooks makes looks the live looks of the product, with their media usage.
func replaceLiveLooks(ctx context.Context, q *dbq.Queries, productID, name string, looks []LookInput) error {
	old, err := liveLooks(ctx, q, productID)
	if err != nil {
		return err
	}
	for i, l := range old {
		if err := media.Unuse(ctx, q, lookUsage(productID, l.AssetID, name, i)); err != nil {
			return err
		}
	}
	if err := q.DeleteProductLooks(ctx, productID); err != nil {
		return fmt.Errorf("clear looks: %w", err)
	}
	for i, l := range looks {
		if err := media.Use(ctx, q, lookUsage(productID, l.AssetID, name, i)); err != nil {
			return mediaProblem(err, l.AssetID)
		}
		err := q.InsertProductLook(ctx, dbq.InsertProductLookParams{ProductID: productID, AssetID: l.AssetID, Position: int32(i), PieceProductIds: l.PieceProductIDs}) //nolint:gosec // at most 12
		if err != nil {
			return fmt.Errorf("save look: %w", err)
		}
	}
	return nil
}

// useDraftLooks swaps the media usage of a working copy's looks from the old list to the new one.
func useDraftLooks(ctx context.Context, q *dbq.Queries, productID, name string, oldLooks, newLooks []LookInput) error {
	newIDs := make([]string, 0, len(newLooks))
	for _, l := range newLooks {
		newIDs = append(newIDs, l.AssetID)
	}
	for _, l := range oldLooks {
		if !slices.Contains(newIDs, l.AssetID) {
			if err := media.Unuse(ctx, q, draftLookUsage(productID, l.AssetID, name)); err != nil {
				return err
			}
		}
	}
	for _, id := range newIDs {
		if err := media.Use(ctx, q, draftLookUsage(productID, id, name)); err != nil {
			return mediaProblem(err, id)
		}
	}
	return nil
}

// dropDraftLooks removes the media usage of a working copy's looks.
func dropDraftLooks(ctx context.Context, q *dbq.Queries, productID, name string, wc workCopy) error {
	looks, _ := wc.looks()
	return useDraftLooks(ctx, q, productID, name, looks, nil)
}

// relabelLooks rewrites the usage labels of the live looks after a rename.
func relabelLooks(ctx context.Context, q *dbq.Queries, productID, name string) error {
	looks, err := liveLooks(ctx, q, productID)
	if err != nil {
		return err
	}
	for i, l := range looks {
		u := lookUsage(productID, l.AssetID, name, i)
		if err := q.RelabelMediaUsage(ctx, dbq.RelabelMediaUsageParams{Label: u.Label, AssetID: u.AssetID, Entity: u.Entity, EntityID: u.EntityID, Field: u.Field}); err != nil {
			return fmt.Errorf("relabel look: %w", err)
		}
	}
	return nil
}

// lookViews turns stored looks into what the API shows: the picture (only when still in the library) and the
// names of the pieces (only products that still exist).
func (s *Service) lookViews(ctx context.Context, looks []LookInput) ([]Look, error) {
	if len(looks) == 0 {
		return []Look{}, nil
	}
	ids := make([]string, 0, len(looks))
	for _, l := range looks {
		ids = append(ids, l.AssetID)
	}
	rows, err := s.q.ListImageAssets(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("read look pictures: %w", err)
	}
	assets := map[string]dbq.ListImageAssetsRow{}
	for _, r := range rows {
		if r.Status == "ready" && r.DeletedAt == nil {
			assets[r.ID] = r
		}
	}
	names := map[string]string{}
	if pieces := pieceIDs(looks); len(pieces) > 0 {
		prs, err := s.q.LookPieceNames(ctx, pieces)
		if err != nil {
			return nil, fmt.Errorf("read pieces: %w", err)
		}
		for _, p := range prs {
			names[p.ID] = p.Name
		}
	}
	out := make([]Look, 0, len(looks))
	for _, l := range looks {
		a, ok := assets[l.AssetID]
		if !ok {
			continue
		}
		refs := make([]NameRef, 0, len(l.PieceProductIDs))
		for _, p := range l.PieceProductIDs {
			if n, ok := names[p]; ok {
				refs = append(refs, NameRef{ID: p, Name: n})
			}
		}
		out = append(out, Look{
			AssetID: a.ID, Position: len(out), AltText: a.AltText, Pieces: refs,
			URLOrig640: s.imageURL(a.Variants, 640), ThumbURL: s.imageURL(a.Variants, 320),
		})
	}
	return out, nil
}

// lookSnapshotFields adds the lookbook to a snapshot: the raw looks (what a restore reads back), the picture
// ids and alt texts (what the history shows as pictures) and the pieces in words.
func lookSnapshotFields(m map[string]any, looks []Look) {
	raw := make([]LookInput, 0, len(looks))
	ids := make([]string, 0, len(looks))
	alts := map[string]string{}
	var words []string
	for i, l := range looks {
		pieces := make([]string, 0, len(l.Pieces))
		names := make([]string, 0, len(l.Pieces))
		for _, p := range l.Pieces {
			pieces = append(pieces, p.ID)
			names = append(names, p.Name)
		}
		raw = append(raw, LookInput{AssetID: l.AssetID, PieceProductIDs: pieces})
		ids = append(ids, l.AssetID)
		alts[l.AssetID] = l.AltText
		if len(names) > 0 {
			words = append(words, fmt.Sprintf("Look %d: %s", i+1, strings.Join(names, ", ")))
		}
	}
	m[keyLooks], m["look_asset_ids"], m["look_alts"], m["look_pieces"] = raw, ids, alts, strings.Join(words, "; ")
}

// snapLooks reads the looks of a stored snapshot.
func snapLooks(snap map[string]any) ([]LookInput, bool) {
	v, ok := snap[keyLooks]
	if !ok {
		return nil, false
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, false
	}
	var out []LookInput
	if json.Unmarshal(raw, &out) != nil {
		return nil, false
	}
	return out, true
}

// usableLooks keeps the restored looks whose picture is still in the library, and drops pieces that are gone.
func (s *Service) usableLooks(ctx context.Context, looks []LookInput) ([]LookInput, []Skipped, error) {
	ids := make([]string, 0, len(looks))
	for _, l := range looks {
		ids = append(ids, l.AssetID)
	}
	keep, skipped, err := s.usableAssets(ctx, ids, keyLooks)
	if err != nil {
		return nil, nil, err
	}
	for i := range skipped {
		skipped[i].Reason = "A look's picture is not in the library any more, so the look was left out."
	}
	known := map[string]bool{}
	if pieces := pieceIDs(looks); len(pieces) > 0 {
		rows, err := s.q.LookPieceNames(ctx, pieces)
		if err != nil {
			return nil, nil, fmt.Errorf("read pieces: %w", err)
		}
		for _, r := range rows {
			known[r.ID] = true
		}
	}
	out := make([]LookInput, 0, len(looks))
	for _, l := range looks {
		if !slices.Contains(keep, l.AssetID) {
			continue
		}
		pieces := make([]string, 0, len(l.PieceProductIDs))
		for _, p := range l.PieceProductIDs {
			if known[p] {
				pieces = append(pieces, p)
			}
		}
		out = append(out, LookInput{AssetID: l.AssetID, PieceProductIDs: pieces})
	}
	return out, skipped, nil
}
