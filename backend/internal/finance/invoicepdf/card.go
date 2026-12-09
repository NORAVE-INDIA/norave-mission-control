package invoicepdf

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/signintech/gopdf"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

// The visiting card (Phase 17d2), moved here from the workspace portal, where Chrome drew it on the owner's Mac. One
// layout in points is drawn twice: into a PDF for the print shop (the front, then the back) and into a PNG of one
// side at 600 dpi for a phone or a chat. Fonts are the papers' own, so the card matches the invoice.

// Card is what a visiting card says. Brand is the brand as the store shows it (NORAVÉ), Subtext the line under it on
// the front (ESTD 2026), Tagline the line under the small lockup on the back.
type Card struct {
	Brand, Subtext, Tagline string
	Name, Title             string
	Phone, Email            string
	Shop, Instagram         string
}

// The international card size: 89 by 51 mm, with a 4 mm margin kept clear.
const (
	cardW      = 89 * mm
	cardH      = 51 * mm
	cardMargin = 4.2 * mm
	cardDPI    = 600
)

var (
	cardInk   = color.Gray{Y: 0x11}
	cardMuted = color.Gray{Y: 0x7a}
	cardHair  = color.Gray{Y: 0xd4}
)

type cardFont struct {
	family        string
	size, spacing float64
	muted         bool
}

// cardPen is what the layout draws with; the PDF and the PNG each have one. y is the top of a line of text.
type cardPen interface {
	width(s string, f cardFont) float64
	text(x, y float64, s string, f cardFont)
	diamond(cx, cy, r float64)
	hair(x1, x2, y float64)
}

// at gives the left edge of s placed at x by align: x is the left, the centre or the right edge.
func at(p cardPen, x float64, s string, f cardFont, align int) float64 {
	switch align {
	case gopdf.Center:
		return x - p.width(s, f)/2
	case gopdf.Right:
		return x - p.width(s, f)
	}
	return x
}

func write(p cardPen, x, y float64, s string, f cardFont, align int) {
	if s != "" {
		p.text(at(p, x, s, f, align), y, s, f)
	}
}

// cardFront is the lockup alone, in the middle: the diamond over the wordmark, the subtext under it.
func cardFront(p cardPen, c Card) {
	cx := cardW / 2
	p.diamond(cx, cardH/2-17, 2.6)
	write(p, cx, cardH/2-11, strings.ToUpper(c.Brand), cardFont{serif, 15, 5, false}, gopdf.Center)
	write(p, cx, cardH/2+10, strings.ToUpper(c.Subtext), cardFont{sans, 4.6, 2.2, true}, gopdf.Center)
}

// cardBack is the person at the top left, the small lockup at the top right, the phone and email low on the left, and
// a hairline over the shop and Instagram.
func cardBack(p cardPen, c Card) {
	left, right := cardMargin, cardW-cardMargin
	write(p, left, cardMargin-1, c.Name, cardFont{serif, 12.5, 0.2, false}, gopdf.Left)
	write(p, left, cardMargin+16, strings.ToUpper(c.Title), cardFont{sans, 5, 2.2, true}, gopdf.Left)

	tag := cardFont{sans, 4.4, 1.9, true}
	mark := cardFont{serif, 8.6, 2.6, false}
	// The small lockup is centred over its tagline, the tagline set against the right margin.
	cx := right - p.width(strings.ToUpper(c.Tagline), tag)/2
	if c.Tagline == "" {
		cx = right - p.width(strings.ToUpper(c.Brand), mark)/2
	}
	p.diamond(cx, cardMargin+1.2, 1.6)
	write(p, cx, cardMargin+6.8, strings.ToUpper(c.Brand), mark, gopdf.Center)
	write(p, right, cardMargin+19.6, strings.ToUpper(c.Tagline), tag, gopdf.Right)

	body := cardFont{sans, 6.4, 0, false}
	write(p, left, cardH-46, c.Phone, body, gopdf.Left)
	write(p, left, cardH-36, c.Email, body, gopdf.Left)
	hairY := cardH - 22.5
	p.hair(left, right, hairY)
	key, val := cardFont{sans, 5, 0.2, true}, cardFont{sans, 5, 0.2, false}
	y := hairY + 6
	if c.Shop != "" {
		write(p, left, y, "Shop", key, gopdf.Left)
		write(p, left+p.width("Shop", key)+4, y, c.Shop, val, gopdf.Left)
	}
	if c.Instagram != "" {
		write(p, right, y, c.Instagram, val, gopdf.Right)
		write(p, right-p.width(c.Instagram, val)-4, y, "Instagram", key, gopdf.Right)
	}
}

