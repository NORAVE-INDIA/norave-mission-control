package catalog

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/publish"
)

// enqueueCollection queues an event about a collection with the tags of its pages.
func enqueueCollection(ctx context.Context, q *dbq.Queries, event, id, actorID string, version int) (string, error) {
	c, err := q.GetCollection(ctx, id)
	if err != nil {
		return "", err
	}
	hist, err := q.ListCollectionSlugHistory(ctx, id)
	if err != nil {
		return "", err
	}
	olds := make([]string, 0, len(hist))
	for _, h := range hist {
		olds = append(olds, h.OldSlug)
	}
	return outbox.Enqueue(ctx, q, outbox.Event{
		Name: event, Entity: outbox.EntityCollection, EntityID: id, Version: version, ActorID: actorID,
		Tags: outbox.CollectionTags(id, c.Slug, olds),
	})
}

// enqueueCollectionOrder tells the store the order of the categories changed, so it clears the list. It carries
// only the collections tag, since no single collection page changed. Nothing is queued while no collection is
// on the store.
func enqueueCollectionOrder(ctx context.Context, q *dbq.Queries, actorID string) error {
	id, err := q.FirstActiveCollectionID(ctx)
	if noRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = outbox.Enqueue(ctx, q, outbox.Event{
		Name: outbox.CollectionChanged, Entity: outbox.EntityCollection, EntityID: id, ActorID: actorID,
		Tags: []string{"collections"},
	})
	return err
}

// collectionContent reads a collection as it is now: the live row, or with merge the live row under its
// working copy, as a snapshot.
func (s *Service) collectionContent(ctx context.Context, id string, merge bool) (map[string]any, error) {
	row, err := s.q.GetCollection(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("read collection: %w", err)
	}
	edit := collectionFromRow(row)
	var wc workCopy
	if merge {
		var has bool
		if wc, has, err = s.loadWorkCopy(ctx, entityCollection, id); err != nil {
			return nil, err
		}
		if has {
			edit = mergeInto(edit, wc, collectionKeys)
		}
	}
	ids, ok := wc.strings(keyProductIDs)
	if !ok {
		if ids, err = s.q.CollectionProductIDs(ctx, id); err != nil {
			return nil, err
		}
	}
	alt := ""
	if edit.CoverAssetID != "" {
		a, err := s.q.GetCoverAsset(ctx, edit.CoverAssetID)
		if err != nil {
			return nil, err
		}
		alt = a.AltText
	}
	names := map[string]string{}
	if len(ids) > 0 {
		rows, err := s.q.ProductNamesByIDs(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			names[r.ID] = r.Name
		}
	}
	return collectionSnapshot(edit, alt, ids, names), nil
}

