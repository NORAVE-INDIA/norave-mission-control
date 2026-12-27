package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"log/slog"
	"math"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media/process"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// maxStored is the most bytes read back from a stored variant when cutting new ones.
const maxStored = 32 << 20

// maxMaster is the most bytes read back from a master (a 4096 pixel PNG can be large).
const maxMaster = 64 << 20

// round6 keeps stored crop numbers short and stable.
func round6(v float64) float64 { return math.Round(v*1e6) / 1e6 }

func roundCrop(c process.Crop) process.Crop {
	return process.Crop{X: round6(c.X), Y: round6(c.Y), W: round6(c.W), H: round6(c.H)}
}

// mergeCrops applies the requested changes to the stored crops. It returns a
// plain problem for the first bad crop.
func mergeCrops(old map[string]process.Crop, change map[string]*process.Crop, w, h int) (map[string]process.Crop, *httpapi.Problem) {
	out := make(map[string]process.Crop, len(old)+len(change))
	for k, v := range old {
		out[k] = v
	}
	for name, c := range change {
		field := "crops." + name
		if !process.Croppable(name) {
			return nil, fieldProblem(field, "That crop shape is not supported.")
		}
		if c == nil {
			delete(out, name)
			continue
		}
		if msg := process.ValidateCrop(name, *c, w, h); msg != "" {
			return nil, fieldProblem(field, msg)
		}
		if msg := process.CropTooSmall(name, *c, w, h); msg != "" {
			return nil, problem(http.StatusUnprocessableEntity, "CROP_TOO_SMALL", msg)
		}
		out[name] = roundCrop(*c)
	}
	return out, nil
}

func cropsEqual(a, b map[string]process.Crop) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

// sourceOf is the largest original shape stored, the picture new crops are cut from.
func sourceOf(vs []VariantInfo) (VariantInfo, bool) {
	var best VariantInfo
	found := false
	for _, v := range vs {
		if v.Ratio == process.RatioOrig && (!found || v.Width > best.Width) {
			best, found = v, true
		}
	}
	return best, found
}

// Update changes an image's alt text and crops. A crop change makes every
// variant again under the next version number (the old ones are removed once
// the new ones are saved), cut from the master, or from the largest stored
// original picture for an image that has no master.
func (s *Service) Update(ctx context.Context, actor Actor, id string, in UpdateInput) (*Asset, error) {
	var alt *string
	if in.AltText != nil {
		a, msg := cleanAlt(*in.AltText)
		if msg != "" {
			return nil, fieldProblem("alt_text", msg)
		}
		alt = &a
	}
	if alt == nil && in.Crops == nil {
		return nil, fieldProblem("alt_text", "Send an alt text or a crop to change.")
	}
	row, err := s.q.GetMediaAsset(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (row.Status != "ready" || row.DeletedAt != nil)) {
		return nil, notFound()
	}
	if err != nil {
		return nil, fmt.Errorf("read media: %w", err)
	}
	oldCrops := decodeCrops(row.Crops)
	newCrops := oldCrops
	if in.Crops != nil && row.Width != nil && row.Height != nil {
		merged, p := mergeCrops(oldCrops, in.Crops, int(*row.Width), int(*row.Height))
		if p != nil {
			return nil, p
		}
		newCrops = merged
	}
	if cropsEqual(oldCrops, newCrops) {
		if alt != nil {
			if err := s.saveAlt(ctx, actor, id, *alt); err != nil {
				return nil, err
			}
		}
		return s.asset(ctx, id)
	}
	if err := s.recut(ctx, &actor, row, alt, newCrops); err != nil {
		return nil, err
	}
	return s.asset(ctx, id)
}

// saveAlt changes the alt text. The row is read and locked inside the
// transaction, so the audit row shows the value that was really replaced.
func (s *Service) saveAlt(ctx context.Context, actor Actor, id, alt string) error {
	return db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		cur, err := q.LockMediaAsset(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (cur.Status != "ready" || cur.DeletedAt != nil)) {
			return notFound()
		}
		if err != nil {
			return fmt.Errorf("lock media: %w", err)
		}
		if cur.AltText == alt {
			return nil
		}
		if err := q.UpdateMediaAlt(ctx, dbq.UpdateMediaAltParams{ID: id, AltText: alt}); err != nil {
			return fmt.Errorf("update alt text: %w", err)
		}
		crops := decodeCrops(cur.Crops)
		return record(ctx, q, actor, audit.ActionMediaUpdated, id,
			map[string]any{"alt_text": cur.AltText, "crops": crops}, map[string]any{"alt_text": alt, "crops": crops})
	})
}