// cardFonts are the faces whose letters are checked before printing (the card's two, and the headline face), read once.
var cardFonts = sync.OnceValues(func() (map[string]*opentype.Font, error) {
	out := map[string]*opentype.Font{}
	for _, fam := range []string{sans, serif, display} {
		data, err := fontFiles.ReadFile(fontsByFamily[fam])
		if err != nil {
			return nil, fmt.Errorf("invoicepdf: read font %s: %w", fam, err)
		}
		if out[fam], err = opentype.Parse(data); err != nil {
			return nil, fmt.Errorf("invoicepdf: read font %s: %w", fam, err)
		}
	}
	return out, nil
})

// CardCanPrint says whether every letter of s is in the face its line prints in (the serif for the name, the sans
// for the rest), so a missing letter, an emoji say, is refused instead of printing as an empty box.
func CardCanPrint(s string, nameLine bool) bool {
	fonts, err := cardFonts()
	if err != nil {
		return false
	}
	f := fonts[sans]
	if nameLine {
		f = fonts[serif]
	}
	var buf sfnt.Buffer
	for _, r := range s {
		if r == ' ' {
			continue
		}
		if i, err := f.GlyphIndex(&buf, r); err != nil || i == 0 {
			return false
		}
	}
	return true
}

// pdfPen draws onto a gopdf page.
type pdfPen struct {
	pdf *gopdf.GoPdf
	err error
}

func (p *pdfPen) use(f cardFont) {
	if p.err == nil {
		p.err = p.pdf.SetFont(f.family, "", f.size)
	}
	if p.err == nil {
		p.err = p.pdf.SetCharSpacing(f.spacing)
	}
}

func (p *pdfPen) width(s string, f cardFont) float64 {
	p.use(cardFont{f.family, f.size, 0, f.muted})
	w, err := p.pdf.MeasureTextWidth(s)
	if err != nil && p.err == nil {
		p.err = err
	}
	return w + f.spacing*float64(max(utf8.RuneCountInString(s)-1, 0))
}

func (p *pdfPen) text(x, y float64, s string, f cardFont) {
	p.use(f)
	c := cardInk
	if f.muted {
		c = cardMuted
	}
	p.pdf.SetTextColor(c.Y, c.Y, c.Y)
	p.pdf.SetXY(x, y)
	if err := p.pdf.CellWithOption(&gopdf.Rect{W: cardW, H: f.size * 1.4}, s, gopdf.CellOption{Align: gopdf.Left | gopdf.Top}); err != nil && p.err == nil {
		p.err = err
	}
}

func (p *pdfPen) diamond(cx, cy, r float64) {
	p.pdf.SetFillColor(cardInk.Y, cardInk.Y, cardInk.Y)
	p.pdf.Polygon([]gopdf.Point{{X: cx, Y: cy - r}, {X: cx + r, Y: cy}, {X: cx, Y: cy + r}, {X: cx - r, Y: cy}}, "F")
}

func (p *pdfPen) hair(x1, x2, y float64) {
	p.pdf.SetLineWidth(0.4)
	p.pdf.SetStrokeColor(cardHair.Y, cardHair.Y, cardHair.Y)
	p.pdf.Line(x1, y, x2, y)
}

