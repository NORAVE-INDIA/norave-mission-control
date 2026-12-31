package process

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"math"

	"github.com/disintegration/imaging"
	"github.com/gen2brain/webp"
)

// Variant settings from the upload rules.
const (
	WebPQuality = 80
	// WebPEffort is how hard the encoder looks for a smaller file at that quality (0 to 6). 2 makes files 13%
	// smaller than 0, just as sharp; 4 saves 2% more for twice the wait (20 of our photos, 27 Dec 2026).
	WebPEffort   = 2
	ShareQuality = 85
	ShareWidth   = 1200
	// RatioOrig is the uncropped picture.
	RatioOrig = "orig"
	// cropTolerance is how far a crop's ratio may drift from the named ratio.
	cropTolerance = 0.01
)

// Widths are the sizes every ratio is cut at (never larger than the source).
// 2560 keeps the detail of a large photo; store pages use up to 1920 (the loupe that read it went on 1 Jan 2027).
var Widths = []int{320, 640, 960, 1280, 1920, 2560}

// keepsOwnWidth reports whether a source cw wide is far enough past its last step (a tenth) to keep a copy at its own
// width too: 1672 gives 1280 and 1672. Without it a phone stretched the 1280 file to fill a tall frame (28 Dec 2026).
// ListOldMedia (db/queries/media.sql) asks the same question of the files a photo already has: change both.
func keepsOwnWidth(cw, last int) bool {
	return cw < Widths[len(Widths)-1] && cw*10 >= last*11
}

// Ratio is one picture shape. Orig has no fixed shape.
type Ratio struct {
	Name string
	W, H int
}

// Ratios lists every shape variants are made for, in a stable order.
var Ratios = []Ratio{{RatioOrig, 0, 0}, {"1x1", 1, 1}, {"4x5", 4, 5}, {"16x9", 16, 9}}

// Crop is a rectangle inside the image, as fractions from 0 to 1.
type Crop struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// Variant is one encoded picture of a ratio and width.
type Variant struct {
	Ratio  string
	Width  int
	Height int
	Data   []byte
}

func ratioByName(name string) (Ratio, bool) {
	for _, r := range Ratios {
		if r.Name == name {
			return r, true
		}
	}
	return Ratio{}, false
}

// Croppable reports whether name is a ratio that can carry a crop.
func Croppable(name string) bool {
	r, ok := ratioByName(name)
	return ok && r.W > 0
}

