package site

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/publish"
)

// Publish turns the working draft into the published document (the old one becomes archived), tells the store
// and records the version. A repeat with the same Idempotency-Key writes nothing.
func (s *Service) Publish(ctx context.Context, actor Actor, in PublishInput) (*View, error) {
	note, ok := catalog.CleanText(in.Note, false)
	if !ok || len([]rune(note)) > 200 {
		return nil, fieldProblem("note", "Keep the note to 200 characters, without special characters.")
	}
	if in.RequestKey != "" && !auth.IsUUID(in.RequestKey) {
		return nil, fieldProblem("idempotency_key", "The Idempotency-Key must be a UUID.")
	}
	var queued string
	var number int32
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		if err := q.LockSiteTable(ctx); err != nil {
			return err
		}
		if in.RequestKey != "" {
			if _, err := q.SiteVersionByKey(ctx, &in.RequestKey); err == nil {
				return nil
			} else if !noRows(err) {
				return err
			}
		}
		before, err := heroIDs(ctx, q)
		if err != nil {
			return err
		}
		beforePhotos, err := pagePhotoUses(ctx, q)
		if err != nil {
			return err
		}
		tx := s.with(q)
		draft, has, err := tx.draft(ctx)
		if err != nil {
			return err
		}
		if !has {
			return nothingToPublish()
		}
		if int32(in.Revision) != draft.row.Revision { //nolint:gosec // revisions are small
			return staleProblem(int(draft.row.Revision))
		}
		flatDraft, err := tx.flat(ctx, draft)
		if err != nil {
			return err
		}
		items, err := tx.readinessOf(ctx, draft, flatDraft)
		if err != nil {
			return err
		}
		for _, it := range items {
			if it.Level == levelRequired {
				return &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "NOT_READY", Message: "Finish the items below before publishing.", Items: items}
			}
		}
		pub, hasPub, err := tx.published(ctx)
		if err != nil {
			return err
		}
		// Publishing a moved store design switch is for owners and admins too, so a draft left at the new store is
		// never put live by someone else's typo fix.
		live := map[string]any{}
		if hasPub {
			live = pub.payload
		}
		if err := designAllowed(actor, live, map[string]any{"design": designOf(draft.payload)}); err != nil {
			return err
		}
		if err := seasonAllowed(actor, live, map[string]any{"season": seasonOf(draft.payload)}); err != nil {
			return err
		}
		if err := womenAllowed(actor, live, map[string]any{"women": draft.payload["women"]}); err != nil {
			return err
		}
		if hasPub {
			flatPub, err := tx.flat(ctx, pub)
			if err != nil {
				return err
			}
			if sameFlat(flatDraft, flatPub) {
				return nothingToPublish()
			}
		}
		payload, err := tx.livePayload(ctx, draft)
		if err != nil {
			return err
		}
		if err := q.ArchiveSitePublished(ctx); err != nil {
			return err
		}
		err = q.PublishSiteDraft(ctx, dbq.PublishSiteDraftParams{
			Payload: mustJSON(payload), PublishedBy: nilIfEmpty(actor.ID), PublishedByName: &actor.Name, Note: nilIfEmpty(note), RequestKey: nilIfEmpty(in.RequestKey),
		})
		if err != nil {
			return fmt.Errorf("publish site: %w", err)
		}
		number = draft.row.Version
		after, err := heroIDs(ctx, q)
		if err != nil {
			return err
		}
		if err := syncHero(ctx, q, before, after); err != nil {
			return err
		}
		if err := syncPagePhotos(ctx, q, beforePhotos); err != nil {
			return err
		}
		if queued, err = outbox.Enqueue(ctx, q, outbox.Event{
			Name: outbox.SitePublished, Entity: outbox.EntitySite, EntityID: "site", Version: int(number), Tags: outbox.SiteTags(), ActorID: actor.ID,
		}); err != nil {
			return err
		}
		prev := map[string]any{}
		if hasPub {
			prev, _ = tx.flat(ctx, pub)
		}
		after2 := map[string]any{"version": number, "fields": changedFields(prev, flatDraft)}
		if note != "" {
			after2["note"] = note
		}
		before2 := map[string]any{}
		if was, now := seasonMoved(live, draft.payload); was != nil {
			before2["season"], after2["season"] = was, now // who turned a season on, and from what
		}
		if was, now := womenMoved(live, draft.payload); was != nil {
			before2["women"], after2["women"] = was, now // who opened or closed the women's side
		}
		return record(ctx, q, actor, audit.ActionSitePublished, "home", before2, after2)
	})
	if err != nil {
		return nil, err
	}
	if queued != "" {
		s.out.Dispatch(ctx, []string{queued})
	}
	if number > 0 {
		slog.InfoContext(ctx, fmt.Sprintf("Site published by %s: version %d", actor.Name, number))
	}
	// The publish is saved and the store told; the answer reads the site on its own clock, so a slow database or
	// store call before it never reports a finished publish as failed (seen on 18 Dec 2026).
	read, cancel := context.WithTimeout(context.WithoutCancel(ctx), dbTimeout)
	defer cancel()
	return s.Get(read)
}

