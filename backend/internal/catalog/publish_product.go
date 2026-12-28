package catalog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/publish"
)

// PublishInput is the body of a publish call. RequestKey is the Idempotency-Key: a repeat returns the first
// result and writes nothing.
type PublishInput struct {
	Version    int
	Note       string
	RequestKey string
}

func (in PublishInput) check() (note string, p error) {
	bad := map[string]string{}
	note, ok := CleanText(in.Note, false)
	if !ok || tooLong(note, 200) {
		bad["note"] = "Keep the note to 200 characters, without special characters."
	}
	if in.RequestKey != "" && !auth.IsUUID(in.RequestKey) {
		bad["idempotency_key"] = "The Idempotency-Key must be a UUID."
	}
	if len(bad) > 0 {
		return "", fieldsProblem(bad)
	}
	return note, nil
}

// enqueueProduct queues an event about a product with the tags of its pages: itself, its old addresses, the
// products list and every collection that holds it. It returns the new row id.
func enqueueProduct(ctx context.Context, q *dbq.Queries, event string, id, actorID string, version int) (string, error) {
	np, err := q.ProductNameSlug(ctx, id)
	if err != nil {
		return "", err
	}
	hist, err := q.ListProductSlugHistory(ctx, id)
	if err != nil {
		return "", err
	}
	olds := make([]string, 0, len(hist))
	for _, h := range hist {
		olds = append(olds, h.OldSlug)
	}
	cols, err := q.ProductCollectionIDs(ctx, id)
	if err != nil {
		return "", err
	}
	return outbox.Enqueue(ctx, q, outbox.Event{
		Name: event, Entity: outbox.EntityProduct, EntityID: id, Version: version, ActorID: actorID,
		Tags: outbox.ProductTags(id, np.Slug, olds, cols),
	})
}

// applyWorkCopy writes a working copy into the live row: fields, web address (with its history), pictures and
// their media usage. It removes the working copy.
func (s *Service) applyWorkCopy(ctx context.Context, q *dbq.Queries, row dbq.CatalogProduct, wc workCopy) error {
	live := editFromRow(row)
	merged := mergeEdit(live, wc)
	if merged.Slug != live.Slug {
		if err := s.moveSlug(ctx, q, row, merged.Slug); err != nil {
			return err
		}
	}
	if len(editPayload(live, merged)) > 0 {
		if err := q.UpdateProduct(ctx, merged.params(row.ID)); err != nil {
			return batchOpenOr(fmt.Errorf("update product: %w", err))
		}
	}
	if ids, ok := wc.strings(keyImages); ok {
		if err := replaceLiveImages(ctx, q, row.ID, merged.Name, ids); err != nil {
			return err
		}
	} else if merged.Name != live.Name {
		if err := relabelImages(ctx, q, row.ID, merged.Name); err != nil {
			return err
		}
	}
	if looks, ok := wc.looks(); ok {
		if err := replaceLiveLooks(ctx, q, row.ID, merged.Name, looks); err != nil {
			return err
		}
	} else if merged.Name != live.Name {
		if err := relabelLooks(ctx, q, row.ID, merged.Name); err != nil {
			return err
		}
	}
	if err := dropDraftImages(ctx, q, row.ID, live.Name, wc); err != nil {
		return err
	}
	if err := dropDraftLooks(ctx, q, row.ID, live.Name, wc); err != nil {
		return err
	}
	return q.DeleteEntityDraft(ctx, dbq.DeleteEntityDraftParams{Entity: entityProduct, EntityID: row.ID})
}

// replaceLiveImages makes ids the live pictures of the product, with their media usage.
func replaceLiveImages(ctx context.Context, q *dbq.Queries, productID, name string, ids []string) error {
	if _, err := unuseImages(ctx, q, productID); err != nil {
		return err
	}
	if err := q.DeleteProductImages(ctx, productID); err != nil {
		return err
	}
	for i, id := range ids {
		u := media.Usage{AssetID: id, Entity: audit.EntityProduct, EntityID: productID, Field: usageField(i), Label: imageLabel(name, i)}
		if err := media.Use(ctx, q, u); err != nil {
			return mediaProblem(err, id)
		}
		if err := q.InsertProductImage(ctx, dbq.InsertProductImageParams{ProductID: productID, AssetID: id, Position: int32(i)}); err != nil { //nolint:gosec // at most 10
			return fmt.Errorf("save image: %w", err)
		}
	}
	return nil
}

