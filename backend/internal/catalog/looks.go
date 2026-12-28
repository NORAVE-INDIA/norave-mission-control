package catalog

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Looks (S6h): one photo tagged with up to 8 products by pins. Shown on the store as a runway on any page with
// a Lookbook section and on the page of every tagged product. Like stock and the trending rail they are live at
// once, so every change that the store can see queues the store call in the same transaction.

// Limits of the looks.
const (
	MaxLookCount   = 24 // looks in all
	MaxLookPins    = 8  // products tagged in one look
	MaxLookTitle   = 80
	lookPhotoField = "look_photo"
)

// LookPin is one tagged product as the editor and the pin card show it.
type LookPin struct {
	ProductID  string  `json:"product_id"`
	Name       string  `json:"name"`
	Slug       string  `json:"slug"`
	Status     string  `json:"status"`
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	PricePaise *int64  `json:"price_paise"`
	MRPPaise   *int64  `json:"mrp_paise"`
	ImageURL   *string `json:"image_url"`
	OnStore    bool    `json:"on_store"` // live, so the store shows the pin
}

// LookItem is a look in the grid and, with Pins filled, in the editor.
type LookItem struct {
	ID         string     `json:"id"`
	Title      string     `json:"title"`
	Line       string     `json:"line"` // a short line under the title
	Side       string     `json:"side"` // men, women or both
	Kind       string     `json:"kind"` // cut_out for the runway, scene for a whole photo
	FocusX     int        `json:"focus_x"`
	FocusY     int        `json:"focus_y"`
	Position   int        `json:"position"`
	Visible    bool       `json:"visible"`
	AssetID    string     `json:"asset_id"`
	AltText    string     `json:"alt_text"`
	ImageURL   *string    `json:"image_url"`
	ThumbURL   *string    `json:"thumb_url"`
	PieceCount int        `json:"piece_count"`
	OnStore    bool       `json:"on_store"` // visible, with a ready photo and a live product
	CanShow    bool       `json:"can_show"` // may be switched on
	Reason     string     `json:"reason"`   // plain words for why it cannot be shown, or why the store hides it
	Pins       []LookPin  `json:"pins"`
	Shots      []LookShot `json:"shots"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// LookList is the Lookbook screen.
type LookList struct {
	Looks    []LookItem `json:"looks"`
	Max      int        `json:"max"`
	MaxPins  int        `json:"max_pins"`
	MaxShots int        `json:"max_shots"`
}

// ProductLook is a look a product is tagged in, for the product editor.
type ProductLook struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Visible  bool    `json:"visible"`
	AltText  string  `json:"alt_text"`
	ThumbURL *string `json:"thumb_url"`
}

// PinInput is one pin as the editor saves it. The order of the list is the order of the pins.
type PinInput struct {
	ProductID string  `json:"product_id"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
}

// LookCreate is a new look: a photo from the media library, whose side it is on and whether it is a cut-out or a scene.
type LookCreate struct {
	AssetID, Title, Side, Kind string
}

// LookPatch changes a look's words, side, focus and switch; a nil field stays as it is.
type LookPatch struct {
	Title   *string `json:"title"`
	Line    *string `json:"line"`
	Side    *string `json:"side"`
	FocusX  *int    `json:"focus_x"`
	FocusY  *int    `json:"focus_y"`
	Visible *bool   `json:"visible"`
}

// lookReason says why a look cannot be shown (blocking) or is hidden by the store anyway.
func lookReason(photoReady bool, pieces, live int, visible bool) (canShow bool, reason string) {
	switch {
	case !photoReady:
		return false, "The photo is not in the media library any more. Add the look again with a new photo."
	case pieces == 0:
		return false, "Tag at least one product on the photo before showing this look."
	case visible && live == 0:
		return true, "None of the tagged products are on sale yet, so shoppers do not see this look."
	}
	return true, ""
}