// livePayload is the draft's document with the photograph in the shape the store reads, and the address of every
// photograph of the pages filled in again.
func (s *Service) livePayload(ctx context.Context, d document) (map[string]any, error) {
	home := map[string]any{}
	for k, v := range d.home() {
		home[k] = v
	}
	delete(home, "hero")
	if id := d.heroAsset(); id != "" {
		a, err := s.q.SiteHeroAsset(ctx, id)
		if err != nil {
			return nil, &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "MEDIA_UNUSABLE", Message: "That photograph is not in the library any more."}
		}
		hero, err := heroFromAsset(s.mediaBase, a.Variants, a.AltText, d.focus())
		if err != nil {
			return nil, &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "MEDIA_UNUSABLE", Message: "That photograph has no public address yet."}
		}
		home["hero"] = hero
	}
	out := withHome(d.payload, home)
	if raw, ok := d.payload["pages"]; ok {
		pages, err := s.bakedPages(ctx, raw, true)
		if err != nil {
			return nil, err
		}
		out["pages"] = pages
	}
	return out, nil
}

// ---- history -------------------------------------------------------------------------------------------

// ListVersions returns one page of the published and archived versions, newest first.
func (s *Service) ListVersions(ctx context.Context, page, size int) ([]VersionItem, int64, error) {
	rows, err := s.q.ListSiteVersions(ctx, dbq.ListSiteVersionsParams{PageSize: int32(size), PageOffset: int32((page - 1) * size)}) //nolint:gosec // bounded by the handler
	if err != nil {
		return nil, 0, fmt.Errorf("list site versions: %w", err)
	}
	var total int64
	items := make([]VersionItem, 0, len(rows))
	for _, r := range rows {
		total = r.TotalRows
		item := VersionItem{
			Version: int(r.Version), Action: "publish", Status: r.Status, PublishedAt: r.PublishedAt, CreatedAt: r.PublishedAt, IsLive: r.Status == "published",
		}
		if r.Note != nil {
			item.Note = *r.Note
		}
		if r.PublishedByName != nil {
			item.PublishedByName = *r.PublishedByName
		}
		if r.RestoredFrom != nil {
			n := int(*r.RestoredFrom)
			item.RestoredFrom = &n
		}
		items = append(items, item)
	}
	return items, total, nil
}

// VersionDetail is one stored version with its flat fields.
type VersionDetail struct {
	Version         int            `json:"version"`
	Snapshot        map[string]any `json:"snapshot"`
	PublishedByName string         `json:"published_by_name"`
	CreatedAt       *time.Time     `json:"created_at"`
}

// GetVersion returns one stored version.
func (s *Service) GetVersion(ctx context.Context, n int) (*VersionDetail, error) {
	row, err := s.q.GetSiteVersion(ctx, int32(n)) //nolint:gosec // checked by the handler
	if noRows(err) {
		return nil, versionNotFound()
	}
	if err != nil {
		return nil, err
	}
	d, err := decode(row)
	if err != nil {
		return nil, err
	}
	flat, err := s.flat(ctx, d)
	if err != nil {
		return nil, err
	}
	out := &VersionDetail{Version: n, Snapshot: flat, CreatedAt: row.PublishedAt}
	if row.PublishedByName != nil {
		out.PublishedByName = *row.PublishedByName
	}
	return out, nil
}