// RenderCardPDF is the card for the print shop: the front, then the back, each its own page at the card's size.
func RenderCardPDF(c Card) ([]byte, error) {
	pdf, err := startPDF(gopdf.Rect{W: cardW, H: cardH}, "Visiting card")
	if err != nil {
		return nil, err
	}
	p := &pdfPen{pdf: pdf}
	pdf.AddPage()
	cardFront(p, c)
	pdf.AddPage()
	cardBack(p, c)
	if p.err != nil {
		return nil, fmt.Errorf("invoicepdf: draw the card: %w", p.err)
	}
	var b bytes.Buffer
	if _, err := pdf.WriteTo(&b); err != nil {
		return nil, fmt.Errorf("invoicepdf: write the card: %w", err)
	}
	return b.Bytes(), nil
}

// pngPen draws onto an image, scale pixels to a point.
type pngPen struct {
	img   *image.RGBA
	scale float64
	fonts map[string]*opentype.Font
	faces map[cardFont]font.Face
	err   error
}

func (p *pngPen) face(f cardFont) font.Face {
	key := cardFont{f.family, f.size, 0, false}
	if face, ok := p.faces[key]; ok {
		return face
	}
	face, err := opentype.NewFace(p.fonts[f.family], &opentype.FaceOptions{Size: f.size * p.scale, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		if p.err == nil {
			p.err = err
		}
		return nil
	}
	p.faces[key] = face
	return face
}

func (p *pngPen) width(s string, f cardFont) float64 {
	face := p.face(f)
	if face == nil {
		return 0
	}
	return float64(font.MeasureString(face, s))/64/p.scale + f.spacing*float64(max(utf8.RuneCountInString(s)-1, 0))
}

func (p *pngPen) text(x, y float64, s string, f cardFont) {
	face := p.face(f)
	if face == nil {
		return
	}
	c := cardInk
	if f.muted {
		c = cardMuted
	}
	d := font.Drawer{Dst: p.img, Src: image.NewUniform(c), Face: face}
	// gopdf sets a top aligned line with its baseline one ascent below the top; the same here.
	base := y*p.scale + float64(face.Metrics().Ascent)/64
	pen := x * p.scale
	for _, r := range s {
		d.Dot = fixed.Point26_6{X: fixed.Int26_6(pen * 64), Y: fixed.Int26_6(base * 64)}
		d.DrawString(string(r))
		adv, _ := face.GlyphAdvance(r)
		pen += float64(adv)/64 + f.spacing*p.scale
	}
}

func (p *pngPen) diamond(cx, cy, r float64) {
	b := p.img.Bounds()
	z := vector.NewRasterizer(b.Dx(), b.Dy())
	s := float32(p.scale)
	z.MoveTo(float32(cx)*s, float32(cy-r)*s)
	z.LineTo(float32(cx+r)*s, float32(cy)*s)
	z.LineTo(float32(cx)*s, float32(cy+r)*s)
	z.LineTo(float32(cx-r)*s, float32(cy)*s)
	z.ClosePath()
	z.Draw(p.img, b, image.NewUniform(cardInk), image.Point{})
}

func (p *pngPen) hair(x1, x2, y float64) {
	h := max(int(0.4*p.scale+0.5), 1)
	top := int(y*p.scale) - h/2
	draw.Draw(p.img, image.Rect(int(x1*p.scale), top, int(x2*p.scale), top+h), image.NewUniform(cardHair), image.Point{}, draw.Src)
}

// RenderCardPNG is one side of the card ("front" or "back") at 600 dpi, on white.
func RenderCardPNG(c Card, side string) ([]byte, error) {
	scale := float64(cardDPI) / 72
	img := image.NewRGBA(image.Rect(0, 0, int(cardW*scale+0.5), int(cardH*scale+0.5)))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	fonts, err := cardFonts()
	if err != nil {
		return nil, err
	}
	p := &pngPen{img: img, scale: scale, fonts: fonts, faces: map[cardFont]font.Face{}}
	if side == "front" {
		cardFront(p, c)
	} else {
		cardBack(p, c)
	}
	for _, f := range p.faces {
		_ = f.Close()
	}
	if p.err != nil {
		return nil, fmt.Errorf("invoicepdf: draw the card: %w", p.err)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return nil, fmt.Errorf("invoicepdf: write the card png: %w", err)
	}
	return b.Bytes(), nil
}