func (s *Service) lookItem(r dbq.GetLookRow) LookItem {
	ready := r.AssetStatus == "ready" && r.AssetDeletedAt == nil
	pieces, live := int(r.PieceCount), int(r.LivePieceCount)
	can, reason := lookReason(ready, pieces, live, r.Visible)
	return LookItem{
		ID: r.ID, Title: r.Title, Line: r.Line, Side: r.Side, Kind: r.Kind, FocusX: int(r.FocusX), FocusY: int(r.FocusY),
		Position: int(r.Position), Visible: r.Visible, AssetID: r.AssetID, AltText: r.AltText,
		ImageURL: s.imageURLPtr(r.Variants, 1280), ThumbURL: s.imageURLPtr(r.Variants, 320),
		PieceCount: pieces, OnStore: r.Visible && ready && live > 0, CanShow: can, Reason: reason,
		Pins: []LookPin{}, Shots: []LookShot{}, UpdatedAt: r.UpdatedAt.UTC(),
	}
}

// Looks lists every live look in runway order.
func (s *Service) Looks(ctx context.Context) (LookList, error) {
	rows, err := s.q.ListLooks(ctx)
	if err != nil {
		return LookList{}, fmt.Errorf("list looks: %w", err)
	}
	out := LookList{Looks: make([]LookItem, 0, len(rows)), Max: MaxLookCount, MaxPins: MaxLookPins, MaxShots: MaxLookShots}
	for _, r := range rows {
		out.Looks = append(out.Looks, s.lookItem(dbq.GetLookRow(r)))
	}
	return out, nil
}

// Look reads one look with its pins.
func (s *Service) Look(ctx context.Context, id string) (LookItem, error) {
	if !auth.IsUUID(id) {
		return LookItem{}, notFound("look")
	}
	r, err := s.q.GetLook(ctx, id)
	if noRows(err) {
		return LookItem{}, notFound("look")
	}
	if err != nil {
		return LookItem{}, fmt.Errorf("read look: %w", err)
	}
	it := s.lookItem(r)
	pins, err := s.q.ListLookPieces(ctx, []string{id})
	if err != nil {
		return LookItem{}, fmt.Errorf("read pins: %w", err)
	}
	for _, p := range pins {
		it.Pins = append(it.Pins, LookPin{
			ProductID: p.ProductID, Name: p.Name, Slug: p.Slug, Status: p.Status, X: p.X, Y: p.Y,
			PricePaise: positive(p.PricePaise), MRPPaise: positive(p.MrpPaise), ImageURL: s.imageURLPtr(p.ImageVariants, 320),
			OnStore: p.Status == "active" && p.DeletedAt == nil,
		})
	}
	shots, err := s.q.ListLookShots(ctx, id)
	if err != nil {
		return LookItem{}, fmt.Errorf("read closer photos: %w", err)
	}
	for _, sh := range shots {
		it.Shots = append(it.Shots, LookShot{
			AssetID: sh.AssetID, ProductID: sh.ProductID, ProductName: sh.ProductName, ImageURL: s.imageURLPtr(sh.Variants, 640),
			AltText: sh.AltText, FocusX: int(sh.FocusX), FocusY: int(sh.FocusY),
		})
	}
	return it, nil
}

// LooksWithProduct lists the looks a product is tagged in.
func (s *Service) LooksWithProduct(ctx context.Context, productID string) ([]ProductLook, error) {
	if !auth.IsUUID(productID) {
		return nil, notFound("product")
	}
	rows, err := s.q.ListLooksWithProduct(ctx, productID)
	if err != nil {
		return nil, fmt.Errorf("list looks of product: %w", err)
	}
	out := make([]ProductLook, 0, len(rows))
	for _, r := range rows {
		out = append(out, ProductLook{ID: r.ID, Title: r.Title, Visible: r.Visible, AltText: r.AltText, ThumbURL: s.imageURLPtr(r.Variants, 320)})
	}
	return out, nil
}

func cleanLookTitle(t string) (string, error) { return cleanLookWords("title", t, MaxLookTitle) }

func cleanLookWords(field, t string, limit int) (string, error) {
	t = strings.TrimSpace(t)
	if strings.ContainsAny(t, "\r\n") {
		return "", fieldProblem(field, "Keep it on one line.")
	}
	if utf8.RuneCountInString(t) > limit {
		return "", fieldProblem(field, fmt.Sprintf("Use at most %d characters.", limit))
	}
	return t, nil
}

