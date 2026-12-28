package catalog

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// The trending rail (S6b): starred products hang on a rail on the store's home page. Starring is live at once,
// like stock, so every change queues the store call in the same transaction. Men and Women each have their own
// rail (H4): its products, order, words and switch.

const (
	// MaxTrending is how many products the rail holds.
	MaxTrending       = 12
	maxRailEyebrowLen = 40
	maxRailHeadingLen = 80
)

// TrendingItem is one starred product as the Trending page shows it.
type TrendingItem struct {
	ProductID     string    `json:"product_id"`
	Name          string    `json:"name"`
	Slug          string    `json:"slug"`
	Status        string    `json:"status"`
	ImageURL      *string   `json:"image_url"`
	OnStore       bool      `json:"on_store"` // live with a size on sale, so the rail shows it
	MadeFor       string    `json:"made_for"`
	WrongSide     bool      `json:"wrong_side"` // made for the other side since it was starred, so the store leaves it out
	StarredByName string    `json:"starred_by_name"`
	StarredAt     time.Time `json:"starred_at"`
}

// TrendingRail is the rail's switch and words.
type TrendingRail struct {
	Enabled       bool      `json:"enabled"`
	Eyebrow       string    `json:"eyebrow"`
	Heading       string    `json:"heading"`
	Style         string    `json:"style"` // hanging or clothing
	UpdatedByName string    `json:"updated_by_name"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// Trending is the whole Trending page: the rail's settings, the hanging rail's starred products and the
// clothing rail's own products.
type Trending struct {
	Side     string         `json:"side"`
	Rail     TrendingRail   `json:"rail"`
	Items    []TrendingItem `json:"items"`
	Clothing []ClothingItem `json:"clothing"`
	Max      int            `json:"max"`
}

// RailInput is what the Trending page saves about the rail.
type RailInput struct {
	Enabled bool   `json:"enabled"`
	Eyebrow string `json:"eyebrow" validate:"max=200"`
	Heading string `json:"heading" validate:"max=400"`
	// Style is hanging or clothing; empty keeps the one saved.
	Style string `json:"style" validate:"max=20"`
}

// Trending reads one side's starred products in rail order and its rail's settings.
func (s *Service) Trending(ctx context.Context, side string) (Trending, error) {
	rail, err := s.q.GetTrendingRail(ctx, side)
	if err != nil {
		return Trending{}, fmt.Errorf("read trending rail: %w", err)
	}
	rows, err := s.q.ListTrending(ctx, side)
	if err != nil {
		return Trending{}, fmt.Errorf("list trending: %w", err)
	}
	out := Trending{
		Side:  side,
		Rail:  TrendingRail{Enabled: rail.Enabled, Eyebrow: rail.Eyebrow, Heading: rail.Heading, Style: rail.Style, UpdatedByName: deref(rail.UpdatedByName), UpdatedAt: rail.UpdatedAt.UTC()},
		Items: make([]TrendingItem, 0, len(rows)),
		Max:   MaxTrending,
	}
	for _, r := range rows {
		out.Items = append(out.Items, TrendingItem{
			ProductID: r.ProductID, Name: r.Name, Slug: r.Slug, Status: r.Status, ImageURL: s.imageURLPtr(r.ImageVariants, 320),
			OnStore: r.OnStore && FitsSide(r.MadeFor, side), StarredByName: r.StarredByName, StarredAt: r.StarredAt.UTC(),
			MadeFor: r.MadeFor, WrongSide: !FitsSide(r.MadeFor, side),
		})
	}
	if out.Clothing, err = s.clothingItems(ctx); err != nil {
		return Trending{}, err
	}
	return out, nil
}

// enqueueTrending queues the call that tells the store the rail changed.
func enqueueTrending(ctx context.Context, q *dbq.Queries, actor Actor) (string, error) {
	return outbox.Enqueue(ctx, q, outbox.Event{
		Name: outbox.TrendingChanged, Entity: outbox.EntityTrending, EntityID: "rail", Tags: outbox.TrendingTags(), ActorID: actor.ID,
	})
}

func railFull() error {
	return problem(http.StatusConflict, "TRENDING_FULL", fmt.Sprintf("The rail holds %d. Unstar one to add another.", MaxTrending))
}

// Star hangs a product at the end of the rail. Starring a product that is already starred changes nothing.
func (s *Service) Star(ctx context.Context, actor Actor, side, productID string) error {
	var oid, name string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		p, err := lockProduct(ctx, q, productID)
		if err != nil {
			return err
		}
		name = p.Name
		if err := starSide(side, p); err != nil {
			return err
		}
		if err := q.LockTrending(ctx); err != nil {
			return err
		}
		ids, err := q.TrendingProductIDs(ctx, side)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if id == productID {
				return nil
			}
		}
		if len(ids) >= MaxTrending {
			return railFull()
		}
		var by *string
		if auth.IsUUID(actor.ID) {
			by = &actor.ID
		}
		if err := q.InsertTrending(ctx, dbq.InsertTrendingParams{
			Side: side, ProductID: productID, Position: int32(len(ids)), StarredBy: by, StarredByName: actor.Name, //nolint:gosec // at most 12
		}); err != nil {
			return err
		}
		if oid, err = enqueueTrending(ctx, q, actor); err != nil {
			return err
		}
		return record(ctx, q, actor, audit.ActionTrendingStarred, audit.EntityProduct, productID, nil, map[string]any{"name": p.Name, "side": side, "position": len(ids) + 1})
	})
	if err != nil {
		return err
	}
	if oid != "" {
		slog.InfoContext(ctx, fmt.Sprintf("%s starred for the %s trending rail by %s", name, side, actor.Name))
		s.dispatch(ctx, []string{oid})
	}
	return nil
}

// StarMany hangs products at the end of the rail, in the order given, the way Star does one. Products already
// starred are skipped. All or none: a full rail refuses the whole request.
func (s *Service) StarMany(ctx context.Context, actor Actor, side string, productIDs []string) error {
	if len(productIDs) == 0 || len(productIDs) > MaxTrending {
		return fieldProblem("ids", fmt.Sprintf("Choose 1 to %d products.", MaxTrending))
	}
	var oid string
	var names []string
	var wanted []string
	for _, id := range productIDs {
		if id = strings.ToLower(id); !contains(wanted, id) {
			wanted = append(wanted, id)
		}
	}
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		// The products first, in one fixed order, then the rail: the order Star takes its locks in, so a bulk add and
		// a single star never wait on each other. An unknown product is refused before anything is added.
		byID := make(map[string]string, len(wanted))
		sorted := append([]string(nil), wanted...)
		sort.Strings(sorted)
		starred, err := q.TrendingProductIDs(ctx, side)
		if err != nil {
			return err
		}
		for _, id := range sorted {
			p, err := lockProduct(ctx, q, id)
			if err != nil {
				return err
			}
			if err := starSide(side, p); err != nil && !contains(starred, id) {
				return err
			}
			byID[id] = p.Name
		}
		if err := q.LockTrending(ctx); err != nil {
			return err
		}
		ids, err := q.TrendingProductIDs(ctx, side)
		if err != nil {
			return err
		}
		var by *string
		if auth.IsUUID(actor.ID) {
			by = &actor.ID
		}
		for _, id := range wanted {
			if contains(ids, id) {
				continue
			}
			name := byID[id]
			if len(ids) >= MaxTrending {
				return railFull()
			}
			if err := q.InsertTrending(ctx, dbq.InsertTrendingParams{
				Side: side, ProductID: id, Position: int32(len(ids)), StarredBy: by, StarredByName: actor.Name, //nolint:gosec // at most 12
			}); err != nil {
				return err
			}
			ids = append(ids, id)
			names = append(names, name)
			if err := record(ctx, q, actor, audit.ActionTrendingStarred, audit.EntityProduct, id, nil, map[string]any{"name": name, "side": side, "position": len(ids)}); err != nil {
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
		slog.InfoContext(ctx, fmt.Sprintf("%s starred for the %s trending rail by %s", strings.Join(names, ", "), side, actor.Name))
		s.dispatch(ctx, []string{oid})
	}
	return nil
}

// Unstar takes a product off the rail and closes the gap. Unstarring a product that is not starred changes nothing.
func (s *Service) Unstar(ctx context.Context, actor Actor, side, productID string) error {
	if !auth.IsUUID(productID) {
		return notFound("product")
	}
	var oid, name string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		if err := q.LockTrending(ctx); err != nil {
			return err
		}
		n, err := q.DeleteTrending(ctx, dbq.DeleteTrendingParams{Side: side, ProductID: productID})
		if err != nil || n == 0 {
			return err
		}
		ids, err := q.TrendingProductIDs(ctx, side)
		if err != nil {
			return err
		}
		if err := setTrendingOrder(ctx, q, side, ids); err != nil {
			return err
		}
		np, err := q.ProductNameSlug(ctx, productID)
		if err != nil {
			return err
		}
		name = np.Name
		if oid, err = enqueueTrending(ctx, q, actor); err != nil {
			return err
		}
		return record(ctx, q, actor, audit.ActionTrendingUnstarred, audit.EntityProduct, productID, map[string]any{"name": np.Name, "side": side}, nil)
	})
	if err != nil {
		return err
	}
	if oid != "" {
		slog.InfoContext(ctx, fmt.Sprintf("%s taken off the %s trending rail by %s", name, side, actor.Name))
		s.dispatch(ctx, []string{oid})
	}
	return nil
}

// setTrendingOrder writes the positions in the given order. The position key is checked at commit, so a swap
// in between is fine.
func setTrendingOrder(ctx context.Context, q *dbq.Queries, side string, ids []string) error {
	for i, id := range ids {
		if err := q.SetTrendingPosition(ctx, dbq.SetTrendingPositionParams{Side: side, ProductID: id, Position: int32(i)}); err != nil { //nolint:gosec // at most 12
			return err
		}
	}
	return nil
}

// ReorderTrending puts the starred products in the given order. The list must hold exactly the starred ones.
func (s *Service) ReorderTrending(ctx context.Context, actor Actor, side string, ids []string) error {
	var oid string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		if err := q.LockTrending(ctx); err != nil {
			return err
		}
		current, err := q.TrendingProductIDs(ctx, side)
		if err != nil {
			return err
		}
		if !sameSet(current, ids) {
			return problem(http.StatusConflict, "STALE_ORDER", "The list changed. Reload and try again.")
		}
		if err := setTrendingOrder(ctx, q, side, ids); err != nil {
			return err
		}
		if oid, err = enqueueTrending(ctx, q, actor); err != nil {
			return err
		}
		return record(ctx, q, actor, audit.ActionTrendingReordered, audit.EntityTrending, "rail",
			map[string]any{"name": railName(side), "side": side, "order": current}, map[string]any{"name": railName(side), "side": side, "order": ids})
	})
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, railName(side)+" reordered by "+actor.Name)
	s.dispatch(ctx, []string{oid})
	return nil
}

// cleanRail checks the rail's words. Both are plain text on one line.
func cleanRail(in RailInput) (RailInput, error) {
	bad := map[string]string{}
	eyebrow, ok := CleanText(in.Eyebrow, false)
	if !ok || tooLong(eyebrow, maxRailEyebrowLen) {
		bad["eyebrow"] = fmt.Sprintf("Keep this to %d characters, without special characters.", maxRailEyebrowLen)
	}
	heading, ok := CleanText(in.Heading, false)
	switch {
	case !ok || tooLong(heading, maxRailHeadingLen):
		bad["heading"] = fmt.Sprintf("Keep the heading to %d characters, without special characters.", maxRailHeadingLen)
	case heading == "":
		bad["heading"] = "Give the rail a heading."
	}
	if in.Style != "" && !railStyles[in.Style] {
		bad["style"] = "Choose the hanging rail or the clothing rail."
	}
	if len(bad) > 0 {
		return RailInput{}, fieldsProblem(bad)
	}
	return RailInput{Enabled: in.Enabled, Eyebrow: eyebrow, Heading: heading, Style: in.Style}, nil
}

// SaveRail switches the rail on or off and saves its words.
func (s *Service) SaveRail(ctx context.Context, actor Actor, side string, in RailInput) (TrendingRail, error) {
	in, err := cleanRail(in)
	if err != nil {
		return TrendingRail{}, err
	}
	if side == SideWomen {
		in.Style = "" // the clothing rail is his, so her rail keeps its one look
	}
	var oid string
	err = s.inTx(ctx, func(q *dbq.Queries) error {
		before, err := q.GetTrendingRail(ctx, side)
		if err != nil {
			return err
		}
		if in.Style == "" {
			in.Style = before.Style
		}
		if before.Enabled == in.Enabled && before.Eyebrow == in.Eyebrow && before.Heading == in.Heading && before.Style == in.Style {
			return nil
		}
		if err := q.UpdateTrendingRail(ctx, dbq.UpdateTrendingRailParams{
			Side: side, Enabled: in.Enabled, Eyebrow: in.Eyebrow, Heading: in.Heading, Style: in.Style, UpdatedByName: &actor.Name,
		}); err != nil {
			return err
		}
		if oid, err = enqueueTrending(ctx, q, actor); err != nil {
			return err
		}
		return record(ctx, q, actor, audit.ActionTrendingRailSaved, audit.EntityTrending, "rail",
			map[string]any{"name": railName(side), "side": side, "enabled": before.Enabled, "eyebrow": before.Eyebrow, "heading": before.Heading, "style": before.Style},
			map[string]any{"name": railName(side), "side": side, "enabled": in.Enabled, "eyebrow": in.Eyebrow, "heading": in.Heading, "style": in.Style})
	})
	if err != nil {
		return TrendingRail{}, err
	}
	if oid != "" {
		state := "off"
		if in.Enabled {
			state = "on"
		}
		slog.InfoContext(ctx, fmt.Sprintf("%s saved by %s, switched %s, %s style", railName(side), actor.Name, state, in.Style))
		s.dispatch(ctx, []string{oid})
	}
	t, err := s.Trending(ctx, side)
	return t.Rail, err
}
