package media

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"
	"golang.org/x/sync/errgroup"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media/process"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// uploadWorkers is how many pictures are written to storage at once.
const uploadWorkers = 6

// fail ends a pending upload for a stated reason: the row says failed with
// words a person can read, and the quarantined file is removed.
func (s *Service) fail(ctx context.Context, id string, p *httpapi.Problem) error {
	ctx, cancel := detach(ctx)
	defer cancel()
	reason := p.Message
	if err := s.q.MarkMediaFailed(ctx, dbq.MarkMediaFailedParams{ID: id, Reason: &reason}); err != nil {
		slog.ErrorContext(ctx, "could not mark an upload as failed", "asset_id", id, "error", err)
	}
	s.dropQuarantine(ctx, id)
	return p
}

func (s *Service) dropQuarantine(ctx context.Context, id string) {
	if err := s.store.Delete(ctx, s.set.PrivateBucket, QuarantineKey(id)); err != nil {
		slog.WarnContext(ctx, "could not remove a quarantined upload", "asset_id", id, "error", err)
	}
}

// Confirm checks the uploaded file, re-encodes it and makes the variants. The
// file is read from quarantine, decided by its bytes (never its name), and only
// pictures built from decoded pixels are kept, so no metadata survives.
func (s *Service) Confirm(ctx context.Context, actor Actor, id, altRaw string) (*Asset, error) {
	alt, msg := cleanAlt(altRaw)
	if msg != "" {
		return nil, fieldProblem("alt_text", msg)
	}
	row, err := s.q.GetMediaAsset(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (row.UploadedBy == nil || *row.UploadedBy != actor.ID)) {
		return nil, notFound()
	}
	if err != nil {
		return nil, fmt.Errorf("read upload: %w", err)
	}
	switch row.Status {
	case "ready":
		return s.asset(ctx, id)
	case "failed":
		reason := "This upload did not work. Please upload the image again."
		if row.FailureReason != nil {
			reason = *row.FailureReason
		}
		return nil, problem(http.StatusUnprocessableEntity, "UPLOAD_FAILED", reason)
	}

	release, ok := s.claim(id)
	if !ok {
		return nil, busyProblem()
	}
	defer release()

	pctx, cancel := context.WithTimeout(ctx, ProcessTimeout)
	defer cancel()
	free, err := acquire(pctx)
	if err != nil {
		return nil, err
	}
	defer free()

	data, err := s.readQuarantine(pctx, id, row.DeclaredBytes)
	if err != nil {
		return nil, err
	}
	info, ref := process.Inspect(data)
	if ref != nil {
		return nil, s.fail(ctx, id, fromRefusal(ref))
	}
	sum := sha256.Sum256(data)
	if existing, err := s.q.FindReadyMediaBySHA(pctx, dbq.FindReadyMediaBySHAParams{Sha256: sum[:], ExceptID: id}); err == nil {
		return nil, s.fail(ctx, id, duplicate(existing))
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("check for a duplicate: %w", err)
	}

	img, err := process.Decode(data)
	if err != nil {
		return nil, s.fail(ctx, id, fromRefusal(process.ErrUnreadable))
	}
	variants, err := process.Variants(pctx, img, nil)
	if err != nil {
		return nil, s.processError(err)
	}
	share, _, _, err := process.ShareJPEG(img)
	if err != nil {
		return nil, s.processError(err)
	}
	hasAlpha := process.HasAlpha(img)
	cutout := process.ReadCutout(img)
	master, err := process.MakeMaster(img, info.ContentType)
	if err != nil {
		return nil, s.processError(err)
	}
	b := img.Bounds()

	// The master goes to the private bucket first. Every exit below that does
	// not commit the image removes it again.
	masterKey := MasterKey(id, master.Ext)
	if err := s.store.Put(pctx, s.set.PrivateBucket, masterKey, master.Data, master.ContentType, ""); err != nil {
		return nil, s.storageError(pctx, err)
	}
	infos, shareKey, err := s.writeVariants(pctx, id, AttemptTag(1), variants, share)
	if err != nil {
		dctx, dcancel := detach(ctx)
		defer dcancel()
		s.dropMaster(dctx, id, masterKey)
		return nil, err
	}
	fctx, fcancel := detach(ctx)
	defer fcancel()
	finished, err := s.finishUpload(fctx, actor, id, alt, sum[:], info.ContentType, int64(len(data)), b.Dx(), b.Dy(), hasAlpha, cutout, infos, shareKey, masterKey)
	if err != nil || finished {
		// Not committed by this attempt: its own files are not referenced by anything.
		s.deleteKeys(fctx, keysOf(infos, shareKey))
	}
	if err != nil {
		s.dropMaster(fctx, id, masterKey)
		return nil, err
	}
	s.dropQuarantine(fctx, id)
	return s.asset(fctx, id)
}

// dropMaster removes a master that was saved but never committed. A master is
// named after its image, so another request may have saved the same file and
// committed the image: it is removed only while the image is not ready.
func (s *Service) dropMaster(ctx context.Context, id, key string) {
	row, err := s.q.GetMediaAsset(ctx, id)
	if err != nil || row.Status == "ready" {
		return
	}
	if err := s.store.Delete(ctx, s.set.PrivateBucket, key); err != nil {
		slog.WarnContext(ctx, "could not remove an unused master", "asset_id", id, "error", err)
	}
}

