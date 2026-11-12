// Package process turns an uploaded file into the images the library keeps.
// It decides what a file is from its bytes (never its name or declared type),
// refuses anything that is not a JPEG, PNG or WebP photo, and re-encodes from
// pixels so no metadata (EXIF, GPS) survives.
package process

import (
	"bytes"
	"image"
	_ "image/jpeg" // registers JPEG for image.Decode
	_ "image/png"  // registers PNG for image.Decode
	"net/http"

	"github.com/disintegration/imaging"
	"github.com/gabriel-vasile/mimetype"
	_ "golang.org/x/image/webp" // registers WebP for image.Decode
)

// Limits from the upload rules.
const (
	MaxBytes      = 15 * 1024 * 1024 // 15 MB
	MaxPixels     = 40_000_000       // 40 megapixels
	MaxSide       = 12_000
	MaxAltChars   = 250
	jpegKind      = "image/jpeg"
	pngKind       = "image/png"
	webpKind      = "image/webp"
	msgUnsupport  = "Only JPEG, PNG and WebP images can be uploaded."
	msgHEIC       = "iPhone HEIC photos are not supported yet. Share the photo as JPEG and try again."
	msgTooLarge   = "Images can be at most 15 MB."
	msgDimensions = "This image is too large. Use one under 40 megapixels with no side over 12,000 pixels."
	msgUnreadable = "That file could not be read as an image. Try saving it again as JPEG or PNG."
)

// Refusal is a file the library will not take, with the answer to show.
type Refusal struct {
	Status  int
	Code    string
	Message string
}

func (r *Refusal) Error() string { return r.Code + ": " + r.Message }

// Refusals shared with the upload request check.
var (
	ErrUnsupported = &Refusal{Status: http.StatusUnsupportedMediaType, Code: "UNSUPPORTED_TYPE", Message: msgUnsupport}
	ErrHEIC        = &Refusal{Status: http.StatusUnsupportedMediaType, Code: "UNSUPPORTED_TYPE", Message: msgHEIC}
	ErrTooLarge    = &Refusal{Status: http.StatusRequestEntityTooLarge, Code: "FILE_TOO_LARGE", Message: msgTooLarge}
	ErrDimensions  = &Refusal{Status: http.StatusUnprocessableEntity, Code: "IMAGE_TOO_LARGE", Message: msgDimensions}
	ErrUnreadable  = &Refusal{Status: http.StatusUnprocessableEntity, Code: "INVALID_IMAGE", Message: msgUnreadable}
)

// Info is what Inspect learned about an acceptable file.
type Info struct {
	ContentType string // image/jpeg, image/png or image/webp
	Width       int    // as stored, before any rotation
	Height      int
}

// KindOfType maps a declared content type to the accepted image type, or a
// refusal when the type is not one of the three (HEIC gets its own message).
func KindOfType(declared string) (string, *Refusal) {
	switch declared {
	case jpegKind, pngKind, webpKind:
		return declared, nil
	case "image/heic", "image/heif", "image/heic-sequence", "image/heif-sequence":
		return "", ErrHEIC
	}
	return "", ErrUnsupported
}

// Sniff decides the type from the file's own bytes.
func Sniff(data []byte) (string, *Refusal) {
	return KindOfType(mimetype.Detect(data).String())
}

// Inspect checks a stored file is a real JPEG, PNG or WebP within the size
// limits and that its header reads as an image of sane dimensions. It decodes
// no pixels, so a decompression bomb is turned away cheaply.
func Inspect(data []byte) (Info, *Refusal) {
	if len(data) > MaxBytes {
		return Info{}, ErrTooLarge
	}
	kind, ref := Sniff(data)
	if ref != nil {
		return Info{}, ref
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return Info{}, ErrUnreadable
	}
	want := map[string]string{jpegKind: "jpeg", pngKind: "png", webpKind: "webp"}[kind]
	if format != want {
		return Info{}, ErrUnreadable
	}
	if cfg.Width > MaxSide || cfg.Height > MaxSide || cfg.Width*cfg.Height > MaxPixels {
		return Info{}, ErrDimensions
	}
	return Info{ContentType: kind, Width: cfg.Width, Height: cfg.Height}, nil
}

// Decode reads the pixels with the EXIF orientation applied (so the image is
// upright), ready to be re-encoded.
func Decode(data []byte) (image.Image, error) {
	return imaging.Decode(bytes.NewReader(data), imaging.AutoOrientation(true))
}

// DecodeStored reads back a picture this package wrote (a WebP variant), for
// cutting new variants from it. It applies no orientation: stored pictures are
// already upright.
func DecodeStored(data []byte) (image.Image, error) {
	return imaging.Decode(bytes.NewReader(data))
}