// DiffOut is the answer of a diff between two sides.
type DiffOut struct {
	FromLabel string `json:"from_label"`
	ToLabel   string `json:"to_label"`
	publish.Result
}

func (s *Service) side(ctx context.Context, which string) (map[string]any, string, error) {
	switch which {
	case "live":
		d, ok, err := s.published(ctx)
		if err != nil || !ok {
			return map[string]any{}, "Live", err
		}
		flat, err := s.flat(ctx, d)
		return flat, "Live", err
	case "draft":
		d, ok, err := s.draft(ctx)
		if err != nil {
			return nil, "", err
		}
		if !ok {
			return s.side(ctx, "live")
		}
		flat, err := s.flat(ctx, d)
		return flat, "Your changes", err
	}
	n, err := strconv.Atoi(which)
	if err != nil || n < 1 {
		return nil, "", versionNotFound()
	}
	v, err := s.GetVersion(ctx, n)
	if err != nil {
		return nil, "", err
	}
	return v.Snapshot, "Version " + which, nil
}

// Diff compares two sides: a version number, live or draft. from defaults to live and to defaults to draft.
func (s *Service) Diff(ctx context.Context, from, to string) (*DiffOut, error) {
	if from == "" {
		from = "live"
	}
	if to == "" {
		to = "draft"
	}
	a, fl, err := s.side(ctx, from)
	if err != nil {
		return nil, err
	}
	b, tl, err := s.side(ctx, to)
	if err != nil {
		return nil, err
	}
	res := publish.Diff(append(append(slices.Clone(publish.SiteFields), emailFields()...), pageFields(a, b)...), a, b)
	if err := s.addThumbs(ctx, &res); err != nil {
		return nil, err
	}
	if from == to {
		res = publish.Result{Changes: []publish.Change{}, UnchangedCount: len(publish.SiteFields) + len(emailFields())}
	}
	return &DiffOut{FromLabel: fl, ToLabel: tl, Result: res}, nil
}

// Restore loads version n into a new working draft. An existing draft is replaced only when replaceDraft is
// true, otherwise it answers 409 DRAFT_EXISTS. A photograph that is gone is left out and reported.
func (s *Service) Restore(ctx context.Context, actor Actor, n int, replaceDraft bool) (*RestoreResult, error) {
	var skipped []Skipped
	err := s.inTx(ctx, func(q *dbq.Queries) error {
		if err := q.LockSiteTable(ctx); err != nil {
			return err
		}
		tx := s.with(q)
		row, err := q.GetSiteVersion(ctx, int32(n)) //nolint:gosec // checked by the handler
		if noRows(err) {
			return versionNotFound()
		}
		if err != nil {
			return err
		}
		old, err := decode(row)
		if err != nil {
			return err
		}
		_, has, err := tx.draft(ctx)
		if err != nil {
			return err
		}
		if has && !replaceDraft {
			return problem(http.StatusConflict, "DRAFT_EXISTS", "There is a draft already. Replace it or publish it first.")
		}
		before, err := heroIDs(ctx, q)
		if err != nil {
			return err
		}
		beforePhotos, err := pagePhotoUses(ctx, q)
		if err != nil {
			return err
		}
		if has {
			if _, err := q.DiscardSiteDraft(ctx); err != nil {
				return err
			}
		}
		base, err := tx.baseDocument(ctx)
		if err != nil {
			return err
		}
		home := map[string]any{}
		for k, v := range old.home() {
			home[k] = v
		}
		delete(home, "hero")
		meta := map[string]any{}
		if id := old.heroAsset(); id != "" {
			if a, err := q.SiteHeroAsset(ctx, id); err == nil && a.ID != "" && heroReady(ctx, q, id) {
				meta["hero_asset_id"], meta["hero_focus"] = id, old.meta["hero_focus"]
			} else {
				skipped = append(skipped, Skipped{Field: "hero_asset_id", Reason: "The photograph is not in the library any more, so it was left out."})
			}
		}
		oldPayload, gone, err := restorePagePhotos(ctx, q, old.payload)
		if err != nil {
			return err
		}
		skipped = append(skipped, gone...)
		from := int32(n) //nolint:gosec // checked by the handler
		if _, err := q.InsertSiteDraft(ctx, dbq.InsertSiteDraftParams{
			Payload: mustJSON(restoredPayload(base, home, oldPayload)), EditorMeta: mustJSON(meta), CreatedBy: nilIfEmpty(actor.ID), RestoredFrom: &from,
		}); err != nil {
			return fmt.Errorf("restore site: %w", err)
		}
		after, err := heroIDs(ctx, q)
		if err != nil {
			return err
		}
		if err := syncHero(ctx, q, before, after); err != nil {
			return err
		}
		if err := syncPagePhotos(ctx, q, beforePhotos); err != nil {
			return err
		}
		fields := make([]string, 0, len(skipped))
		for _, sk := range skipped {
			fields = append(fields, sk.Field)
		}
		return record(ctx, q, actor, audit.ActionSiteRestored, "home", nil, map[string]any{"from_version": n, "skipped": fields})
	})
	if err != nil {
		return nil, err
	}
	v, err := s.Get(ctx)
	if err != nil {
		return nil, err
	}
	if skipped == nil {
		skipped = []Skipped{}
	}
	return &RestoreResult{Site: v, Skipped: skipped}, nil
}

