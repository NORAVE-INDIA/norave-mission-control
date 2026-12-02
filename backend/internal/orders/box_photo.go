package orders

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/disintegration/imaging"
	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/audit"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/invoice"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/db"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"

	_ "golang.org/x/image/webp" // a phone may send WebP
)

// The packing photo (13b-3b): an optional picture of the packed box, proof for a weight or damage claim. It shows the
// shopper's name and address on the label, so it lives in the private bucket and is served only to people who may
// see the address. Every photo is decoded and saved again as a plain JPEG, which drops whatever else the file held
// (the phone's location among it) and turns it the right way up.

// Limits of a packing photo.
const (
	maxPhotoSide   = 10000 // larger pictures are refused before decoding fully
	photoFit       = 1600  // kept at most this many pixels a side
	photoQuality   = 82
	maxPhotoStored = 4 << 20 // what is read back from storage
	photoCache     = "private, no-store"
)

// WithFiles keeps packing photos in the private bucket (the invoices' store). Nil leaves photos off.
func (s *Service) WithFiles(f invoice.Files, bucket string) *Service {
	s.files, s.bucket = f, bucket
	return s
}

func photoField(msg string) error {
	return &httpapi.Problem{Status: http.StatusUnprocessableEntity, Code: "VALIDATION", Message: msg, Fields: map[string]string{"file": msg}}
}

// cleanPhoto checks an uploaded picture and returns it as a JPEG of at most photoFit a side, upright, with nothing
// but the picture in it.
func cleanPhoto(data []byte) ([]byte, error) {
	notPhoto := photoField("Choose a photo: a JPEG, PNG or WebP picture.")
	if len(data) == 0 {
		return nil, notPhoto
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, notPhoto
	}
	if cfg.Width > maxPhotoSide || cfg.Height > maxPhotoSide {
		return nil, photoField("That photo is too large. Take it again with the phone's camera.")
	}
	img, err := imaging.Decode(bytes.NewReader(data), imaging.AutoOrientation(true))
	if err != nil {
		return nil, notPhoto
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, imaging.Fit(img, photoFit, photoFit, imaging.Lanczos), &jpeg.Options{Quality: photoQuality}); err != nil {
		return nil, fmt.Errorf("save the photo: %w", err)
	}
	return out.Bytes(), nil
}

// SetBoxPhoto keeps a packing photo for an order whose box is recorded, in place of any earlier one, audited.
func (s *Service) SetBoxPhoto(ctx context.Context, a Actor, id string, data []byte) error {
	if s.files == nil {
		return problem(http.StatusServiceUnavailable, "PHOTOS_NOT_SET_UP", "Photos cannot be kept yet, storage is not set up.")
	}
	if !uuidRe.MatchString(id) {
		return notFound()
	}
	clean, err := cleanPhoto(data)
	if err != nil {
		return err
	}
	o, err := s.q.OrderGet(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return notFound()
	}
	if err != nil {
		return fmt.Errorf("get order: %w", err)
	}
	if !boxSteps[v(o.Status)] {
		return problem(http.StatusConflict, "NOT_PACKED", "A packing photo is added once the order is packed.")
	}
	key := "orders/" + id + "/box-" + strconv.FormatInt(time.Now().UnixNano(), 10) + ".jpg"
	// The file first: a photo stored but not linked is harmless, a link to a missing file is not.
	if err := s.files.Put(ctx, s.bucket, key, clean, "image/jpeg", photoCache); err != nil {
		return fmt.Errorf("store the photo: %w", err)
	}
	err = db.InTx(ctx, s.db, func(tx pgx.Tx) error {
		q := dbq.New(tx)
		n, err := q.SaveBoxPhoto(ctx, dbq.SaveBoxPhotoParams{OrderID: id, PhotoKey: key, ByName: a.Name})
		if err != nil {
			return err
		}
		if n == 0 {
			return problem(http.StatusConflict, "NO_BOX", "Record the box's weight and size first, then add its photo.")
		}
		return audit.Record(ctx, q, audit.Entry{ActorID: a.ID, ActorLabel: a.Name, Action: audit.ActionBoxPhotoAdded, Entity: "order", EntityID: id,
			After: map[string]any{"number": v(o.Number), "photo": "added"}})
	})
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Packing photo of order %s added by %s", v(o.Number), a.Name))
	return nil
}

// BoxPhoto answers an order's packing photo as JPEG bytes.
func (s *Service) BoxPhoto(ctx context.Context, id string) ([]byte, error) {
	if s.files == nil || !uuidRe.MatchString(id) {
		return nil, notFound()
	}
	b, err := s.q.OrderBox(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && b.PhotoKey == "") {
		return nil, notFound()
	}
	if err != nil {
		return nil, fmt.Errorf("order box: %w", err)
	}
	return s.files.Get(ctx, s.bucket, b.PhotoKey, maxPhotoStored)
}
