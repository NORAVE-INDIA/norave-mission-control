package process

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"

	"github.com/disintegration/imaging"
)

// Master settings: the copy kept so new crops are cut from the best picture there is.
const (
	// MasterMaxSide is the most pixels the master has on its long side.
	MasterMaxSide = 4096
	// MasterQuality is the JPEG quality of a master made from a JPEG or WebP.
	MasterQuality = 92
)

// Master is the metadata free copy of an image kept in the private bucket.
type Master struct {
	Data        []byte
	ContentType string // image/png or image/jpeg
	Ext         string // png or jpg
}

// MakeMaster builds the master from decoded, upright pixels (so no EXIF or
// GPS survives): a PNG for a PNG source, a JPEG at quality 92 for a JPEG or
// WebP source (see through areas become white, as a JPEG cannot hold them). It
// is never larger than 4096 pixels on the long side and never enlarged.
func MakeMaster(img image.Image, sourceType string) (Master, error) {
	pic := img
	if b := img.Bounds(); max(b.Dx(), b.Dy()) > MasterMaxSide {
		pic = imaging.Fit(img, MasterMaxSide, MasterMaxSide, imaging.Lanczos)
	}
	var buf bytes.Buffer
	if sourceType == pngKind {
		if err := png.Encode(&buf, zeroOrigin(pic)); err != nil {
			return Master{}, fmt.Errorf("encode master: %w", err)
		}
		return Master{Data: buf.Bytes(), ContentType: pngKind, Ext: "png"}, nil
	}
	if err := jpeg.Encode(&buf, flatten(pic), &jpeg.Options{Quality: MasterQuality}); err != nil {
		return Master{}, fmt.Errorf("encode master: %w", err)
	}
	return Master{Data: buf.Bytes(), ContentType: jpegKind, Ext: "jpg"}, nil
}
