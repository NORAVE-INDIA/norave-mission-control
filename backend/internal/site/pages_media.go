package site

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// The photographs of photo sections: their public address is baked in when the draft is saved and again when
// the site is published, their use is recorded so the library warns before one in use is deleted, and a restore
// leaves out the ones that are gone.

// photo is one photo section with the place it sits in: path is its field path (pages.list.1.sections.0), scope
// is "home", "women" or the page id, and title is the place in plain words.
type photo struct {
	path, scope, title string
	s                  *Section
}

// photos lists the sections that carry a photograph (photo sections, people and a story's cover), home first.
func photos(doc *PagesDoc) []photo {
	var out []photo
	for i := range doc.Home.Sections {
		if s := &doc.Home.Sections[i]; hasPhoto(*s) {
			out = append(out, photo{fmt.Sprintf("pages.home.sections.%d", i), "home", "home page", s})
		}
	}
	for i := range doc.Women.Sections {
		if s := &doc.Women.Sections[i]; hasPhoto(*s) {
			out = append(out, photo{fmt.Sprintf("pages.women.sections.%d", i), "women", "women's front page", s})
		}
	}
	for j := range doc.List {
		pg := &doc.List[j]
		for i := range pg.Sections {
			if s := &pg.Sections[i]; hasPhoto(*s) {
				out = append(out, photo{fmt.Sprintf("pages.list.%d.sections.%d", j, i), pg.ID, fmt.Sprintf("page %q", pg.Title), s})
			}
		}
		if pg.Story != nil {
			out = append(out, photo{fmt.Sprintf("pages.list.%d.story.cover", j), pg.ID, fmt.Sprintf("page %q, Journal cover", pg.Title), &pg.Story.Cover})
		}
	}
	return out
}

func mediaUnusable(field, message string) *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "MEDIA_UNUSABLE", Message: message, Fields: map[string]string{field: message}}
}

// assetRows reads the library rows of the photographs in the document, by id.
func assetRows(ctx context.Context, q *dbq.Queries, list []photo) (map[string]dbq.ListImageAssetsRow, error) {
	var ids []string
	for _, p := range list {
		if p.s.AssetID != "" {
			ids = append(ids, p.s.AssetID)
		}
	}
	out := map[string]dbq.ListImageAssetsRow{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.ListImageAssets(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.ID] = r
	}
	return out, nil
}

func usable(r dbq.ListImageAssetsRow, ok bool) bool {
	return ok && r.Status == "ready" && r.DeletedAt == nil
}

// bakeImages puts the public address on every photo section, and refuses a photograph that is not in the library
// any more (MEDIA_UNUSABLE, with the field path of the section).
func (s *Service) bakeImages(ctx context.Context, doc *PagesDoc) error {
	list := photos(doc)
	rows, err := assetRows(ctx, s.q, list)
	if err != nil {
		return err
	}
	return applyImages(list, rows, s.mediaBase)
}

// applyImages sets the public address on each photo section from the library rows, or refuses the first one
// that cannot be shown.
func applyImages(list []photo, rows map[string]dbq.ListImageAssetsRow, mediaBase string) error {
	for _, p := range list {
		p.s.Image = ""
		if p.s.AssetID == "" {
			continue
		}
		r, ok := rows[p.s.AssetID]
		if !usable(r, ok) {
			return mediaUnusable(p.path+".asset_id", "That photograph is not in the library any more.")
		}
		url := previewURL(mediaBase, r.Variants)
		if url == "" {
			return mediaUnusable(p.path+".asset_id", "That photograph has no public address yet.")
		}
		p.s.Image = url
	}
	return nil
}

// bakedPages is the pages part of a payload with every photograph address filled in. publishing also dates the
// stories going on the store for the first time.
func (s *Service) bakedPages(ctx context.Context, raw any, publishing bool) (map[string]any, error) {
	doc := pagesOf(map[string]any{"pages": raw})
	if publishing {
		dateStories(&doc, time.Now())
	}
	if err := s.bakeImages(ctx, &doc); err != nil {
		return nil, err
	}
	return pagesMap(doc), nil
}

// photoUse is one recorded use of a photograph by a photo section.
type photoUse struct {
	usage media.Usage
	path  string
}

func (u photoUse) key() string { return u.usage.AssetID + "|" + u.usage.Field }

// pagePhotoUses lists the photographs the draft and the published row use right now.
func pagePhotoUses(ctx context.Context, q *dbq.Queries) ([]photoUse, error) {
	var out []photoUse
	seen := map[string]bool{}
	for _, get := range []func(context.Context) (dbq.ContentSiteVersion, error){q.GetSiteDraft, q.GetPublishedSite} {
		d, ok, err := loadDoc(get(ctx))
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		doc := pagesOf(d.payload)
		for _, p := range photos(&doc) {
			if p.s.AssetID == "" {
				continue
			}
			u := photoUse{path: p.path + ".asset_id", usage: media.Usage{
				AssetID: p.s.AssetID, Entity: audit.EntitySite, EntityID: siteEntityID,
				Field: "page_photo:" + p.scope + ":" + p.s.ID, Label: "Site: " + p.title + ", photograph",
			}}
			if !seen[u.key()] {
				seen[u.key()] = true
				out = append(out, u)
			}
		}
	}
	return out, nil
}

// syncPagePhotos keeps the media usage in step with what the draft and the published row use now: uses that are
// gone are released and new ones recorded (a photograph that is gone or in the trash is refused).
func syncPagePhotos(ctx context.Context, q *dbq.Queries, before []photoUse) error {
	after, err := pagePhotoUses(ctx, q)
	if err != nil {
		return err
	}
	now, was := map[string]bool{}, map[string]bool{}
	for _, u := range after {
		now[u.key()] = true
	}
	for _, u := range before {
		was[u.key()] = true
		if !now[u.key()] {
			if err := media.Unuse(ctx, q, u.usage); err != nil {
				return err
			}
		}
	}
	for _, u := range after {
		if was[u.key()] {
			continue
		}
		if err := media.Use(ctx, q, u.usage); err != nil {
			if errors.Is(err, media.ErrNotUsable) {
				return mediaUnusable(u.path, "That photograph is not in the library any more.")
			}
			return err
		}
	}
	return nil
}

// restorePagePhotos returns the payload with the photographs that are gone from the library left out of its
// pages, and what it left out. A payload with no pages comes back as it is.
func restorePagePhotos(ctx context.Context, q *dbq.Queries, payload map[string]any) (map[string]any, []Skipped, error) {
	if _, ok := payload["pages"]; !ok {
		return payload, nil, nil
	}
	doc := pagesOf(payload)
	list := photos(&doc)
	rows, err := assetRows(ctx, q, list)
	if err != nil {
		return nil, nil, err
	}
	skipped := dropGone(list, rows)
	out := make(map[string]any, len(payload))
	for k, v := range payload {
		out[k] = v
	}
	out["pages"] = pagesMap(doc)
	return out, skipped, nil
}

// dropGone clears the photograph of every photo section whose asset is not usable and says what it cleared.
func dropGone(list []photo, rows map[string]dbq.ListImageAssetsRow) []Skipped {
	var skipped []Skipped
	for _, p := range list {
		if p.s.AssetID == "" {
			continue
		}
		if r, ok := rows[p.s.AssetID]; !usable(r, ok) {
			p.s.AssetID, p.s.Image = "", ""
			skipped = append(skipped, Skipped{Field: p.path + ".asset_id", Reason: "The photograph is not in the library any more, so it was left out."})
		}
	}
	return skipped
}
