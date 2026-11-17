package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image/png"
	"log/slog"
	"math"
	"net/http"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media/process"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Fitting a cut-out to the look frame: a model cut out close round the edges
// (most background removers export that way) is put on a see-through 2:3 frame
// with space all round, as a new picture in the library. The original stays as
// it is. Nothing is cropped, so nothing of the model is ever lost.

// LookFit is what the frame in the browser needs to place the model.
type LookFit struct {
	// ImageURL is a see-through copy of the photo to place in the frame.
	ImageURL string `json:"image_url"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	// Subject is the box round the model in the photo's pixels: {left, top, right, bottom}.
	Subject [4]int `json:"subject"`
	// MinHeight and MaxHeight are the smallest and largest the model may be, as shares of the frame's height.
	MinHeight float64 `json:"min_height"`
	MaxHeight float64 `json:"max_height"`
	// EdgeGap, SideGap and CentreDrift are the rules a place must keep, so the browser offers only places the server takes.
	EdgeGap     float64 `json:"edge_gap"`
	SideGap     float64 `json:"side_gap"`
	CentreDrift float64 `json:"centre_drift"`
	// Place is where the model goes unless the person moves it: the house place.
	Place process.LookPlace `json:"place"`
}

const (
	msgFitNotCutOut = "A look needs the model cut out on a see-through background, and this photo does not have one."
	msgFitTooSmall  = "This photo is too small for a look and would look soft on large screens. Use a larger cut-out of the model."
	msgFitTooWide   = "The model is too wide for the tall look frame. Use a photo of the model standing or sitting full length."
	msgFitPlace     = "That place would cut off part of the model. Move the model back inside the frame."
	// fitPreviewWidth is the widest copy sent to the frame: sharp on a phone, light to load.
	fitPreviewWidth = 1280
)

func fitProblem(err error) error {
	switch {
	case errors.Is(err, process.ErrFitNotCutOut):
		return problem(http.StatusUnprocessableEntity, "LOOK_FIT_NOT_CUT_OUT", msgFitNotCutOut)
	case errors.Is(err, process.ErrFitTooSmall):
		return problem(http.StatusUnprocessableEntity, "LOOK_FIT_TOO_SMALL", msgFitTooSmall)
	case errors.Is(err, process.ErrFitTooWide):
		return problem(http.StatusUnprocessableEntity, "LOOK_FIT_TOO_WIDE", msgFitTooWide)
	case errors.Is(err, process.ErrFitPlace):
		return problem(http.StatusUnprocessableEntity, "LOOK_FIT_PLACE", msgFitPlace)
	}
	return err
}

// lookFitRow reads a ready picture for fitting. Only a PNG keeps its
// see-through background in the stored copy, so only a PNG with see-through
// pixels can be fitted.
func (s *Service) lookFitRow(ctx context.Context, id string) (dbq.GetMediaLookFitRow, error) {
	row, err := s.q.GetMediaLookFit(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, notFound()
	}
	if err != nil {
		return row, fmt.Errorf("read picture: %w", err)
	}
	if row.HasAlpha == nil || !*row.HasAlpha || row.MasterKey == nil || !strings.HasSuffix(*row.MasterKey, ".png") || row.Width == nil || row.Height == nil {
		return row, fitProblem(process.ErrFitNotCutOut)
	}
	return row, nil
}

// LookFit says how a picture can be placed on the look frame, or why it cannot.
func (s *Service) LookFit(ctx context.Context, id string) (LookFit, error) {
	// A picture uploaded before cut-outs were read has no model box yet: read it once now. A failure here is
	// answered as one (storage down, try again), never as "no see-through background".
	if err := s.FillCutout(ctx, id); err != nil {
		return LookFit{}, err
	}
	row, err := s.lookFitRow(ctx, id)
	if err != nil {
		return LookFit{}, err
	}
	w, h := int(*row.Width), int(*row.Height)
	box := row.SubjectBox
	if len(box) != 4 || box[2] <= box[0] || box[3] <= box[1] || (box[0] == 0 && box[1] == 0 && int(box[2]) == w && int(box[3]) == h) {
		return LookFit{}, fitProblem(process.ErrFitNotCutOut)
	}
	// The model is fitted from the stored copy, which is at most MasterMaxSide on its long side.
	k := math.Min(1, float64(process.MasterMaxSide)/float64(max(w, h)))
	sw := int(math.Round(float64(box[2]-box[0]) * k))
	sh := int(math.Round(float64(box[3]-box[1]) * k))
	lo, hi, err := process.LookHeightRange(sw, sh)
	if err != nil {
		return LookFit{}, fitProblem(err)
	}
	url := s.previewURL(decodeVariants(row.Variants))
	if url == "" {
		return LookFit{}, notFound()
	}
	return LookFit{
		ImageURL: url, Width: w, Height: h, Subject: [4]int{int(box[0]), int(box[1]), int(box[2]), int(box[3])},
		MinHeight: lo, MaxHeight: hi, EdgeGap: process.FitEdgeGap, SideGap: process.FitSideGap, CentreDrift: process.FitCentreDrift,
		Place: process.ClampLookPlace(process.LookDefault, sw, sh, hi),
	}, nil
}

// previewURL is the widest uncropped copy up to fitPreviewWidth, or the smallest when every copy is wider.
func (s *Service) previewURL(vs []VariantInfo) string {
	var best, smallest *VariantInfo
	for i := range vs {
		v := &vs[i]
		if v.Ratio != process.RatioOrig {
			continue
		}
		if smallest == nil || v.Width < smallest.Width {
			smallest = v
		}
		if v.Width <= fitPreviewWidth && (best == nil || v.Width > best.Width) {
			best = v
		}
	}
	if best == nil {
		best = smallest
	}
	if best == nil {
		return ""
	}
	return s.url(best.Key)
}

// FitLook makes a new picture of the model on the look frame at place p and
// returns it. Fitting the same photo to the same place again returns the
// picture made the first time.
func (s *Service) FitLook(ctx context.Context, actor Actor, id string, p process.LookPlace) (*Asset, error) {
	row, err := s.lookFitRow(ctx, id)
	if err != nil {
		return nil, err
	}
	data, err := s.fitPNG(ctx, *row.MasterKey, p)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	if existing, err := s.q.FindReadyMediaBySHA(ctx, dbq.FindReadyMediaBySHAParams{Sha256: sum[:], ExceptID: id}); err == nil {
		return s.asset(ctx, existing)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("check for a duplicate: %w", err)
	}

	// The new picture goes through the upload path itself: quarantine, checks, variants, master and audit.
	by := actor.ID
	created, err := s.q.CreateMediaAsset(ctx, dbq.CreateMediaAssetParams{
		OriginalFilename: fittedName(row.OriginalFilename), DeclaredType: "image/png", DeclaredBytes: int64(len(data)), UploadedBy: &by,
	})
	if err != nil {
		return nil, fmt.Errorf("create fitted picture: %w", err)
	}
	if err := s.store.Put(ctx, s.set.PrivateBucket, QuarantineKey(created.ID), data, "image/png", ""); err != nil {
		slog.ErrorContext(ctx, "Could not store a fitted look photo", "error", err)
		return nil, s.fail(ctx, created.ID, storageProblem())
	}
	a, err := s.Confirm(ctx, actor, created.ID, row.AltText)
	var pr *httpapi.Problem
	if errors.As(err, &pr) && pr.Code == "DUPLICATE" && pr.Fields["existing_id"] != "" {
		// Someone fitted the same photo to the same place a moment earlier.
		return s.asset(ctx, pr.Fields["existing_id"])
	}
	if err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, fmt.Sprintf("Photo fitted to the look frame by %s", actor.Name), "photo", row.OriginalFilename, "model_height", p.Height)
	return a, nil
}

// fitPNG reads the stored copy, fits the model and encodes the new picture.
// It holds one processing slot while it works.
func (s *Service) fitPNG(ctx context.Context, masterKey string, p process.LookPlace) ([]byte, error) {
	pctx, cancel := context.WithTimeout(ctx, ProcessTimeout)
	defer cancel()
	free, err := acquire(pctx)
	if err != nil {
		return nil, err
	}
	defer free()
	raw, err := s.store.Get(pctx, s.set.PrivateBucket, masterKey, maxMaster)
	if err != nil {
		return nil, s.storageError(pctx, err)
	}
	img, err := process.DecodeStored(raw)
	if err != nil {
		return nil, fmt.Errorf("read stored copy: %w", err)
	}
	out, err := process.FitLook(img, p)
	if err != nil {
		return nil, fitProblem(err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		return nil, fmt.Errorf("encode fitted picture: %w", err)
	}
	if buf.Len() > process.MaxBytes {
		// Not expected at FitMaxCanvas, but the upload path would refuse it, so say so plainly.
		return nil, problem(http.StatusUnprocessableEntity, "LOOK_FIT_TOO_LARGE", "The fitted photo came out too large to save. Use a smaller cut-out of the model.")
	}
	return buf.Bytes(), nil
}

// fittedName names the new picture after the photo it came from. Fitting a fitted picture again keeps one suffix.
func fittedName(original string) string {
	const marker = " on the look frame"
	const suffix = marker + ".png"
	base := strings.TrimSuffix(strings.TrimSuffix(original, path.Ext(original)), marker)
	for utf8.RuneCountInString(base)+utf8.RuneCountInString(suffix) > 255 {
		_, n := utf8.DecodeLastRuneInString(base)
		base = base[:len(base)-n]
	}
	return strings.TrimSpace(base) + suffix
}
