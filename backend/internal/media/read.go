package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media/process"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Sorts and views the library list accepts.
const (
	SortNewest  = "newest"
	SortOldest  = "oldest"
	SortName    = "name"
	ViewLibrary = "library"
	ViewTrash   = "trash"
)

// ListQuery is a page of the library.
type ListQuery struct {
	Page int
	Size int
	Q    string
	Sort string
	View string
}

// ListResult is one page.
type ListResult struct {
	Items []Summary `json:"items"`
	Total int64     `json:"total"`
	Page  int       `json:"page"`
	Size  int       `json:"size"`
}

// likeEscape makes text safe inside an ILIKE pattern.
func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func decodeVariants(raw []byte) []VariantInfo {
	var out []VariantInfo
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

func decodeCrops(raw []byte) map[string]process.Crop {
	out := map[string]process.Crop{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

// thumbKey is the small square-ish picture for the grid: the original shape at
// 320 wide, or the smallest original shape there is.
func thumbKey(vs []VariantInfo) string {
	best := ""
	bestWidth := 0
	for _, v := range vs {
		if v.Ratio != process.RatioOrig {
			continue
		}
		if v.Width == 320 {
			return v.Key
		}
		if best == "" || v.Width < bestWidth {
			best, bestWidth = v.Key, v.Width
		}
	}
	return best
}

func (s *Service) url(key string) string { return PublicURL(s.set.PublicBaseURL, key) }

func intPtr(v *int32) *int {
	if v == nil {
		return nil
	}
	n := int(*v)
	return &n
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := t.UTC()
	return &v
}

func (s *Service) summary(r summaryRow) Summary {
	out := Summary{
		ID: r.id, AltText: r.alt, OriginalFilename: r.filename, Width: intPtr(r.width), Height: intPtr(r.height),
		Bytes: r.bytes, ContentType: r.contentType, CreatedAt: r.createdAt.UTC(), UploadedByName: r.uploadedBy,
		DeletedAt: utcPtr(r.deletedAt), UsageCount: r.usageCount,
	}
	if key := thumbKey(r.variants); key != "" {
		u := s.url(key)
		out.ThumbURL = &u
	}
	return out
}

// summaryRow is what every list and detail row shares.
type summaryRow struct {
	id, alt, filename, uploadedBy string
	width, height                 *int32
	bytes                         *int64
	contentType                   *string
	createdAt                     time.Time
	deletedAt                     *time.Time
	usageCount                    int
	variants                      []VariantInfo
}

// List returns one page of the library or the trash.
func (s *Service) List(ctx context.Context, q ListQuery) (ListResult, error) {
	var search *string
	if t := strings.TrimSpace(q.Q); t != "" {
		e := likeEscape(t)
		search = &e
	}
	trashed := q.View == ViewTrash
	offset := int32((q.Page - 1) * q.Size) //nolint:gosec // page and size are bounded by the handler
	size := int32(q.Size)                  //nolint:gosec // one of 24, 48 or 96
	total, err := s.q.CountMedia(ctx, dbq.CountMediaParams{Trashed: trashed, Q: search})
	if err != nil {
		return ListResult{}, fmt.Errorf("count media: %w", err)
	}
	rows, err := s.listRows(ctx, q.Sort, trashed, search, size, offset)
	if err != nil {
		return ListResult{}, err
	}
	items := make([]Summary, 0, len(rows))
	for _, r := range rows {
		items = append(items, s.summary(r))
	}
	return ListResult{Items: items, Total: total, Page: q.Page, Size: q.Size}, nil
}

func (s *Service) listRows(ctx context.Context, sort string, trashed bool, search *string, size, offset int32) ([]summaryRow, error) {
	var out []summaryRow
	add := func(id, alt, filename string, w, h *int32, bytes *int64, ct *string, created time.Time, by string, variants []byte, deleted *time.Time, usage int32) {
		out = append(out, summaryRow{
			id: id, alt: alt, filename: filename, width: w, height: h, bytes: bytes, contentType: ct, createdAt: created,
			uploadedBy: by, deletedAt: deleted, usageCount: int(usage), variants: decodeVariants(variants),
		})
	}
	switch sort {
	case SortOldest:
		rows, err := s.q.ListMediaOldest(ctx, dbq.ListMediaOldestParams{Trashed: trashed, Q: search, PageSize: size, PageOffset: offset})
		if err != nil {
			return nil, fmt.Errorf("list media: %w", err)
		}
		for _, r := range rows {
			add(r.ID, r.AltText, r.OriginalFilename, r.Width, r.Height, r.Bytes, r.ContentType, r.CreatedAt, r.UploadedByName, r.Variants, r.DeletedAt, r.UsageCount)
		}
	case SortName:
		rows, err := s.q.ListMediaByName(ctx, dbq.ListMediaByNameParams{Trashed: trashed, Q: search, PageSize: size, PageOffset: offset})
		if err != nil {
			return nil, fmt.Errorf("list media: %w", err)
		}
		for _, r := range rows {
			add(r.ID, r.AltText, r.OriginalFilename, r.Width, r.Height, r.Bytes, r.ContentType, r.CreatedAt, r.UploadedByName, r.Variants, r.DeletedAt, r.UsageCount)
		}
	default:
		rows, err := s.q.ListMediaNewest(ctx, dbq.ListMediaNewestParams{Trashed: trashed, Q: search, PageSize: size, PageOffset: offset})
		if err != nil {
			return nil, fmt.Errorf("list media: %w", err)
		}
		for _, r := range rows {
			add(r.ID, r.AltText, r.OriginalFilename, r.Width, r.Height, r.Bytes, r.ContentType, r.CreatedAt, r.UploadedByName, r.Variants, r.DeletedAt, r.UsageCount)
		}
	}
	return out, nil
}

// Get returns the full picture of one image.
func (s *Service) Get(ctx context.Context, id string) (*Asset, error) { return s.asset(ctx, id) }

func (s *Service) asset(ctx context.Context, id string) (*Asset, error) {
	r, err := s.q.GetMediaAsset(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound()
	}
	if err != nil {
		return nil, fmt.Errorf("read media: %w", err)
	}
	usages, err := s.q.ListMediaUsages(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("read media usages: %w", err)
	}
	infos := decodeVariants(r.Variants)
	a := &Asset{
		Summary: s.summary(summaryRow{
			id: r.ID, alt: r.AltText, filename: r.OriginalFilename, uploadedBy: r.UploadedByName, width: r.Width, height: r.Height,
			bytes: r.Bytes, contentType: r.ContentType, createdAt: r.CreatedAt, deletedAt: r.DeletedAt,
			usageCount: int(r.UsageCount), variants: infos,
		}),
		Status: r.Status, FailureReason: r.FailureReason, Crops: decodeCrops(r.Crops),
		Variants: make([]VariantView, 0, len(infos)), Usages: make([]UsageView, 0, len(usages)),
	}
	for _, v := range infos {
		a.Variants = append(a.Variants, VariantView{Ratio: v.Ratio, Width: v.Width, Height: v.Height, Bytes: v.Bytes, URL: s.url(v.Key)})
	}
	if r.ShareKey != nil && *r.ShareKey != "" {
		u := s.url(*r.ShareKey)
		a.ShareURL = &u
	}
	for _, u := range usages {
		a.Usages = append(a.Usages, UsageView(u))
	}
	return a, nil
}

// Picture is an image as a person sees it, for describing it with AI (E8c): the person's own waiting upload, else a
// saved picture. A photo that is gone, failed or someone else's waiting upload answers not found.
func (s *Service) Picture(ctx context.Context, staffID, id string) (image.Image, error) {
	if s == nil {
		return nil, problem(http.StatusServiceUnavailable, "MEDIA_NOT_CONFIGURED", "Media storage is not set up yet.")
	}
	if !auth.IsUUID(id) {
		return nil, notFound()
	}
	row, err := s.q.GetMediaAsset(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.DeletedAt != nil) {
		return nil, notFound()
	}
	if err != nil {
		return nil, fmt.Errorf("read media: %w", err)
	}
	switch row.Status {
	case "ready":
		v, ok := lookSize(decodeVariants(row.Variants))
		if !ok {
			return s.recutSource(ctx, row)
		}
		data, err := s.store.Get(ctx, s.set.PublicBucket, v.Key, maxStored)
		if err != nil {
			return nil, s.storageError(ctx, err)
		}
		return process.DecodeStored(data)
	case "pending":
		if row.UploadedBy == nil || *row.UploadedBy != staffID {
			return nil, notFound()
		}
		data, err := s.store.Get(ctx, s.set.PrivateBucket, QuarantineKey(id), process.MaxBytes)
		if errors.Is(err, errNotFound) || errors.Is(err, errTooLarge) {
			return nil, notFound()
		}
		if err != nil {
			return nil, s.storageError(ctx, err)
		}
		img, err := process.Decode(data)
		if err != nil {
			return nil, problem(http.StatusUnprocessableEntity, "UNREADABLE", "This photo could not be read. Describe it yourself.")
		}
		return img, nil
	}
	return nil, notFound()
}

// lookSide is the longest side a picture needs for describing it; the AI is sent it at most this size.
const lookSide = 768

// lookSize is the smallest stored copy of the whole picture that is still at least lookSide on its longest side, else the
// largest, so describing a photo never reads its full size master.
func lookSize(vs []VariantInfo) (VariantInfo, bool) {
	var best VariantInfo
	found := false
	for _, v := range vs {
		if v.Ratio != process.RatioOrig {
			continue
		}
		big, bestBig := max(v.Width, v.Height) >= lookSide, max(best.Width, best.Height) >= lookSide
		if !found || (big && (!bestBig || v.Width < best.Width)) || (!big && !bestBig && v.Width > best.Width) {
			best, found = v, true
		}
	}
	return best, found
}