func finite(vs ...float64) bool {
	for _, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

// ValidateCrop returns a plain sentence when c is not a good crop of ratio
// name for an image of imgW by imgH, and "" when it is: inside the image and
// within 1 percent of the ratio.
func ValidateCrop(name string, c Crop, imgW, imgH int) string {
	r, ok := ratioByName(name)
	if !ok || r.W == 0 {
		return "That crop shape is not supported."
	}
	if !finite(c.X, c.Y, c.W, c.H) || c.W <= 0 || c.H <= 0 || c.X < 0 || c.Y < 0 || c.X+c.W > 1+1e-6 || c.Y+c.H > 1+1e-6 {
		return "The crop must sit inside the image."
	}
	pixelRatio := (c.W * float64(imgW)) / (c.H * float64(imgH))
	want := float64(r.W) / float64(r.H)
	if math.Abs(pixelRatio/want-1) > cropTolerance {
		return "The crop does not match the chosen shape."
	}
	return ""
}

// Smallest crops: a crop must keep at least a tenth of the image on each side
// and 320 pixels on its longer side, so a variant is never a blown up speck.
const (
	MinCropFraction = 0.10
	MinCropLongSide = 320
)

// CropTooSmallMessage is the answer for a crop below the minimum.
const CropTooSmallMessage = "Choose a larger area. The crop must cover at least a tenth of the image across and down, and be at least 320 pixels on its longer side."

// CropTooSmall returns a plain sentence when c (already a valid crop of ratio
// name) is smaller than 10 percent of the image on either side, or has fewer
// than 320 pixels on its longer side. An image too small to give a 320 pixel
// crop of that shape may use its largest one, so it can still be cropped.
func CropTooSmall(name string, c Crop, imgW, imgH int) string {
	if c.W < MinCropFraction-1e-9 || c.H < MinCropFraction-1e-9 {
		return CropTooSmallMessage
	}
	full := CropRect(image.Rect(0, 0, imgW, imgH), name, nil)
	need := min(MinCropLongSide, max(full.Dx(), full.Dy()))
	long := max(int(math.Round(c.W*float64(imgW))), int(math.Round(c.H*float64(imgH))))
	if long < need {
		return CropTooSmallMessage
	}
	return ""
}

// CropRect is the pixel rectangle a ratio is cut from: the stored crop, or the
// largest centred rectangle of the ratio that fits.
func CropRect(b image.Rectangle, name string, crops map[string]Crop) image.Rectangle {
	r, ok := ratioByName(name)
	if !ok || r.W == 0 {
		return b
	}
	w, h := b.Dx(), b.Dy()
	if c, has := crops[name]; has {
		x0 := clampInt(int(math.Round(c.X*float64(w))), 0, w-1)
		y0 := clampInt(int(math.Round(c.Y*float64(h))), 0, h-1)
		x1 := clampInt(int(math.Round((c.X+c.W)*float64(w))), x0+1, w)
		y1 := clampInt(int(math.Round((c.Y+c.H)*float64(h))), y0+1, h)
		return image.Rect(b.Min.X+x0, b.Min.Y+y0, b.Min.X+x1, b.Min.Y+y1)
	}
	cw, ch := w, h
	if w*r.H > h*r.W { // wider than the ratio: keep the height
		cw = int(math.Round(float64(h) * float64(r.W) / float64(r.H)))
	} else {
		ch = int(math.Round(float64(w) * float64(r.H) / float64(r.W)))
	}
	cw, ch = clampInt(cw, 1, w), clampInt(ch, 1, h)
	x0, y0 := (w-cw)/2, (h-ch)/2
	return image.Rect(b.Min.X+x0, b.Min.Y+y0, b.Min.X+x0+cw, b.Min.Y+y0+ch)
}

func clampInt(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	return min(max(v, lo), hi)
}

// widthsFor lists the widths to make for a cropped source cw pixels wide:
// none larger than the source, the source's own width when the steps stop well short of it, and at least one.
func widthsFor(cw int) []int {
	var out []int
	for _, w := range Widths {
		if w <= cw {
			out = append(out, w)
		}
	}
	if len(out) == 0 || keepsOwnWidth(cw, out[len(out)-1]) {
		out = append(out, cw)
	}
	return out
}

func subImage(img image.Image, r image.Rectangle) image.Image {
	if si, ok := img.(interface {
		SubImage(image.Rectangle) image.Image
	}); ok {
		return si.SubImage(r)
	}
	return imaging.Crop(img, r)
}

// zeroOrigin returns a picture whose top left corner is (0, 0). A SubImage
// keeps its place in the source, and the encoders read the pixels as if they
// started at the corner, so every picture is normalised before it is encoded.
// A picture that already starts at the corner is returned as it is.
func zeroOrigin(img image.Image) image.Image {
	if img.Bounds().Min == (image.Point{}) {
		return img
	}
	return imaging.Clone(img)
}

// EncodeWebP encodes img as lossy WebP at the library quality and effort.
func EncodeWebP(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := webp.Encode(&buf, zeroOrigin(img), webp.Options{Quality: WebPQuality, Method: WebPEffort}); err != nil {
		return nil, fmt.Errorf("encode webp: %w", err)
	}
	return buf.Bytes(), nil
}

// Variants cuts img into every ratio by its crop and encodes each width as
// WebP. Resizing is Lanczos, widths are never upscaled. ctx is checked between
// pictures so a deadline stops the work.
func Variants(ctx context.Context, img image.Image, crops map[string]Crop) ([]Variant, error) {
	var out []Variant
	for _, ratio := range Ratios {
		vs, err := ratioVariants(ctx, img, ratio, crops)
		if err != nil {
			return nil, err
		}
		out = append(out, vs...)
	}
	if len(out) == 0 {
		return nil, errors.New("no variants made")
	}
	return out, nil
}

// ratioVariants cuts img for one ratio and encodes every width of it.
func ratioVariants(ctx context.Context, img image.Image, ratio Ratio, crops map[string]Crop) ([]Variant, error) {
	var out []Variant
	rect := CropRect(img.Bounds(), ratio.Name, crops)
	src := subImage(img, rect)
	widths := widthsFor(rect.Dx())
	// Resize the big picture once to the largest width, then step down
	// from that: much cheaper than resizing a 40 megapixel source five times.
	top := widths[len(widths)-1]
	stage := src
	if rect.Dx() > top {
		stage = imaging.Resize(src, top, 0, imaging.Lanczos)
	}
	for _, w := range widths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		pic := stage
		if stage.Bounds().Dx() != w {
			pic = imaging.Resize(stage, w, 0, imaging.Lanczos)
		}
		pic = zeroOrigin(pic)
		data, err := EncodeWebP(pic)
		if err != nil {
			return nil, err
		}
		out = append(out, Variant{Ratio: ratio.Name, Width: pic.Bounds().Dx(), Height: pic.Bounds().Dy(), Data: data})
	}
	return out, nil
}

// flatten puts pic on white, with its corner at (0, 0), for formats that
// cannot hold transparency.
func flatten(pic image.Image) *image.NRGBA {
	flat := image.NewNRGBA(image.Rect(0, 0, pic.Bounds().Dx(), pic.Bounds().Dy()))
	draw.Draw(flat, flat.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(flat, flat.Bounds(), pic, pic.Bounds().Min, draw.Over)
	return flat
}

// ShareJPEG makes the picture for social previews: the original shape, at most
// 1200 pixels wide, on white where the source is see through.
func ShareJPEG(img image.Image) ([]byte, int, int, error) {
	pic := img
	if img.Bounds().Dx() > ShareWidth {
		pic = imaging.Resize(img, ShareWidth, 0, imaging.Lanczos)
	}
	flat := flatten(pic)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, flat, &jpeg.Options{Quality: ShareQuality}); err != nil {
		return nil, 0, 0, fmt.Errorf("encode share picture: %w", err)
	}
	return buf.Bytes(), flat.Bounds().Dx(), flat.Bounds().Dy(), nil
}