// PublishCollection puts a draft collection on the store, or the working copy of a live one, as the next version.
func (s *Service) PublishCollection(ctx context.Context, actor Actor, id string, in PublishInput) (*Collection, error) {
	note, err := in.check()
	if err != nil {
		return nil, err
	}
	var queued []string
	var number int32
	err = s.inTx(ctx, func(q *dbq.Queries) error {
		row, err := lockCollection(ctx, q, id)
		if err != nil {
			return err
		}
		if in.RequestKey != "" {
			if _, err := q.PublishVersionByKey(ctx, dbq.PublishVersionByKeyParams{Entity: entityCollection, EntityID: id, RequestKey: &in.RequestKey}); err == nil {
				return nil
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
		wc, has, err := tx.loadWorkCopy(ctx, entityCollection, id)
		if err != nil {
			return err
		}
		if row.Status == publish.Active && row.PublishedVersion > 0 && (!has || !wc.hasContent()) {
			return nothingToPublish()
		}
		c, err := tx.GetCollection(ctx, id)
		if err != nil {
			return err
		}
		for _, it := range c.Readiness {
			if it.Level == levelRequired {
				return notReady(c.Readiness)
			}
		}
		previous, err := tx.collectionContent(ctx, id, false)
		if err != nil {
			return err
		}
		if has {
			if err := s.applyCollectionWorkCopy(ctx, q, row, wc); err != nil {
				return err
			}
		}
		if number, err = q.PublishCollectionRow(ctx, id); err != nil {
			return err
		}
		snap, err := tx.collectionContent(ctx, id, false)
		if err != nil {
			return err
		}
		raw, err := encodeSnapshot(snap)
		if err != nil {
			return err
		}
		params := dbq.InsertPublishVersionParams{
			Entity: entityCollection, EntityID: id, Version: number, Action: "publish", Note: nilIfEmpty(note), Snapshot: raw,
			PublishedBy: nilIfEmpty(actor.ID), PublishedByName: actor.Name, RequestKey: nilIfEmpty(in.RequestKey),
		}
		if from := wc.restoredFrom(); from > 0 {
			f := int32(from) //nolint:gosec // a version number
			params.Action, params.RestoredFrom = "restore_publish", &f
		}
		if err := q.InsertPublishVersion(ctx, params); err != nil {
			return fmt.Errorf("save version: %w", err)
		}
		oid, err := enqueueCollection(ctx, q, outbox.CollectionPublished, id, actor.ID, int(number))
		if err != nil {
			return err
		}
		queued = append(queued, oid)
		after := map[string]any{"name": snap["name"], "version": number, "fields": changedKeys(publish.CollectionFields, previous, snap)}
		if note != "" {
			after["note"] = note
		}
		return record(ctx, q, actor, audit.ActionCollectionPublished, audit.EntityCollection, id, nil, after)
	})
	if err != nil {
		return nil, err
	}
	s.dispatch(ctx, queued)
	if number > 0 {
		slog.InfoContext(ctx, fmt.Sprintf("Collection published by %s: version %d", actor.Name, number))
	}
	return s.GetCollection(ctx, id)
}

var collectionMoves = map[string]struct{ action, event string }{
	publish.ActUnpublish: {audit.ActionCollectionUnpublished, outbox.CollectionUnpublished},
	publish.ActArchive:   {audit.ActionCollectionArchived, outbox.CollectionArchived},
	publish.ActUnarchive: {audit.ActionCollectionUnarchived, ""},
}

// MoveCollection unpublishes, archives or unarchives a collection. version 0 skips the lock check.
func (s *Service) MoveCollection(ctx context.Context, actor Actor, id, act string, version int) (*Collection, error) {
	move, ok := collectionMoves[act]
	if !ok {
		return nil, fieldProblem("action", "Unknown action.")
	}
	var queued []string
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		row, err := lockCollection(ctx, q, id)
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
		if err := q.SetCollectionStatus(ctx, dbq.SetCollectionStatusParams{ID: id, Status: to}); err != nil {
			return err
		}
		if move.event != "" && row.Status == publish.Active {
			oid, err := enqueueCollection(ctx, q, move.event, id, actor.ID, int(row.PublishedVersion))
			if err != nil {
				return err
			}
			queued = append(queued, oid)
		}
		return record(ctx, q, actor, move.action, audit.EntityCollection, id,
			map[string]any{"name": row.Name, "status": row.Status}, map[string]any{"name": row.Name, "status": to})
	})
	if err != nil {
		return nil, err
	}
	s.dispatch(ctx, queued)
	slog.InfoContext(ctx, fmt.Sprintf("Collection %s by %s: %s", act, actor.Name, id))
	return s.GetCollection(ctx, id)
}

// DiscardCollectionChanges throws the working copy away.
func (s *Service) DiscardCollectionChanges(ctx context.Context, actor Actor, id string) (*Collection, error) {
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		row, err := lockCollection(ctx, q, id)
		if err != nil {
			return err
		}
		wc, has, err := s.with(q).loadWorkCopy(ctx, entityCollection, id)
		if err != nil {
			return err
		}
		if !has {
			return nothingToPublish()
		}
		if err := dropDraftCover(ctx, q, id, row.Name, wc); err != nil {
			return err
		}
		if err := q.DeleteEntityDraft(ctx, dbq.DeleteEntityDraftParams{Entity: entityCollection, EntityID: id}); err != nil {
			return err
		}
		if err := q.BumpCollectionVersion(ctx, id); err != nil {
			return err
		}
		return record(ctx, q, actor, audit.ActionCollectionDiscarded, audit.EntityCollection, id, map[string]any{"name": row.Name}, nil)
	})
	if err != nil {
		return nil, err
	}
	return s.GetCollection(ctx, id)
}
