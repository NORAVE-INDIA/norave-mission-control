package process

import (
	"errors"
	"image"
	"image/draw"
	"math"

	"github.com/disintegration/imaging"
)

// The look canvas (see the lookbook docs): a tall 2:3 portrait with the model
// cut out on a see-through background, standing full length in the middle.
// The lookbook check reads these, and fitting a photo to the frame keeps inside them.
const (
	LookRatio        = 2.0 / 3.0 // width over height
	LookRatioDrift   = 0.02      // how far a photo's shape may be from 2:3
	LookFigureHeight = 0.80      // the model fills at least this much of the height
	LookEdgeGap      = 0.005     // and stops short of the top and bottom by at least this
	LookCentreDrift  = 0.12      // the model's middle is at most this far from the photo's middle
	LookMinHeight    = 1200      // pixels: a full length look must be this tall
)

// Fitting keeps a little inside the check above, so the rounding of a resized
// picture never pushes a fitted look over a line. FitSideGap also keeps the
// model out of the corner squares the check reads.
const (
	FitMinHeight   = 0.82  // the smallest the model may be, as a share of the frame's height
	FitMaxHeight   = 0.98  // the largest
	FitEdgeGap     = 0.01  // space kept above the head and below the feet
	FitSideGap     = 0.025 // space kept at each side, as a share of the frame's width
	FitCentreDrift = 0.10  // how far the model's middle may move from the frame's middle
	// FitMaxCanvas is the tallest fitted look made; a taller one is scaled down
	// to it. The largest picture the store gets is 1920 wide, which this covers.
	FitMaxCanvas = 2880
)