// recutSource reads the picture new crops are cut from: the master, or for an
// image made before masters existed, the largest original variant.
func (s *Service) recutSource(ctx context.Context, row dbq.GetMediaAssetRow) (image.Image, error) {
	if row.MasterKey != nil && *row.MasterKey != "" {
		data, err := s.store.Get(ctx, s.set.PrivateBucket, *row.MasterKey, maxMaster)
		if err != nil {
			return nil, s.storageError(ctx, err)
		}
		img, err := process.DecodeStored(data)
		if err != nil {
			return nil, fmt.Errorf("read master: %w", err)
		}
		return img, nil
	}
	src, ok := sourceOf(decodeVariants(row.Variants))
	if !ok {
		return nil, fmt.Errorf("image %s has no original picture to cut from", row.ID)
	}
	data, err := s.store.Get(ctx, s.set.PublicBucket, src.Key, maxStored)
	if err != nil {
		return nil, s.storageError(ctx, err)
	}
	img, err := process.DecodeStored(data)
	if err != nil {
		return nil, fmt.Errorf("read stored picture: %w", err)
	}
	return img, nil
}

func conflictProblem() *httpapi.Problem {
	return problem(http.StatusConflict, "CONFLICT", "This image was just changed by someone else. Reload it and try again.")
}

// recut makes every variant again under the next version with the new crops.
// This attempt writes under its own key prefix. It then locks the row and
// saves only if the version is still the one it started from. When it does
// not commit, it removes exactly the files it wrote. The old version's files
// are removed only after the new version is committed. Without an actor nobody
// changed the picture, its files are only saved again (Lighten): nothing goes in
// the change log and the old files stay, as published pages may still show them.
func (s *Service) recut(ctx context.Context, actor *Actor, row dbq.GetMediaAssetRow, alt *string, crops map[string]process.Crop) error {
	id := row.ID
	release, ok := s.claim(id)
	if !ok {
		return busyProblem()
	}
	defer release()
	pctx, cancel := context.WithTimeout(ctx, ProcessTimeout)
	defer cancel()
	free, err := acquire(pctx)
	if err != nil {
		return err
	}
	defer free()

	img, err := s.recutSource(pctx, row)
	if err != nil {
		return err
	}
	variants, err := process.Variants(pctx, img, crops)
	if err != nil {
		return s.processError(err)
	}
	share, _, _, err := process.ShareJPEG(img)
	if err != nil {
		return s.processError(err)
	}
	version := int(row.VariantVersion) + 1
	infos, shareKey, err := s.writeVariants(pctx, id, AttemptTag(version), variants, share)
	if err != nil {
		return err
	}
	cropsJSON, err := json.Marshal(crops)
	if err != nil {
		s.deleteKeys(context.WithoutCancel(ctx), keysOf(infos, shareKey))
		return fmt.Errorf("encode crops: %w", err)
	}
	variantsJSON, err := json.Marshal(infos)
	if err != nil {
		s.deleteKeys(context.WithoutCancel(ctx), keysOf(infos, shareKey))
		return fmt.Errorf("encode variants: %w", err)
	}
	fctx, fcancel := detach(ctx)
	defer fcancel()
	var oldKeys []string
	err = db.InTx(fctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		cur, err := q.LockMediaAsset(fctx, id)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (cur.Status != "ready" || cur.DeletedAt != nil)) {
			return notFound()
		}
		if err != nil {
			return fmt.Errorf("lock media: %w", err)
		}
		if cur.VariantVersion != row.VariantVersion {
			return conflictProblem()
		}
		n, err := q.UpdateMediaVariants(fctx, dbq.UpdateMediaVariantsParams{
			ID: id, Crops: cropsJSON, NewVersion: int32(version), //nolint:gosec // a handful of edits
			Variants: variantsJSON, ShareKey: &shareKey, OldVersion: cur.VariantVersion,
		})
		if err != nil {
			return fmt.Errorf("save variants: %w", err)
		}
		if n == 0 {
			return conflictProblem()
		}
		altAfter := cur.AltText
		if alt != nil && *alt != cur.AltText {
			if err := q.UpdateMediaAlt(fctx, dbq.UpdateMediaAltParams{ID: id, AltText: *alt}); err != nil {
				return fmt.Errorf("update alt text: %w", err)
			}
			altAfter = *alt
		}
		if actor == nil {
			return nil
		}
		oldShare := ""
		if cur.ShareKey != nil {
			oldShare = *cur.ShareKey
		}
		oldKeys = keysOf(decodeVariants(cur.Variants), oldShare)
		return record(fctx, q, *actor, audit.ActionMediaUpdated, id,
			map[string]any{"alt_text": cur.AltText, "crops": decodeCrops(cur.Crops)},
			map[string]any{"alt_text": altAfter, "crops": crops})
	})
	if err != nil && !s.savedBy(fctx, id, shareKey) {
		// Not committed: remove only what this attempt wrote.
		s.deleteKeys(fctx, keysOf(infos, shareKey))
		return err
	}
	s.deleteKeys(fctx, s.notInEmails(fctx, id, oldKeys))
	return nil
}