// readQuarantine fetches the uploaded file and checks it is what was announced.
func (s *Service) readQuarantine(ctx context.Context, id string, declared int64) ([]byte, error) {
	missing := problem(http.StatusUnprocessableEntity, "UPLOAD_MISSING", "We did not receive the file. Please upload it again.")
	head, err := s.store.Head(ctx, s.set.PrivateBucket, QuarantineKey(id))
	if err != nil {
		if errors.Is(err, errNotFound) {
			return nil, missing
		}
		return nil, s.storageError(ctx, err)
	}
	if head.Size > process.MaxBytes {
		return nil, s.fail(ctx, id, fromRefusal(process.ErrTooLarge))
	}
	if head.Size != declared {
		return nil, s.fail(ctx, id, problem(http.StatusUnprocessableEntity, "UPLOAD_MISMATCH",
			"The file that arrived was not the file that was announced. Please upload it again."))
	}
	data, err := s.store.Get(ctx, s.set.PrivateBucket, QuarantineKey(id), process.MaxBytes)
	switch {
	case errors.Is(err, errNotFound):
		return nil, missing
	case errors.Is(err, errTooLarge):
		return nil, s.fail(ctx, id, fromRefusal(process.ErrTooLarge))
	case err != nil:
		return nil, s.storageError(ctx, err)
	}
	return data, nil
}

// storageError turns a storage failure into a 502, or a timeout answer when
// the request ran out of time.
func (s *Service) storageError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return timeoutProblem()
	}
	slog.ErrorContext(ctx, "media storage call failed", "error", err)
	return storageProblem()
}

func (s *Service) processError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return timeoutProblem()
	}
	return fmt.Errorf("process image: %w", err)
}

func keysOf(infos []VariantInfo, shareKey string) []string {
	keys := make([]string, 0, len(infos)+1)
	for _, v := range infos {
		keys = append(keys, v.Key)
	}
	if shareKey != "" {
		keys = append(keys, shareKey)
	}
	return keys
}

func (s *Service) deleteKeys(ctx context.Context, keys []string) {
	for _, k := range keys {
		if err := s.store.Delete(ctx, s.set.PublicBucket, k); err != nil {
			slog.WarnContext(ctx, "could not remove a media file", "key", k, "error", err)
		}
	}
}

// writeVariants stores every picture and the share picture in the public
// bucket under the attempt's own prefix. When any write fails, what was written is removed.
func (s *Service) writeVariants(ctx context.Context, id, tag string, vs []process.Variant, share []byte) ([]VariantInfo, string, error) {
	infos := make([]VariantInfo, len(vs))
	for i, v := range vs {
		infos[i] = VariantInfo{Ratio: v.Ratio, Width: v.Width, Height: v.Height, Key: VariantKey(id, tag, v.Ratio, v.Width), Bytes: len(v.Data), Effort: process.WebPEffort}
	}
	shareKey := ShareKey(id, tag)
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(uploadWorkers)
	for i := range vs {
		g.Go(func() error {
			return s.store.Put(gctx, s.set.PublicBucket, infos[i].Key, vs[i].Data, "image/webp", CacheControl)
		})
	}
	g.Go(func() error {
		return s.store.Put(gctx, s.set.PublicBucket, shareKey, share, "image/jpeg", CacheControl)
	})
	if err := g.Wait(); err != nil {
		cctx, cancel := detach(ctx)
		defer cancel()
		s.deleteKeys(cctx, keysOf(infos, shareKey))
		return nil, "", s.storageError(ctx, err)
	}
	return infos, shareKey, nil
}

// finishUpload makes the row ready and audits it in one transaction. finished
// is true when another request already completed this image first.
func (s *Service) finishUpload(ctx context.Context, actor Actor, id, alt string, sum []byte, contentType string, size int64, w, h int, hasAlpha bool, cutout process.Cutout, infos []VariantInfo, shareKey, masterKey string) (finished bool, err error) {
	variants, err := json.Marshal(infos)
	if err != nil {
		return false, fmt.Errorf("encode variants: %w", err)
	}
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		cur, err := q.LockMediaAsset(ctx, id)
		if err != nil {
			return fmt.Errorf("lock upload: %w", err)
		}
		switch cur.Status {
		case "ready":
			finished = true
			return nil
		case "failed":
			return problem(http.StatusUnprocessableEntity, "UPLOAD_FAILED", "This upload was ended before it finished. Please upload the image again.")
		}
		w32, h32 := int32(w), int32(h) //nolint:gosec // bounded by the 12,000 pixel side limit
		if err := q.MarkMediaReady(ctx, dbq.MarkMediaReadyParams{
			ID: id, ContentType: &contentType, Bytes: &size, Width: &w32, Height: &h32, Sha256: sum, AltText: alt,
			Variants: variants, ShareKey: &shareKey, MasterKey: &masterKey, HasAlpha: &hasAlpha,
			ClearCorners: &cutout.ClearCorners, SubjectBox: subjectBox(cutout),
		}); err != nil {
			return err
		}
		return record(ctx, q, actor, audit.ActionMediaUploaded, id, nil, map[string]any{
			"filename": cur.OriginalFilename, "alt_text": alt, "width": w, "height": h, "bytes": size, "content_type": contentType,
		})
	})
	if err == nil {
		return finished, nil
	}
	if uniqueSHA(err) {
		existing, lerr := s.q.FindReadyMediaBySHA(ctx, dbq.FindReadyMediaBySHAParams{Sha256: sum, ExceptID: id})
		if lerr != nil {
			existing = ""
		}
		return false, s.fail(ctx, id, duplicate(existing))
	}
	return false, err
}

// subjectBox stores the box around the solid part of a picture as {left, top,
// right, bottom}, or nothing when no part is solid.
func subjectBox(c process.Cutout) []int32 {
	r := c.Subject
	if r.Empty() {
		return nil
	}
	return []int32{int32(r.Min.X), int32(r.Min.Y), int32(r.Max.X), int32(r.Max.Y)} //nolint:gosec // bounded by the 12,000 pixel side limit
}