// LookPlace is where the model stands on the look frame. Height is the model's
// height as a share of the frame's height; X and Y are the model's middle as
// shares of the frame's width and height, from its top left corner.
type LookPlace struct {
	Height float64 `json:"height"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
}

// LookDefault is the house place: the model fills nine tenths of the height,
// in the middle, so every fitted look walks the runway at the same size.
var LookDefault = LookPlace{Height: 0.90, X: 0.5, Y: 0.5}

// Reasons a photo cannot be fitted to the look frame.
var (
	ErrFitNotCutOut = errors.New("no see-through background")
	ErrFitTooSmall  = errors.New("model too small")
	ErrFitTooWide   = errors.New("model too wide")
	ErrFitPlace     = errors.New("place outside the frame")
)

// LookHeightRange is the smallest and largest the model may be on the frame,
// for a model sw by sh pixels in the picture it is fitted from. It answers an
// error when no size works.
func LookHeightRange(sw, sh int) (lo, hi float64, err error) {
	if sw <= 0 || sh <= 0 {
		return 0, 0, ErrFitNotCutOut
	}
	// The model is never enlarged, so the frame is at most sh / height tall: it must reach LookMinHeight.
	hi = math.Min(FitMaxHeight, float64(sh)/LookMinHeight)
	if hi < FitMinHeight {
		return 0, 0, ErrFitTooSmall
	}
	// The model's width as a share of the frame's width is height * (sw/sh) / LookRatio; it must fit between the side gaps.
	hi = math.Min(hi, (1-2*FitSideGap)*LookRatio*float64(sh)/float64(sw))
	if hi < FitMinHeight {
		return 0, 0, ErrFitTooWide
	}
	return FitMinHeight, round4(hi), nil
}

// ClampLookPlace moves p to the nearest place inside the rules for a model sw
// by sh pixels whose largest allowed height is hi. The browser does the same
// sums, so the frame never offers a place the server refuses.
func ClampLookPlace(p LookPlace, sw, sh int, hi float64) LookPlace {
	p.Height = clamp(p.Height, FitMinHeight, hi)
	half := p.Height / 2
	p.Y = clamp(p.Y, FitEdgeGap+half, 1-FitEdgeGap-half)
	halfW := p.Height * float64(sw) / float64(sh) / LookRatio / 2
	p.X = clamp(p.X, math.Max(0.5-FitCentreDrift, FitSideGap+halfW), math.Min(0.5+FitCentreDrift, 1-FitSideGap-halfW))
	return p
}

// fitTolerance is how far a place may sit outside the rules and still be
// moved inside: the frame in the browser reads the model's box from the
// original photo and the server from its stored copy, which can differ by a
// pixel. Anything further off is refused, never quietly moved.
const fitTolerance = 0.005

// settle returns p moved inside the rules, or false when p is further than
// fitTolerance from every allowed place (a NaN is never close).
func settle(p LookPlace, sw, sh int, hi float64) (LookPlace, bool) {
	c := ClampLookPlace(p, sw, sh, hi)
	d := math.Max(math.Abs(c.Height-p.Height), math.Max(math.Abs(c.X-p.X), math.Abs(c.Y-p.Y)))
	return c, d <= fitTolerance
}

// FitLook puts a cut-out model on a see-through 2:3 frame at place p and
// returns the new picture. Nothing of the model is cut off: the frame grows
// round the photo, and the photo is only scaled down when the frame would be
// taller than FitMaxCanvas.
func FitLook(img image.Image, p LookPlace) (*image.NRGBA, error) {
	c := ReadCutout(img)
	b := img.Bounds()
	if !IsCutOut(img, c) {
		return nil, ErrFitNotCutOut
	}
	sw, sh := c.Subject.Dx(), c.Subject.Dy()
	_, hi, err := LookHeightRange(sw, sh)
	if err != nil {
		return nil, err
	}
	p, ok := settle(p, sw, sh, hi)
	if !ok {
		return nil, ErrFitPlace
	}
	src, box := img, c.Subject.Add(b.Min)
	frameH := float64(sh) / p.Height
	if frameH > FitMaxCanvas {
		k := FitMaxCanvas / frameH
		src = imaging.Resize(img, max(1, int(math.Round(float64(b.Dx())*k))), 0, imaging.Lanczos)
		box = scaleRect(c.Subject, k).Add(src.Bounds().Min)
		frameH = FitMaxCanvas
	}
	h := int(math.Round(frameH))
	w := int(math.Round(frameH * LookRatio))
	canvas := image.NewNRGBA(image.Rect(0, 0, w, h))
	dx := int(math.Round(p.X*float64(w) - float64(box.Min.X+box.Max.X)/2))
	dy := int(math.Round(p.Y*float64(h) - float64(box.Min.Y+box.Max.Y)/2))
	sb := src.Bounds()
	draw.Draw(canvas, sb.Add(image.Pt(dx, dy)), src, sb.Min, draw.Src)
	return canvas, nil
}

// minEdgeClear is how much of a cut-out's outer edge must be see-through. A
// model may touch an edge (a hat, a shoe) but most of the edge is background.
const minEdgeClear = 0.5

// IsCutOut reports whether a picture is a model on a see-through background:
// something solid in it, not filling it, and most of its outer edge clear.
// Unlike the corner check, a model touching one corner still counts.
func IsCutOut(img image.Image, c Cutout) bool {
	b := img.Bounds()
	return !c.Subject.Empty() && !c.Subject.Eq(image.Rect(0, 0, b.Dx(), b.Dy())) && EdgeClearShare(img) >= minEdgeClear
}

// EdgeClearShare is the share of the picture's outermost pixels that are
// see-through. A photo on a solid background scores 0, a cut-out close to 1.
func EdgeClearShare(img image.Image) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return 0
	}
	alpha := alphaReader(img)
	var n, clear int
	see := func(x, y int) {
		n++
		if alpha(b.Min.X+x, b.Min.Y+y) <= clearAlpha {
			clear++
		}
	}
	for x := range w {
		see(x, 0)
		if h > 1 {
			see(x, h-1)
		}
	}
	for y := 1; y < h-1; y++ {
		see(0, y)
		if w > 1 {
			see(w-1, y)
		}
	}
	return float64(clear) / float64(n)
}

func scaleRect(r image.Rectangle, k float64) image.Rectangle {
	f := func(v int) int { return int(math.Round(float64(v) * k)) }
	return image.Rect(f(r.Min.X), f(r.Min.Y), f(r.Max.X), f(r.Max.Y))
}

func clamp(v, lo, hi float64) float64 {
	if hi < lo {
		return (lo + hi) / 2
	}
	return math.Max(lo, math.Min(hi, v))
}

func round4(v float64) float64 { return math.Floor(v*10000) / 10000 }
