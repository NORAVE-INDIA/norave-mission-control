package catalog

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/publish"
)

// VersionItem is one line of the version history.
type VersionItem struct {
	Version         int       `json:"version"`
	Action          string    `json:"action"`
	Note            string    `json:"note"`
	PublishedByName string    `json:"published_by_name"`
	CreatedAt       time.Time `json:"created_at"`
	RestoredFrom    *int      `json:"restored_from"`
	IsLive          bool      `json:"is_live"`
}

// VersionList is one page of the history, newest first.
type VersionList struct {
	Items []VersionItem `json:"items"`
	Total int64         `json:"total"`
}

// VersionDetail is one stored version.
type VersionDetail struct {
	Version         int            `json:"version"`
	Snapshot        map[string]any `json:"snapshot"`
	PublishedByName string         `json:"published_by_name"`
	CreatedAt       time.Time      `json:"created_at"`
}

// DiffOut is the answer of a diff between two sides.
type DiffOut struct {
	FromLabel string `json:"from_label"`
	ToLabel   string `json:"to_label"`
	publish.Result
}

// Skipped is something a restore could not bring back, and why.
type Skipped struct {
	Field  string `json:"field"`
	Reason string `json:"reason"`
}

// publishState reads the status and published number of a product or collection.
func (s *Service) publishState(ctx context.Context, entity, id string) (status string, published int32, err error) {
	if !auth.IsUUID(id) {
		return "", 0, notFound(entity)
	}
	if entity == entityProduct {
		r, err := s.q.GetProduct(ctx, id)
		if noRows(err) {
			return "", 0, notFound(entity)
		}
		return r.Status, r.PublishedVersion, err
	}
	r, err := s.q.GetCollection(ctx, id)
	if noRows(err) {
		return "", 0, notFound(entity)
	}
	return r.Status, r.PublishedVersion, err
}

// ListVersions returns one page of the history of a product or collection.
func (s *Service) ListVersions(ctx context.Context, entity, id string, page, size int) (VersionList, error) {
	status, published, err := s.publishState(ctx, entity, id)
	if err != nil {
		return VersionList{}, err
	}
	rows, err := s.q.ListPublishVersions(ctx, dbq.ListPublishVersionsParams{
		Entity: entity, EntityID: id, PageSize: int32(size), PageOffset: int32((page - 1) * size), //nolint:gosec // bounded by the handler
	})
	if err != nil {
		return VersionList{}, fmt.Errorf("list versions: %w", err)
	}
	out := VersionList{Items: make([]VersionItem, 0, len(rows))}
	for _, r := range rows {
		out.Total = r.TotalRows
		item := VersionItem{
			Version: int(r.Version), Action: r.Action, Note: deref(r.Note), PublishedByName: r.PublishedByName, CreatedAt: r.CreatedAt.UTC(),
			IsLive: status == publish.Active && r.Version == published,
		}
		if r.RestoredFrom != nil {
			n := int(*r.RestoredFrom)
			item.RestoredFrom = &n
		}
		out.Items = append(out.Items, item)
	}
	if len(rows) == 0 && page > 1 {
		n, err := s.q.ListPublishVersions(ctx, dbq.ListPublishVersionsParams{Entity: entity, EntityID: id, PageSize: 1})
		if err == nil && len(n) > 0 {
			out.Total = n[0].TotalRows
		}
	}
	return out, nil
}

// GetVersion returns one stored version.
func (s *Service) GetVersion(ctx context.Context, entity, id string, n int) (*VersionDetail, error) {
	if _, _, err := s.publishState(ctx, entity, id); err != nil {
		return nil, err
	}
	v, snap, err := s.loadVersion(ctx, entity, id, n)
	if err != nil {
		return nil, err
	}
	return &VersionDetail{Version: int(v.Version), Snapshot: snap, PublishedByName: v.PublishedByName, CreatedAt: v.CreatedAt.UTC()}, nil
}

// side reads one side of a diff: a version number, live or draft.
func (s *Service) side(ctx context.Context, entity, id, which string) (map[string]any, string, error) {
	switch which {
	case "live":
		snap, err := s.entitySnapshot(ctx, entity, id, false)
		return snap, "Live", err
	case "draft":
		snap, err := s.entitySnapshot(ctx, entity, id, true)
		return snap, "Your changes", err
	}
	n, err := strconv.Atoi(which)
	if err != nil || n < 1 {
		return nil, "", versionNotFound()
	}
	_, snap, err := s.loadVersion(ctx, entity, id, n)
	return snap, "Version " + which, err
}

func (s *Service) entitySnapshot(ctx context.Context, entity, id string, merge bool) (map[string]any, error) {
	if entity == entityProduct {
		return s.contentSnapshot(ctx, id, merge)
	}
	return s.collectionContent(ctx, id, merge)
}

// Diff compares two sides of a product or collection. from defaults to live and to defaults to draft.
func (s *Service) Diff(ctx context.Context, entity, id, from, to string) (*DiffOut, error) {
	if _, _, err := s.publishState(ctx, entity, id); err != nil {
		return nil, err
	}
	if from == "" {
		from = "live"
	}
	if to == "" {
		to = "draft"
	}
	a, fromLabel, err := s.side(ctx, entity, id, from)
	if err != nil {
		return nil, err
	}
	b, toLabel, err := s.side(ctx, entity, id, to)
	if err != nil {
		return nil, err
	}
	fields := publish.ProductFields
	if entity == entityCollection {
		fields = publish.CollectionFields
	}
	res := publish.Diff(fields, a, b)
	if from == to {
		res = publish.Result{Changes: []publish.Change{}, UnchangedCount: len(fields)}
	}
	if err := s.addThumbs(ctx, &res); err != nil {
		return nil, err
	}
	return &DiffOut{FromLabel: fromLabel, ToLabel: toLabel, Result: res}, nil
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
		thumbs[r.ID] = s.imageURL(r.Variants, 320)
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