func cleanLookSide(side string) (string, error) {
	switch side {
	case "":
		return SideMen, nil
	case SideMen, SideWomen, SideBoth:
		return side, nil
	}
	return "", fieldProblem("side", "Choose Men, Women or both.")
}

func lookUsagePhoto(lookID, assetID, title string) media.Usage {
	label := "Look"
	if title != "" {
		label = "Look: " + title
	}
	return media.Usage{AssetID: assetID, Entity: audit.EntityLook, EntityID: lookID, Field: lookPhotoField, Label: label}
}

// enqueueLooks queues the call that tells the store the looks changed. It names the looks tag and the pages of
// the given products. It reuses the trending notice, which only clears tags on the store.
func enqueueLooks(ctx context.Context, q *dbq.Queries, actor Actor, products map[string]string) (string, error) {
	return outbox.Enqueue(ctx, q, outbox.Event{
		Name: outbox.TrendingChanged, Entity: outbox.EntityTrending, EntityID: "looks", Tags: outbox.LooksTags(products), ActorID: actor.ID,
	})
}

// lookProducts maps id to slug for the products tagged in a look.
func lookProducts(ctx context.Context, q *dbq.Queries, lookID string) (map[string]string, error) {
	rows, err := q.LookPieceProducts(ctx, lookID)
	if err != nil {
		return nil, fmt.Errorf("read tagged products: %w", err)
	}
	m := make(map[string]string, len(rows))
	for _, r := range rows {
		m[r.ID] = r.Slug
	}
	return m, nil
}

func lookNotFound() error { return notFound("look") }

// lockLook locks a live look.
func lockLook(ctx context.Context, q *dbq.Queries, id string) (dbq.LockLookRow, error) {
	if !auth.IsUUID(id) {
		return dbq.LockLookRow{}, lookNotFound()
	}
	l, err := q.LockLook(ctx, id)
	if noRows(err) || (err == nil && l.DeletedAt != nil) {
		return dbq.LockLookRow{}, lookNotFound()
	}
	return l, err
}

