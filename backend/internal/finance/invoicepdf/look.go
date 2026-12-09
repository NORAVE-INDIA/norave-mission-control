package invoicepdf

import "golang.org/x/image/font/sfnt"

// The papers wear the new store's look (store frontend src/v2/palette.ts): Maison's warm ink instead of pure
// black, warm greys, a warm hairline and the paper tone for the one rounded panel. Everything stays on white so a
// print costs no extra ink. Barcodes keep pure black (drawBars), the colour every scanner reads best.
type rgb struct{ r, g, b uint8 }

var (
	inkRGB   = rgb{0x15, 0x14, 0x12}
	mutedRGB = rgb{0x6b, 0x66, 0x5e}
	hairRGB  = rgb{0xd6, 0xd1, 0xc8} // a shade darker than the store's #e4e0d8, so a hairline survives a printer
	paperRGB = rgb{0xf4, 0xf3, 0xf0}
)

// display is the store's headline face, Cormorant Garamond, for the wordmark and a paper's title only: it draws
// old style figures, so amounts and names stay in the serif (Gelasio), whose figures line up.
const display = "cormorant"

func (p *page) textColor(c rgb)   { p.pdf.SetTextColor(c.r, c.g, c.b) }
func (p *page) strokeColor(c rgb) { p.pdf.SetStrokeColor(c.r, c.g, c.b) }
func (p *page) fillColor(c rgb)   { p.pdf.SetFillColor(c.r, c.g, c.b) }

// panel fills a rounded paper panel, the store's card corner scaled to paper, behind something worth finding fast.
func (p *page) panel(x0, y0, x1, y1, radius float64) {
	p.fillColor(paperRGB)
	p.fail(p.pdf.Rectangle(x0, y0, x1, y1, "F", radius, 12))
}

// wordmarkFace is the headline face when it carries every letter of the brand name, else the serif: the headline
// file holds Latin letters only, and a letter it lacks would silently drop out of the wordmark.
func wordmarkFace(s string) string {
	fonts, err := cardFonts()
	if err != nil {
		return serif
	}
	var buf sfnt.Buffer
	for _, r := range s {
		if i, err := fonts[display].GlyphIndex(&buf, r); r != ' ' && (err != nil || i == 0) {
			return serif
		}
	}
	return display
}