// blockers returns the readiness items for the publish dialog. The price message says what publishing needs.
func blockers(p *Product) (items []ReadinessItem, blocked bool) {
	items = make([]ReadinessItem, 0, len(p.Readiness))
	for _, it := range p.Readiness {
		if it.Code == "NO_PRICE" && it.Level == levelRequired {
			it.Message = "Set a price that is already in force for every variant."
		}
		if it.Level == levelRequired {
			blocked = true
		}
		items = append(items, it)
	}
	return items, blocked
}

// PublishProduct puts a draft on the store, or the working copy of a live product, as the next version.
func (s *Service) PublishProduct(ctx context.Context, actor Actor, id string, in PublishInput) (*Product, error) {
	note, err := in.check()
	if err != nil {
		return nil, err
	}
	var queued []string
	var number int
	err = s.inTx(ctx, func(q *dbq.Queries) error {
		row, err := lockProduct(ctx, q, id)
		if err != nil {
			return err
		}
		if in.RequestKey != "" {
			if _, err := q.PublishVersionByKey(ctx, dbq.PublishVersionByKeyParams{Entity: entityProduct, EntityID: id, RequestKey: &in.RequestKey}); err == nil {
				return nil // a repeat: the first call already did it
			} else if !noRows(err) {
				return err
			}
		}
		if _, ok := publish.Next(row.Status, publish.ActPublish); !ok {
			return badTransition(row.Status)
		}
		if int32(in.Version) != row.Version { //nolint:gosec // version is small
			return stale(row.Version)
		}
		tx := s.with(q)
		wc, has, err := tx.loadWorkCopy(ctx, entityProduct, id)
		if err != nil {
			return err
		}
		if row.Status == publish.Active && row.PublishedVersion > 0 && (!has || !wc.hasContent()) {
			return nothingToPublish()
		}
		p, err := tx.GetProduct(ctx, id)
		if err != nil {
			return err
		}
		if items, blocked := blockers(p); blocked {
			return notReady(items)
		}
		previous, err := tx.contentSnapshot(ctx, id, false)
		if err != nil {
			return err
		}
		if _, err := q.FillLivePrices(ctx, dbq.FillLivePricesParams{ProductID: id, At: s.now()}); err != nil {
			return err
		}
		if has {
			if err := s.applyWorkCopy(ctx, q, row, wc); err != nil {
				return err
			}
		}
		number, err = s.goLive(ctx, q, actor, row, wc, note, in.RequestKey, previous, &queued)
		return err
	})
	if err != nil {
		return nil, err
	}
	// The publish is saved: the store call and the read back get their own time, so a slow link never answers an
	// error for a publish that worked (the store call keeps its own short budget).
	after := context.WithoutCancel(ctx)
	s.dispatch(after, queued)
	if number > 0 {
		slog.InfoContext(ctx, fmt.Sprintf("Product published by %s: version %d", actor.Name, number))
	}
	read, cancel := context.WithTimeout(after, readBackTimeout)
	defer cancel()
	return s.GetProduct(read, id)
}

// readBackTimeout bounds reading a product back after a publish that is already saved.
const readBackTimeout = 5 * time.Second