// CreateLook makes a hidden look at the end of the runway from a photo already uploaded to the media library.
func (s *Service) CreateLook(ctx context.Context, actor Actor, in LookCreate) (LookItem, error) {
	assetID, kind := strings.ToLower(in.AssetID), in.Kind
	title, err := cleanLookTitle(in.Title)
	if err != nil {
		return LookItem{}, err
	}
	side, err := cleanLookSide(in.Side)
	if err != nil {
		return LookItem{}, err
	}
	if kind == "" {
		kind = LookCutOut
	}
	if kind != LookCutOut && kind != LookScene {
		return LookItem{}, fieldProblem("kind", "Choose a cut-out or a whole scene.")
	}
	if err := sceneSide(kind, side); err != nil {
		return LookItem{}, err
	}
	if !auth.IsUUID(assetID) {
		return LookItem{}, fieldProblem("asset_id", "Choose a photo from the media library.")
	}
	// A photo uploaded before look photos were checked is read now, once, so the check below can run on it.
	if s.cutouts != nil && kind == LookCutOut {
		if err := s.cutouts(ctx, assetID); err != nil {
			slog.WarnContext(ctx, "Could not read an older photo for the lookbook check", "photo", assetID, "error", err)
		}
	}
	var id string
	err = s.inTx(ctx, func(q *dbq.Queries) error {
		if err := q.LockLooks(ctx); err != nil {
			return err
		}
		n, err := q.CountLooks(ctx)
		if err != nil {
			return err
		}
		if int(n) >= MaxLookCount {
			return unprocessable("TOO_MANY_LOOKS", "asset_id", fmt.Sprintf("The lookbook holds %d looks. Delete one to add another.", MaxLookCount))
		}
		rows, err := q.ListImageAssets(ctx, []string{assetID})
		if err != nil {
			return err
		}
		if len(rows) == 0 || rows[0].Status != "ready" || rows[0].DeletedAt != nil {
			return unprocessable("LOOK_PHOTO_MISSING", "asset_id", "That photo is not in the media library.")
		}
		if kind == LookScene {
			if p := scenePhotoProblem("asset_id", rows[0], minSceneSide); p != nil {
				return p
			}
		} else if ct := rows[0].ContentType; ct == nil || !strings.HasPrefix(*ct, "image/") {
			return unprocessable("LOOK_PHOTO_NOT_IMAGE", "asset_id", "A look needs a photo.")
		} else if a := rows[0]; a.Width == nil || a.Height == nil {
			return unprocessable("LOOK_PHOTO_NOT_IMAGE", "asset_id", "A look needs a photo.")
		} else if p := lookPhotoProblem(int(*a.Width), int(*a.Height), a.ClearCorners, a.HasAlpha, a.SubjectBox); p != nil {
			return p
		}
		if id, err = q.InsertLook(ctx, dbq.InsertLookParams{AssetID: assetID, Title: title, Side: side, Kind: kind, Position: n}); err != nil {
			return fmt.Errorf("save look: %w", err)
		}
		if err := media.Use(ctx, q, lookUsagePhoto(id, assetID, title)); err != nil {
			return mediaProblem(err, assetID)
		}
		return record(ctx, q, actor, audit.ActionLookCreated, audit.EntityLook, id, nil, map[string]any{"title": title, "side": side, "kind": kind, "asset_id": assetID, "position": int(n) + 1})
	})
	if err != nil {
		return LookItem{}, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Look added by %s", actor.Name))
	return s.Look(ctx, id)
}

// apply puts the changes of a patch on a look, checked.
func (in LookPatch) apply(l *dbq.UpdateLookParams) (err error) {
	if in.Title != nil {
		if l.Title, err = cleanLookTitle(*in.Title); err != nil {
			return err
		}
	}
	if in.Line != nil {
		if l.Line, err = cleanLookWords("line", *in.Line, MaxLookLine); err != nil {
			return err
		}
	}
	if in.Side != nil {
		if l.Side, err = cleanLookSide(*in.Side); err != nil {
			return err
		}
	}
	for field, f := range map[string]struct {
		in *int
		to *int32
	}{"focus_x": {in.FocusX, &l.FocusX}, "focus_y": {in.FocusY, &l.FocusY}} {
		if f.in == nil {
			continue
		}
		if !focusOK(*f.in) {
			return fieldProblem(field, "Keep the middle on the photo.")
		}
		*f.to = int32(*f.in) //nolint:gosec // 0 to 100
	}
	if in.Visible != nil {
		l.Visible = *in.Visible
	}
	return nil
}

func lookAudit(l dbq.UpdateLookParams) map[string]any {
	return map[string]any{"title": l.Title, "line": l.Line, "side": l.Side, "focus_x": l.FocusX, "focus_y": l.FocusY, "visible": l.Visible}
}

// UpdateLook changes a look's words, side, focus and whether the store shows it. A look needs a ready photo and at
// least one tagged product to be shown, and every piece in it must be made for its side.
func (s *Service) UpdateLook(ctx context.Context, actor Actor, id string, in LookPatch) (LookItem, error) {
	if err := in.apply(&dbq.UpdateLookParams{}); err != nil { // refuse bad words before any database work
		return LookItem{}, err
	}
	var oid string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		if err := q.LockLooks(ctx); err != nil {
			return err
		}
		row, err := lockLook(ctx, q, id)
		if err != nil {
			return err
		}
		cur := dbq.UpdateLookParams{ID: row.ID, Title: row.Title, Line: row.Line, Side: row.Side, FocusX: row.FocusX, FocusY: row.FocusY, Visible: row.Visible}
		next := cur
		if err := in.apply(&next); err != nil {
			return err
		}
		if next == cur {
			return nil
		}
		if next.Side != cur.Side {
			if err := sceneSide(row.Kind, next.Side); err != nil {
				return err
			}
			if err := lookMisfits(ctx, q, id, next.Side); err != nil {
				return err
			}
		}
		if next.Visible && !cur.Visible {
			full, err := q.GetLook(ctx, id)
			if err != nil {
				return err
			}
			if can, reason := lookReason(full.AssetStatus == "ready" && full.AssetDeletedAt == nil, int(full.PieceCount), int(full.LivePieceCount), false); !can {
				return unprocessable("LOOK_NOT_READY", "visible", reason)
			}
		}
		if err := q.UpdateLook(ctx, next); err != nil {
			return fmt.Errorf("save look: %w", err)
		}
		if next.Title != cur.Title {
			if err := media.Use(ctx, q, lookUsagePhoto(id, row.AssetID, next.Title)); err != nil {
				return mediaProblem(err, row.AssetID)
			}
			shots, err := q.ListLookShots(ctx, id)
			if err != nil {
				return err
			}
			for i, sh := range shots {
				if err := media.Use(ctx, q, lookUsageShot(id, sh.AssetID, next.Title, i)); err != nil {
					return mediaProblem(err, sh.AssetID)
				}
			}
		}
		if cur.Visible || next.Visible {
			products, err := lookProducts(ctx, q, id)
			if err != nil {
				return err
			}
			if oid, err = enqueueLooks(ctx, q, actor, products); err != nil {
				return err
			}
		}
		return record(ctx, q, actor, audit.ActionLookUpdated, audit.EntityLook, id, lookAudit(cur), lookAudit(next))
	})
	if err != nil {
		return LookItem{}, err
	}
	s.dispatch(ctx, ids(oid))
	slog.InfoContext(ctx, "Look changed by "+actor.Name)
	return s.Look(ctx, id)
}

