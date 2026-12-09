package invoicepdf

// The papers wear the new store's look (store frontend src/v2/palette.ts): Maison's warm ink instead of pure
// black, warm greys and a warm hairline. Everything stays on white, with no filled boxes, so a
// print costs no extra ink. Barcodes keep pure black (drawBars), the colour every scanner reads best.
type rgb struct{ r, g, b uint8 }

var (
	inkRGB   = rgb{0x15, 0x14, 0x12}
	mutedRGB = rgb{0x6b, 0x66, 0x5e}
	hairRGB  = rgb{0xd6, 0xd1, 0xc8} // a shade darker than the store's #e4e0d8, so a hairline survives a printer
)

// display is the store's headline face, Cormorant Garamond, for a paper's title only. The wordmark is the logo and
// keeps the serif (Gelasio), as on the store; amounts and names stay in the serif too, whose figures line up.
const display = "cormorant"

func (p *page) textColor(c rgb)   { p.pdf.SetTextColor(c.r, c.g, c.b) }
func (p *page) strokeColor(c rgb) { p.pdf.SetStrokeColor(c.r, c.g, c.b) }
func (p *page) fillColor(c rgb)   { p.pdf.SetFillColor(c.r, c.g, c.b) }