// heroReady reports whether a photograph is ready and not in the trash.
func heroReady(ctx context.Context, q *dbq.Queries, id string) bool {
	rows, err := q.ListImageAssets(ctx, []string{id})
	return err == nil && len(rows) == 1 && rows[0].Status == "ready" && rows[0].DeletedAt == nil
}

// addThumbs puts a thumbnail address on every picture of a diff.
func (s *Service) addThumbs(ctx context.Context, res *publish.Result) error {
	var ids []string
	for _, c := range res.Changes {
		if c.Images == nil {
			continue
		}
		for _, list := range [][]publish.ImageRef{c.Images.Added, c.Images.Removed, c.Images.Moved} {
			for _, r := range list {
				ids = append(ids, r.AssetID)
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := s.q.ListImageAssets(ctx, ids)
	if err != nil {
		return err
	}
	thumbs := map[string]string{}
	for _, r := range rows {
		thumbs[r.ID] = previewURL(s.mediaBase, r.Variants)
	}
	for _, c := range res.Changes {
		if c.Images == nil {
			continue
		}
		for _, list := range [][]publish.ImageRef{c.Images.Added, c.Images.Removed, c.Images.Moved} {
			for i := range list {
				list[i].ThumbURL = thumbs[list[i].AssetID]
			}
		}
	}
	return nil
}

// restoredPayload is the current document with the home, the footer, the announcement bar, the menu and the pages of an old
// version put back. A version from before the footer was edited here keeps today's footer. The store mode is never
// restored: bringing back old words must not open or close the live store.
func restoredPayload(base, home, old map[string]any) map[string]any {
	out := withHome(base, home)
	if f, ok := old["footer"]; ok {
		out["footer"] = f
	}
	if a, ok := old["announcement"]; ok {
		out["announcement"] = a
	}
	for _, k := range []string{"notice", "notify", "checkout", "frame", "app", "nav", "brand", "contact", "fonts", "theme", "emails", "seo", "redirects", "pages"} {
		if v, ok := old[k]; ok {
			out[k] = v
		}
	}
	// A version from before the women's side keeps today's front page of hers.
	if p, ok := old["pages"].(map[string]any); ok && p["women"] == nil {
		p = maps.Clone(p)
		p["women"] = pagesMap(pagesOf(base))["women"]
		out["pages"] = p
	}
	if o, ok := old["season"].(map[string]any); ok {
		s := seasonOf(base) // only the words come back, never a look or its dates
		was := seasonOf(old)
		s.Words = was.Words
		if _, ok := o["words_women"]; ok { // a version from before her lights keeps her words of today
			s.WordsWomen = was.WordsWomen
		}
		out["season"] = s
	}
	if _, ok := old["women"]; ok {
		w, was := womenOf(old), womenOf(base) // her menu and words come back; who sees her side never moves
		w.State, w.Wall = was.State, was.Wall
		v, _ := checkWomen(w)
		out["women"] = v
	}
	// A version from before the new store's highlight keeps today's, as a version from before the greys keeps those.
	if t, ok := out["theme"].(map[string]any); ok {
		theme := maps.Clone(t)
		keepAccent(base, map[string]any{"theme": theme})
		out["theme"] = theme
	}
	return out
}
