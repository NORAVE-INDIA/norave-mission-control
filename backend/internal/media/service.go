package media

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media/process"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// slots is the process wide limit on images being processed at once. Decoding
// a large photo takes a lot of memory, so only a couple run together.
var slots = make(chan struct{}, MaxProcessing)

// shaIndex is the unique index that keeps one live copy of every image.
const shaIndex = "media_assets_sha256_live_key"

// Service holds the media library rules.
type Service struct {
	db       auth.DB
	q        *dbq.Queries
	store    Store
	set      Settings
	now      func() time.Time
	inflight sync.Map // asset id -> struct{}, one processing run per image
}

// NewService builds the service. now is time.Now outside tests.
func NewService(d auth.DB, store Store, set Settings, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	set.PublicBaseURL = strings.TrimRight(set.PublicBaseURL, "/")
	return &Service{db: d, q: dbq.New(d), store: store, set: set, now: now}
}

// detach gives follow up work (marking a failure, removing objects) a fresh
// deadline that outlives a request that has run out of time.
func detach(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
}

// cleanFilename keeps only the file's own name: no folders, no control
// characters. The name is shown to people and never used to build a key.
func cleanFilename(raw string) string {
	raw = strings.ReplaceAll(raw, "\\", "/")
	base := path.Base(strings.TrimSpace(raw))
	if base == "." || base == "/" {
		return ""
	}
	base = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, base)
	return strings.TrimSpace(strings.ToValidUTF8(base, ""))
}

// cleanAlt trims alt text and drops control characters. It returns a plain
// sentence when the text is not acceptable.
func cleanAlt(raw string) (string, string) {
	alt := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, strings.ToValidUTF8(raw, "")))
	switch n := utf8.RuneCountInString(alt); {
	case n == 0:
		return "", "Say what is in the photo, for someone who cannot see it."
	case n > process.MaxAltChars:
		return "", fmt.Sprintf("Keep this to %d characters or fewer.", process.MaxAltChars)
	}
	return alt, ""
}

func hasHEICExtension(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".heic", ".heif":
		return true
	}
	return false
}

// CreateUpload records a pending image and signs the link the browser uploads
// to. The file lands in quarantine, a private bucket nobody can read.
func (s *Service) CreateUpload(ctx context.Context, actor Actor, in UploadInput) (UploadTicket, error) {
	name := cleanFilename(in.Filename)
	if name == "" || utf8.RuneCountInString(name) > 255 {
		return UploadTicket{}, fieldProblem("filename", "Enter the file name.")
	}
	declared := strings.ToLower(strings.TrimSpace(strings.SplitN(in.ContentType, ";", 2)[0]))
	kind, ref := process.KindOfType(declared)
	if ref != nil {
		if ref == process.ErrUnsupported && hasHEICExtension(name) {
			ref = process.ErrHEIC
		}
		return UploadTicket{}, fromRefusal(ref)
	}
	if in.SizeBytes < 1 {
		return UploadTicket{}, fieldProblem("size_bytes", "The file is empty.")
	}
	if in.SizeBytes > process.MaxBytes {
		return UploadTicket{}, fromRefusal(process.ErrTooLarge)
	}

	// Leftovers of this person's own earlier uploads are ended first (the same
	// work as the cleanup job). A failure here never blocks the new upload,
	// because the limit below counts only recent unfinished uploads anyway.
	if _, err := CleanupPendingFor(ctx, s.q, s.store, s.set.PrivateBucket, s.now(), actor.ID); err != nil {
		slog.WarnContext(ctx, "could not end old unfinished uploads", "error", err)
	}

	var ticket UploadTicket
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		if err := q.LockMediaUploads(ctx, "media_upload:"+actor.ID); err != nil {
			return fmt.Errorf("lock uploads: %w", err)
		}
		pending, err := q.CountPendingMedia(ctx, dbq.CountPendingMediaParams{UploadedBy: actor.ID, Cutoff: s.now().Add(-PendingMaxAge)})
		if err != nil {
			return fmt.Errorf("count pending uploads: %w", err)
		}
		if pending >= MaxPending {
			return &httpapi.Problem{
				Status: http.StatusTooManyRequests, Code: "TOO_MANY_PENDING",
				Message: "You have too many unfinished uploads. Finish or remove some, then try again.",
			}
		}
		by := actor.ID
		row, err := q.CreateMediaAsset(ctx, dbq.CreateMediaAssetParams{
			OriginalFilename: name, DeclaredType: kind, DeclaredBytes: in.SizeBytes, UploadedBy: &by,
		})
		if err != nil {
			return fmt.Errorf("create upload: %w", err)
		}
		up, err := s.store.PresignPut(ctx, s.set.PrivateBucket, QuarantineKey(row.ID), kind, in.SizeBytes, UploadTTL, s.now())
		if err != nil {
			return err
		}
		ticket = UploadTicket{ID: row.ID, UploadURL: up.URL, Headers: up.Headers, ExpiresAt: up.Expires.UTC().Truncate(time.Second)}
		return nil
	})
	if err != nil {
		return UploadTicket{}, err
	}
	return ticket, nil
}

// uniqueSHA reports whether err is the one live copy rule being broken.
func uniqueSHA(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == shaIndex
}

func duplicate(existingID string) *httpapi.Problem {
	return &httpapi.Problem{
		Status: http.StatusConflict, Code: "DUPLICATE", Message: "This image is already in the library.",
		Fields: map[string]string{"existing_id": existingID},
	}
}

// claim marks an image as being processed by this process. It returns false
// when another request is already working on it.
func (s *Service) claim(id string) (release func(), ok bool) {
	if _, loaded := s.inflight.LoadOrStore(id, struct{}{}); loaded {
		return nil, false
	}
	return func() { s.inflight.Delete(id) }, true
}

func busyProblem() *httpapi.Problem {
	return problem(http.StatusConflict, "ALREADY_PROCESSING", "This image is already being worked on. Please wait a moment.")
}

// acquire takes one of the process wide processing slots.
func acquire(ctx context.Context) (release func(), err error) {
	select {
	case slots <- struct{}{}:
		return func() { <-slots }, nil
	case <-ctx.Done():
		return nil, problem(http.StatusServiceUnavailable, "BUSY", "Images are being processed right now. Please try again in a moment.")
	}
}

func timeoutProblem() *httpapi.Problem {
	return problem(http.StatusServiceUnavailable, "PROCESSING_TIMEOUT", "Processing this image took too long. Please try again.")
}

func storageProblem() *httpapi.Problem {
	return problem(http.StatusBadGateway, "STORAGE_FAILED", "The image could not be saved. Please try again.")
}

// record writes the audit row for a change made by actor.
func record(ctx context.Context, q *dbq.Queries, actor Actor, action, id string, before, after any) error {
	return audit.Record(ctx, q, audit.Entry{
		ActorID: actor.ID, ActorLabel: actor.Name, Action: action, Entity: audit.EntityMedia, EntityID: id,
		Before: before, After: after,
	})
}

// Private is the storage and the private bucket, for other private files kept beside the media (printed invoices).
func (s *Service) Private() (Store, string) { return s.store, s.set.PrivateBucket }
