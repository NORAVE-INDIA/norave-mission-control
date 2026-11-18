package process

import (
	"errors"
	"image"
	"math"
	"testing"
)

// tight is a cut-out cropped close round the model, like most exports from a
// background remover: the model nearly touches every edge and a shoe reaches
// into the bottom left corner square.
func tight() *image.NRGBA {
	img := figure(941, 1672, image.Rect(60, 7, 940, 1662))
	for y := 1640; y < 1662; y++ {
		for x := 6; x < 120; x++ {
			img.Pix[img.PixOffset(x, y)+3] = 255
		}
	}
	return img
}

func TestFitLookMakesAPhotoThatPassesTheLookCheck(t *testing.T) {
	src := tight()
	if ReadCutout(src).ClearCorners {
		t.Fatal("the test photo should fail the corner check, like the real one")
	}
	out, err := FitLook(src, LookDefault)
	if err != nil {
		t.Fatal(err)
	}
	w, h := out.Bounds().Dx(), out.Bounds().Dy()
	if math.Abs(float64(w)/float64(h)-LookRatio) > LookRatioDrift {
		t.Fatalf("shape %dx%d is not 2:3", w, h)
	}
	if h < LookMinHeight {
		t.Fatalf("height %d under the minimum", h)
	}
	c := ReadCutout(out)
	if !c.ClearCorners {
		t.Fatal("corners of the fitted look must be see-through")
	}
	top, bottom := float64(c.Subject.Min.Y)/float64(h), float64(c.Subject.Max.Y)/float64(h)
	middle := float64(c.Subject.Min.X+c.Subject.Max.X) / 2 / float64(w)
	if bottom-top < LookFigureHeight || top < LookEdgeGap || bottom > 1-LookEdgeGap || math.Abs(middle-0.5) > LookCentreDrift {
		t.Fatalf("framing top %.3f bottom %.3f middle %.3f", top, bottom, middle)
	}
	if math.Abs(bottom-top-LookDefault.Height) > 0.01 {
		t.Fatalf("the model fills %.3f of the height, want %.2f", bottom-top, LookDefault.Height)
	}
	// Not resized: the model keeps every pixel it had.
	if c.Subject.Dy() != 1655 {
		t.Fatalf("model is %d tall, want the original 1655", c.Subject.Dy())
	}
}

func TestFitLookFollowsThePlace(t *testing.T) {
	out, err := FitLook(tight(), LookPlace{Height: 0.85, X: 0.55, Y: 0.52})
	if err != nil {
		t.Fatal(err)
	}
	c := ReadCutout(out)
	h, w := float64(out.Bounds().Dy()), float64(out.Bounds().Dx())
	if got := float64(c.Subject.Dy()) / h; math.Abs(got-0.85) > 0.005 {
		t.Fatalf("height share %.4f", got)
	}
	if got := float64(c.Subject.Min.X+c.Subject.Max.X) / 2 / w; math.Abs(got-0.55) > 0.005 {
		t.Fatalf("middle across %.4f", got)
	}
	if got := float64(c.Subject.Min.Y+c.Subject.Max.Y) / 2 / h; math.Abs(got-0.52) > 0.005 {
		t.Fatalf("middle down %.4f", got)
	}
}

func TestFitLookScalesDownAHugeFrame(t *testing.T) {
	img := figure(2400, 3800, image.Rect(700, 100, 1700, 3700))
	out, err := FitLook(img, LookDefault)
	if err != nil {
		t.Fatal(err)
	}
	if h := out.Bounds().Dy(); h != FitMaxCanvas {
		t.Fatalf("height %d, want %d", h, FitMaxCanvas)
	}
	if !ReadCutout(out).ClearCorners {
		t.Fatal("corners must stay see-through after scaling")
	}
}

func TestFitLookRefusals(t *testing.T) {
	cases := []struct {
		name string
		img  image.Image
		p    LookPlace
		want error
	}{
		{"a solid background", figure(800, 1400, image.Rect(0, 0, 800, 1400)), LookDefault, ErrFitNotCutOut},
		{"nothing solid", figure(800, 1400, image.Rectangle{}), LookDefault, ErrFitNotCutOut},
		{"a model too short for a sharp look", figure(600, 900, image.Rect(200, 50, 400, 850)), LookDefault, ErrFitTooSmall},
		{"a model wider than the frame allows", figure(3000, 1500, image.Rect(50, 50, 2950, 1450)), LookDefault, ErrFitTooWide},
		{"a model pushed off the top", tight(), LookPlace{Height: 0.9, X: 0.5, Y: 0.4}, ErrFitPlace},
		{"a model too large", tight(), LookPlace{Height: 0.99, X: 0.5, Y: 0.5}, ErrFitPlace},
		{"a model too far to the side", tight(), LookPlace{Height: 0.9, X: 0.7, Y: 0.5}, ErrFitPlace},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := FitLook(tc.img, tc.p); !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestEdgeClearShare(t *testing.T) {
	if got := EdgeClearShare(tight()); got < 0.9 {
		t.Fatalf("a tight cut-out scored %.2f", got)
	}
	if got := EdgeClearShare(figure(100, 150, image.Rect(0, 0, 100, 150))); got != 0 {
		t.Fatalf("a solid photo scored %.2f", got)
	}
}

func TestClampLookPlaceKeepsTheModelInside(t *testing.T) {
	_, hi, err := LookHeightRange(880, 1655)
	if err != nil {
		t.Fatal(err)
	}
	p := ClampLookPlace(LookPlace{Height: 2, X: -1, Y: 9}, 880, 1655, hi)
	if p.Height != hi || p.Y+p.Height/2 > 1-FitEdgeGap+1e-9 || p.X < 0.5-FitCentreDrift-1e-9 {
		t.Fatalf("got %+v", p)
	}
	if _, ok := settle(p, 880, 1655, hi); !ok {
		t.Fatal("a clamped place must be accepted")
	}
	if _, ok := settle(LookPlace{Height: math.NaN(), X: 0.5, Y: 0.5}, 880, 1655, hi); ok {
		t.Fatal("a place that is not a number must be refused")
	}
	if got, ok := settle(LookPlace{Height: 0.9, X: 0.5, Y: 0.4555}, 880, 1655, hi); !ok || got.Y != 0.46 {
		t.Fatalf("a place a hair off the line is moved onto it, got %+v %v", got, ok)
	}
}
