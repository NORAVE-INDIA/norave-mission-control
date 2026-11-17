package process

import (
	"image"
	"image/color"
	"testing"
)

// figure is a see-through picture with a solid block standing in it.
func figure(w, h int, block image.Rectangle) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := block.Min.Y; y < block.Max.Y; y++ {
		for x := block.Min.X; x < block.Max.X; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 90, G: 60, B: 30, A: 255})
		}
	}
	return img
}

func TestReadCutout(t *testing.T) {
	t.Run("a model cut out on a see-through background", func(t *testing.T) {
		c := ReadCutout(figure(400, 600, image.Rect(150, 24, 250, 576)))
		if !c.ClearCorners || c.Subject != image.Rect(150, 24, 250, 576) {
			t.Fatalf("got %+v", c)
		}
	})
	t.Run("a solid background", func(t *testing.T) {
		img := figure(400, 600, image.Rect(0, 0, 400, 600))
		if c := ReadCutout(img); c.ClearCorners || c.Subject != img.Bounds() {
			t.Fatalf("got %+v", c)
		}
	})
	t.Run("a faint haze left in one corner still counts as a background", func(t *testing.T) {
		img := figure(400, 600, image.Rect(150, 24, 250, 576))
		img.SetNRGBA(399, 599, color.NRGBA{A: 40})
		if ReadCutout(img).ClearCorners {
			t.Fatal("want the corner read as not see-through")
		}
	})
	t.Run("nothing solid", func(t *testing.T) {
		if c := ReadCutout(figure(40, 60, image.Rectangle{})); !c.ClearCorners || !c.Subject.Empty() {
			t.Fatalf("got %+v", c)
		}
	})
	t.Run("a picture with no see-through pixels at all, read through the slow path", func(t *testing.T) {
		img := image.NewGray(image.Rect(0, 0, 50, 80))
		if c := ReadCutout(img); c.ClearCorners || c.Subject != img.Bounds() {
			t.Fatalf("got %+v", c)
		}
	})
}
