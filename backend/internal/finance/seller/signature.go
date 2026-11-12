package seller

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/png"

	"github.com/disintegration/imaging"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media/process"
)

// Signature limits. The picture is trimmed to the ink and kept at most 1200 by 600.
const (
	MaxSignatureUpload = 2 << 20 // what the browser may send
	maxSignatureSide   = 4000    // larger pictures are refused before decoding fully
	maxSignatureW      = 1200
	maxSignatureH      = 600
	signaturePad       = 8  // see-through margin kept around the ink
	inkAlpha           = 24 // pixels fainter than this count as paper
)

// Refusals, in plain words.
var (
	ErrNotPNG        = errors.New("the signature must be a PNG picture")
	ErrNotSeeThrough = errors.New("the signature needs a see-through background, so it sits cleanly on the invoice")
	ErrNoInk         = errors.New("the signature is empty, sign again")
	ErrTooLarge      = errors.New("the signature picture is too large")
)

// CleanSignature checks a signature picture and returns it ready to print: a PNG, trimmed to the ink with a
// small margin, scaled down to fit 1200 by 600, with its size and SHA-256.
func CleanSignature(data []byte) (out []byte, w, h int, sum string, err error) {
	if len(data) == 0 || len(data) > MaxSignatureUpload {
		return nil, 0, 0, "", ErrTooLarge
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != "png" {
		return nil, 0, 0, "", ErrNotPNG
	}
	if cfg.Width > maxSignatureSide || cfg.Height > maxSignatureSide {
		return nil, 0, 0, "", ErrTooLarge
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, 0, 0, "", ErrNotPNG
	}
	if !process.HasAlpha(img) {
		return nil, 0, 0, "", ErrNotSeeThrough
	}
	box, ok := inkBounds(img)
	if !ok {
		return nil, 0, 0, "", ErrNoInk
	}
	box = image.Rect(box.Min.X-signaturePad, box.Min.Y-signaturePad, box.Max.X+signaturePad, box.Max.Y+signaturePad).Intersect(img.Bounds())
	cut := imaging.Crop(img, box)
	if cut.Bounds().Dx() > maxSignatureW || cut.Bounds().Dy() > maxSignatureH {
		cut = imaging.Fit(cut, maxSignatureW, maxSignatureH, imaging.Lanczos)
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, cut); err != nil {
		return nil, 0, 0, "", err
	}
	digest := sha256.Sum256(buf.Bytes())
	return buf.Bytes(), cut.Bounds().Dx(), cut.Bounds().Dy(), hex.EncodeToString(digest[:]), nil
}

// inkBounds is the smallest box holding every pixel with visible ink.
func inkBounds(img image.Image) (image.Rectangle, bool) {
	b := img.Bounds()
	minX, minY, maxX, maxY := b.Max.X, b.Max.Y, b.Min.X-1, b.Min.Y-1
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a>>8 < inkAlpha {
				continue
			}
			minX, minY = min(minX, x), min(minY, y)
			maxX, maxY = max(maxX, x), max(maxY, y)
		}
	}
	if maxX < minX {
		return image.Rectangle{}, false
	}
	return image.Rect(minX, minY, maxX+1, maxY+1), true
}
