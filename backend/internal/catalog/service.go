package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media/process"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Actor is the signed in person behind a change.
type Actor struct {
	ID   string
	Name string
}

// Service holds the catalog editing rules. It keeps no state, so two servers can run side by side.
type Service struct {
	db        auth.DB
	q         *dbq.Queries
	mediaBase string
	now       func() time.Time
}

// NewService builds the service. mediaBaseURL is the public address in front of media keys (may be empty).
// now is time.Now outside tests.
func NewService(d auth.DB, mediaBaseURL string, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{db: d, q: dbq.New(d), mediaBase: strings.TrimRight(mediaBaseURL, "/"), now: now}
}

// Answers a person can see. Codes follow the S5a spec.

func problem(status int, code, message string) *httpapi.Problem {
	return &httpapi.Problem{Status: status, Code: code, Message: message}
}

func fieldsProblem(fields map[string]string) *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Please check the highlighted fields.", Fields: fields}
}

func fieldProblem(field, message string) *httpapi.Problem {
	return fieldsProblem(map[string]string{field: message})
}

// unprocessable is a business rule that was broken (422), tied to a field.
func unprocessable(code, field, message string) *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: code, Message: message, Fields: map[string]string{field: message}}
}

// mediaProblem turns "the image cannot be used" into the answer a person sees.
func mediaProblem(err error, assetID string) error {
	if errors.Is(err, media.ErrNotUsable) {
		return &httpapi.Problem{
			Status: http.StatusUnprocessableEntity, Code: "MEDIA_UNUSABLE", Message: "One of the images is not in the library any more.",
			Fields: map[string]string{"asset_id": assetID},
		}
	}
	return err
}

func notFound(what string) *httpapi.Problem {
	return problem(http.StatusNotFound, "NOT_FOUND", "That "+what+" was not found.")
}

func notDraft() *httpapi.Problem {
	return problem(http.StatusConflict, "NOT_DRAFT", "Only a draft can be changed.")
}

func stale(current int32) *httpapi.Problem {
	return &httpapi.Problem{
		Status: http.StatusConflict, Code: "STALE_VERSION", Message: "Someone else changed this. Reload to see their changes.",
		Fields: map[string]string{"current_version": itoa(int(current))},
	}
}

func slugTaken() *httpapi.Problem {
	return &httpapi.Problem{
		Status: http.StatusConflict, Code: "SLUG_TAKEN", Message: "That web address is already used.",
		Fields: map[string]string{"slug": "That web address is already used."},
	}
}

func hasReservations() *httpapi.Problem {
	return problem(http.StatusConflict, "HAS_RESERVATIONS", "Customers have this in their carts right now. Try again in a few minutes.")
}

func itoa(n int) string { return strconv.Itoa(n) }

// uniqueOn reports whether err is a unique violation of the named constraint or index.
func uniqueOn(err error, name string) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == name
}

func noRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// inTx runs fn in one transaction with queries bound to it. A change and its audit row are all or nothing.
func (s *Service) inTx(ctx context.Context, fn func(q *dbq.Queries) error) error {
	return db.InTx(ctx, s.db, func(tx pgx.Tx) error { return fn(dbq.New(tx)) })
}

// record writes the audit row for a change. Before and after hold only what changed.
func record(ctx context.Context, q *dbq.Queries, actor Actor, action, entity, id string, before, after any) error {
	return audit.Record(ctx, q, audit.Entry{
		ActorID: actor.ID, ActorLabel: actor.Name, Action: action, Entity: entity, EntityID: id, Before: before, After: after,
	})
}

// lockDraftProduct locks the product row. A product that is missing or in the trash is not found, and one
// that is not a draft cannot be changed in S5a.
func lockDraftProduct(ctx context.Context, q *dbq.Queries, id string) (dbq.CatalogProduct, error) {
	if !auth.IsUUID(id) {
		return dbq.CatalogProduct{}, notFound("product")
	}
	p, err := q.LockProduct(ctx, id)
	if noRows(err) || (err == nil && p.DeletedAt != nil) {
		return dbq.CatalogProduct{}, notFound("product")
	}
	if err != nil {
		return dbq.CatalogProduct{}, err
	}
	if p.Status != "draft" {
		return dbq.CatalogProduct{}, notDraft()
	}
	return p, nil
}

// Images --------------------------------------------------------------------------------------------------

// pickOrig returns the key of the uncropped picture whose width is closest to want, or "".
func pickOrig(raw []byte, want int) string {
	var vs []media.VariantInfo
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &vs)
	}
	best, bestGap := "", 1<<30
	for _, v := range vs {
		if v.Ratio != process.RatioOrig {
			continue
		}
		gap := v.Width - want
		if gap < 0 {
			gap = -gap
		}
		if gap < bestGap {
			best, bestGap = v.Key, gap
		}
	}
	return best
}

// imageURL is the public address of the picture closest to the width, or "" when there is none or the
// media base address is not set.
func (s *Service) imageURL(raw []byte, want int) string {
	key := pickOrig(raw, want)
	if key == "" || s.mediaBase == "" {
		return ""
	}
	return media.PublicURL(s.mediaBase, key)
}

func (s *Service) imageURLPtr(raw []byte, want int) *string {
	if u := s.imageURL(raw, want); u != "" {
		return &u
	}
	return nil
}

// usageField is the media usage field for a picture position: 0 is the main image.
func usageField(position int) string {
	if position == 0 {
		return "main_image"
	}
	return "gallery_image"
}

func imageLabel(name string, position int) string {
	if position == 0 {
		return "Product: " + name + ", main image"
	}
	return "Product: " + name + ", gallery image " + itoa(position+1)
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := t.UTC()
	return &v
}
