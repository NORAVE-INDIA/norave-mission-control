package process

import "image"

// HasAlpha reports whether any pixel of the picture is see-through (alpha
// below full). A lookbook look needs this: a model cut out of the background.
// It reads every pixel once, which is cheap next to resizing.
func HasAlpha(img image.Image) bool {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a < 0xffff {
				return true
			}
		}
	}
	return false
}

// Cutout is what the pixels say about a picture used as a cut-out (a lookbook
// look): whether its four corners are see-through, and the box around
// everything solid, which is the model. An empty Subject means nothing solid.
type Cutout struct {
	ClearCorners bool
	Subject      image.Rectangle // from the picture's top left corner
}

const (
	solidAlpha = 0x2000 // a pixel above this (about 12%) is part of the subject
	clearAlpha = 0x1000 // a corner pixel at or under this (about 6%) is see-through
)

// cutoutPixels is about how many pixels ReadCutout reads; a larger picture is
// read on a grid (every second or third pixel), which moves the box by at most
// that step and keeps a huge upload quick.
const cutoutPixels = 16_000_000

// ReadCutout reads the picture's pixels once. A corner is the square of 2% of
// the shorter side (at least 2 pixels) in each corner.
func ReadCutout(img image.Image) Cutout {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	step := 1
	for w/step*(h/step) > cutoutPixels {
		step++
	}
	patch := max(2, min(w, h)/50)
	alpha := alphaReader(img)
	minX, minY, maxX, maxY := w, h, -1, -1
	clear := true
	for y := 0; y < h; y += step {
		cornerRow := y < patch || y >= h-patch
		for x := 0; x < w; x += step {
			a := alpha(b.Min.X+x, b.Min.Y+y)
			if a > solidAlpha {
				minX, maxX = min(minX, x), max(maxX, x)
				minY, maxY = min(minY, y), max(maxY, y)
			}
			if clear && cornerRow && (x < patch || x >= w-patch) && a > clearAlpha {
				clear = false
			}
		}
	}
	if maxX < 0 {
		return Cutout{ClearCorners: clear}
	}
	return Cutout{ClearCorners: clear, Subject: image.Rect(minX, minY, min(w, maxX+step), min(h, maxY+step))}
}

// alphaReader reads one pixel's alpha (0 to 0xffff), straight from the bytes
// for the usual decoded PNG and WebP pictures.
func alphaReader(img image.Image) func(x, y int) uint32 {
	switch p := img.(type) {
	case *image.NRGBA:
		return func(x, y int) uint32 { return uint32(p.Pix[p.PixOffset(x, y)+3]) * 0x101 }
	case *image.RGBA:
		return func(x, y int) uint32 { return uint32(p.Pix[p.PixOffset(x, y)+3]) * 0x101 }
	default:
		return func(x, y int) uint32 {
			_, _, _, a := img.At(x, y).RGBA()
			return a
		}
	}
}