// notInEmails drops the old files a campaign email shows or may show (step 15g): an email cannot be changed once sent,
// so its picture stays. If they cannot be read, nothing is deleted (a few spare files are harmless).
func (s *Service) notInEmails(ctx context.Context, assetID string, keys []string) []string {
	if len(keys) == 0 {
		return keys
	}
	used, err := s.q.KeptPictureKeys(ctx, dbq.KeptPictureKeysParams{Keys: keys, AssetID: assetID})
	if err != nil {
		slog.WarnContext(ctx, "Old picture files kept: campaign emails could not be read", "error", err)
		return nil
	}
	return slices.DeleteFunc(keys, func(k string) bool { return slices.Contains(used, k) })
}

// savedBy reports whether the image row points at the share picture of one
// attempt, which settles a commit whose answer was lost.
func (s *Service) savedBy(ctx context.Context, id, shareKey string) bool {
	row, err := s.q.GetMediaAsset(ctx, id)
	return err == nil && row.ShareKey != nil && *row.ShareKey == shareKey
}

// Delete moves an image to the trash. An image that is used somewhere is only
// deleted when force is set, and the answer lists the places.
func (s *Service) Delete(ctx context.Context, actor Actor, id string, force bool) error {
	return db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		cur, err := q.LockMediaAsset(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (cur.Status != "ready" || cur.DeletedAt != nil)) {
			return notFound()
		}
		if err != nil {
			return fmt.Errorf("lock media: %w", err)
		}
		usages, err := q.ListMediaUsages(ctx, id)
		if err != nil {
			return fmt.Errorf("read media usages: %w", err)
		}
		labels := make([]string, 0, len(usages))
		for _, u := range usages {
			labels = append(labels, u.Label)
		}
		if len(labels) > 0 && !force {
			p := problem(http.StatusConflict, "MEDIA_IN_USE", "This image is used in "+places(len(labels))+".")
			p.Fields = map[string]string{"usages": strings.Join(labels, "\n")}
			return p
		}
		now := s.now()
		by := actor.ID
		if err := q.SoftDeleteMedia(ctx, dbq.SoftDeleteMediaParams{ID: id, At: &now, By: &by}); err != nil {
			return fmt.Errorf("delete media: %w", err)
		}
		return record(ctx, q, actor, audit.ActionMediaDeleted, id,
			map[string]any{"filename": cur.OriginalFilename, "alt_text": cur.AltText},
			map[string]any{"deleted": true, "forced": len(labels) > 0, "used_in": labels})
	})
}

func places(n int) string {
	if n == 1 {
		return "1 place"
	}
	return fmt.Sprintf("%d places", n)
}

// Restore brings an image back from the trash.
func (s *Service) Restore(ctx context.Context, actor Actor, id string) (*Asset, error) {
	err := db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		cur, err := q.LockMediaAsset(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (cur.Status != "ready" || cur.DeletedAt == nil)) {
			return notFound()
		}
		if err != nil {
			return fmt.Errorf("lock media: %w", err)
		}
		if err := q.RestoreMedia(ctx, id); err != nil {
			return err
		}
		return record(ctx, q, actor, audit.ActionMediaRestored, id,
			map[string]any{"deleted": true}, map[string]any{"deleted": false, "filename": cur.OriginalFilename, "alt_text": cur.AltText})
	})
	if uniqueSHA(err) {
		return nil, problem(http.StatusConflict, "DUPLICATE", "The same image was uploaded again since this one was deleted, so it cannot be restored.")
	}
	if err != nil {
		return nil, err
	}
	return s.asset(ctx, id)
}