// goLive makes the product active as the next version: row, version record, outbox row and audit row.
func (s *Service) goLive(ctx context.Context, q *dbq.Queries, actor Actor, row dbq.CatalogProduct, wc workCopy, note, key string, previous map[string]any, queued *[]string) (int, error) {
	n, err := q.PublishProductRow(ctx, row.ID)
	if err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "NR020" {
			return 0, notReady([]ReadinessItem{{Code: "NO_PRICE", Message: "Set a price that is already in force for every variant.", Section: sectionPrices, Level: levelRequired}})
		}
		return 0, err
	}
	snap, err := s.with(q).contentSnapshot(ctx, row.ID, false)
	if err != nil {
		return 0, err
	}
	raw, err := encodeSnapshot(snap)
	if err != nil {
		return 0, err
	}
	params := dbq.InsertPublishVersionParams{
		Entity: entityProduct, EntityID: row.ID, Version: n, Action: "publish", Note: nilIfEmpty(note), Snapshot: raw,
		PublishedBy: nilIfEmpty(actor.ID), PublishedByName: actor.Name, RequestKey: nilIfEmpty(key),
	}
	if from := wc.restoredFrom(); from > 0 {
		f := int32(from) //nolint:gosec // a version number
		params.Action, params.RestoredFrom = "restore_publish", &f
	}
	if err := q.InsertPublishVersion(ctx, params); err != nil {
		return 0, fmt.Errorf("save version: %w", err)
	}
	oid, err := enqueueProduct(ctx, q, outbox.ProductPublished, row.ID, actor.ID, int(n))
	if err != nil {
		return 0, err
	}
	*queued = append(*queued, oid)
	after := map[string]any{"name": snap["name"], "version": n, "fields": changedKeys(publish.ProductFields, previous, snap)}
	if note != "" {
		after["note"] = note
	}
	return int(n), record(ctx, q, actor, audit.ActionProductPublished, audit.EntityProduct, row.ID, nil, after)
}

// statusMove describes one of unpublish, archive and unarchive.
var statusMoves = map[string]struct {
	action, event string
}{
	publish.ActUnpublish: {audit.ActionProductUnpublished, outbox.ProductUnpublished},
	publish.ActArchive:   {audit.ActionProductArchived, outbox.ProductArchived},
	publish.ActUnarchive: {audit.ActionProductUnarchived, ""},
}

// MoveProduct unpublishes, archives or unarchives a product. Unpublishing and archiving a live product hide it
// from the store at once and tell the store. version 0 skips the lock check.
func (s *Service) MoveProduct(ctx context.Context, actor Actor, id, act string, version int) (*Product, error) {
	move, ok := statusMoves[act]
	if !ok {
		return nil, fieldProblem("action", "Unknown action.")
	}
	var queued []string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		row, err := lockProduct(ctx, q, id)
		if err != nil {
			return err
		}
		to, ok := publish.Next(row.Status, act)
		if !ok {
			return badTransition(row.Status)
		}
		if version > 0 && int32(version) != row.Version { //nolint:gosec // version is small
			return stale(row.Version)
		}
		if err := q.SetProductStatus(ctx, dbq.SetProductStatusParams{ID: id, Status: to}); err != nil {
			return err
		}
		if move.event != "" && row.Status == publish.Active {
			oid, err := enqueueProduct(ctx, q, move.event, id, actor.ID, int(row.PublishedVersion))
			if err != nil {
				return err
			}
			queued = append(queued, oid)
		}
		return record(ctx, q, actor, move.action, audit.EntityProduct, id,
			map[string]any{"name": row.Name, "status": row.Status}, map[string]any{"name": row.Name, "status": to})
	})
	if err != nil {
		return nil, err
	}
	s.dispatch(ctx, queued)
	slog.InfoContext(ctx, fmt.Sprintf("Product %s by %s: %s", act, actor.Name, id))
	return s.GetProduct(ctx, id)
}

// DiscardProductChanges throws the working copy away.
func (s *Service) DiscardProductChanges(ctx context.Context, actor Actor, id string) (*Product, error) {
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		row, err := lockProduct(ctx, q, id)
		if err != nil {
			return err
		}
		wc, has, err := s.with(q).loadWorkCopy(ctx, entityProduct, id)
		if err != nil {
			return err
		}
		if !has {
			return nothingToPublish()
		}
		if err := dropDraftImages(ctx, q, id, row.Name, wc); err != nil {
			return err
		}
		if err := dropDraftLooks(ctx, q, id, row.Name, wc); err != nil {
			return err
		}
		if err := q.DeleteEntityDraft(ctx, dbq.DeleteEntityDraftParams{Entity: entityProduct, EntityID: id}); err != nil {
			return err
		}
		if err := q.BumpProductVersion(ctx, id); err != nil {
			return err
		}
		return record(ctx, q, actor, audit.ActionProductChangesDiscarded, audit.EntityProduct, id, map[string]any{"name": row.Name}, nil)
	})
	if err != nil {
		return nil, err
	}
	return s.GetProduct(ctx, id)
}
