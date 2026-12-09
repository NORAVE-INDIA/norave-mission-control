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
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/outbox"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/publish"
)

// Actor is the signed in person behind a change.
type Actor struct {
	ID   string
	Name string
	Role string // empty for the System actor
}

// Service holds the catalog editing rules. It keeps no state, so two servers can run side by side.
type Service struct {
	db        auth.DB
	q         *dbq.Queries
	mediaBase string
	now       func() time.Time
	out       *outbox.Dispatcher // sends the store calls after a commit; nil means they stay queued
	models    Models             // checks and stores 3D models; nil when media storage is not set up
	// cutouts reads an older photo as a cut-out once, for the lookbook check; nil when media storage is not set up.
	cutouts func(ctx context.Context, assetID string) error
	// labels draws barcode stickers as a PDF (S17c); nil until app.go hands the drawing in.
	labels LabelPrinter
	// lists prints a list as a PDF or Markdown (a batch's codes); nil until app.go hands it in.
	lists ListPrinter
	// withTest counts test orders in a code's uses and sales, everywhere but production (Phase 7e), as the dots do.
	withTest bool
	// codeMail tells a shopper of a code just kept for them; nil until app.go hands it in.
	codeMail CodeMailer
}

// WithTestOrders counts test orders in a code's uses and sales; app.go sets it everywhere but production.
func (s *Service) WithTestOrders(on bool) *Service {
	s.withTest = on
	return s
}

// WithOutbox sets the dispatcher that sends store calls right after a change is committed.
func (s *Service) WithOutbox(d *outbox.Dispatcher) *Service {
	s.out = d
	return s
}

// with returns the service reading and writing through q, usually the queries of an open transaction, so a
// read inside a change sees the change.
func (s *Service) with(q *dbq.Queries) *Service {
	c := *s
	c.q = q
	return &c
}

// dispatch sends the store calls a committed change has queued. It never fails the request.
func (s *Service) dispatch(ctx context.Context, ids []string) {
	if len(ids) > 0 {
		s.out.Dispatch(ctx, ids)
	}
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
	return problem(http.StatusConflict, "NOT_DRAFT", "Unpublish it first.")
}

func archivedProblem() *httpapi.Problem {
	return problem(http.StatusConflict, "ARCHIVED", "Unarchive it to edit.")
}

func badTransition(state string) *httpapi.Problem {
	return problem(http.StatusConflict, "BAD_TRANSITION", "That cannot be done from "+state+".")
}

func nothingToPublish() *httpapi.Problem {
	return problem(http.StatusConflict, "NOTHING_TO_PUBLISH", "There are no changes to publish.")
}

func versionNotFound() *httpapi.Problem {
	return problem(http.StatusNotFound, "VERSION_NOT_FOUND", "That version was not found.")
}

func tooLarge() *httpapi.Problem {
	return problem(http.StatusUnprocessableEntity, "TOO_LARGE", "This is too large to keep as a version. Shorten the text.")
}

func priceRequired() *httpapi.Problem {
	return &httpapi.Problem{
		Status: http.StatusUnprocessableEntity, Code: "PRICE_REQUIRED", Message: "A live product needs a price for the new sizes.",
		Fields: map[string]string{"price_paise": "Enter the price and the MRP.", "mrp_paise": "Enter the MRP."},
	}
}

// notReady is the answer to publishing something that still misses a required item.
func notReady(items []ReadinessItem) *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "NOT_READY", Message: "Finish the items below before publishing.", Items: items}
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

// lockProduct locks the product row. A product that is missing or in the trash is not found.
func lockProduct(ctx context.Context, q *dbq.Queries, id string) (dbq.CatalogProduct, error) {
	if !auth.IsUUID(id) {
		return dbq.CatalogProduct{}, notFound("product")
	}
	p, err := q.LockProduct(ctx, id)
	if noRows(err) || (err == nil && p.DeletedAt != nil) {
		return dbq.CatalogProduct{}, notFound("product")
	}
	return p, err
}

// lockEditableProduct locks a product that can be changed: a draft, or a live one (whose content changes go to
// its working copy). An archived product is refused.
func lockEditableProduct(ctx context.Context, q *dbq.Queries, id string) (dbq.CatalogProduct, error) {
	p, err := lockProduct(ctx, q, id)
	if err != nil {
		return dbq.CatalogProduct{}, err
	}
	if p.Status == publish.Archived {
		return dbq.CatalogProduct{}, archivedProblem()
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
func (s *Service) imageURL(raw []byte, want int) string { return ImageURL(s.mediaBase, raw, want) }

// ImageURL is the public address of a media asset's uncropped picture closest to the width, or "" when there is none
// or the media base address is not set. Other screens that show a product photo (Demand) use it too.
func ImageURL(base string, raw []byte, want int) string {
	key := pickOrig(raw, want)
	if key == "" || base == "" {
		return ""
	}
	return media.PublicURL(base, key)
}

func (s *Service) imageURLPtr(raw []byte, want int) *string { //nolint:unparam // the width stays at the call site, like imageURL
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