func ids(oid string) []string {
	if oid == "" {
		return nil
	}
	return []string{oid}
}

// ReorderLooks puts the looks in the given order. The list must hold exactly the live looks.
func (s *Service) ReorderLooks(ctx context.Context, actor Actor, order []string) error {
	var oid string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		if err := q.LockLooks(ctx); err != nil {
			return err
		}
		current, err := q.LookIDs(ctx)
		if err != nil {
			return err
		}
		if !sameSet(current, order) {
			return problem(http.StatusConflict, "STALE_ORDER", "The list changed. Reload and try again.")
		}
		for i, id := range order {
			if err := q.SetLookPosition(ctx, dbq.SetLookPositionParams{ID: id, Position: int32(i)}); err != nil { //nolint:gosec // at most 24
				return err
			}
		}
		if oid, err = enqueueLooks(ctx, q, actor, nil); err != nil {
			return err
		}
		return record(ctx, q, actor, audit.ActionLookReordered, audit.EntityLook, "runway",
			map[string]any{"name": "Looks", "order": current}, map[string]any{"name": "Looks", "order": order})
	})
	if err != nil {
		return err
	}
	s.dispatch(ctx, ids(oid))
	slog.InfoContext(ctx, "Looks reordered by "+actor.Name)
	return nil
}

// DeleteLook removes a look (soft) and frees its photo.
func (s *Service) DeleteLook(ctx context.Context, actor Actor, id string) error {
	var oid string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		if err := q.LockLooks(ctx); err != nil {
			return err
		}
		cur, err := lockLook(ctx, q, id)
		if err != nil {
			return err
		}
		products, err := lookProducts(ctx, q, id)
		if err != nil {
			return err
		}
		if err := q.SoftDeleteLook(ctx, id); err != nil {
			return err
		}
		if err := media.Unuse(ctx, q, lookUsagePhoto(id, cur.AssetID, cur.Title)); err != nil {
			return err
		}
		shots, err := q.ListLookShots(ctx, id)
		if err != nil {
			return err
		}
		for i, sh := range shots {
			if err := media.Unuse(ctx, q, lookUsageShot(id, sh.AssetID, cur.Title, i)); err != nil {
				return err
			}
		}
		rest, err := q.LookIDs(ctx)
		if err != nil {
			return err
		}
		for i, rid := range rest {
			if err := q.SetLookPosition(ctx, dbq.SetLookPositionParams{ID: rid, Position: int32(i)}); err != nil { //nolint:gosec // at most 24
				return err
			}
		}
		if cur.Visible {
			if oid, err = enqueueLooks(ctx, q, actor, products); err != nil {
				return err
			}
		}
		return record(ctx, q, actor, audit.ActionLookDeleted, audit.EntityLook, id, map[string]any{"title": cur.Title, "visible": cur.Visible}, nil)
	})
	if err != nil {
		return err
	}
	s.dispatch(ctx, ids(oid))
	slog.InfoContext(ctx, "Look deleted by "+actor.Name)
	return nil
}

// positive is the amount, or nil when the product has no price on sale (the query answers 0 then).
func positive(n int64) *int64 {
	if n <= 0 {
		return nil
	}
	return &n
}
