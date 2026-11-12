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
