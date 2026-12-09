package invoicepdf

import (
	"errors"
	"fmt"
	"image/color"
	"strings"

	"github.com/boombuler/barcode/code128"
	"github.com/signintech/gopdf"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
)

// PieceLabel is what one piece's own label prints (13c-5, Legal Metrology): what the piece is, the SKU as a barcode,
// and the declarations its box must carry. Every text is ready to print.
type PieceLabel struct {
	Product, Size, Colour, Piece string
	SKU                          string
	// Barcode is the size's EAN-13 (S17c), printed instead of the SKU barcode so Mission Control's scanner finds the
	// size from the box; "" prints the SKU as Code 128 as before.
	Barcode             string
	MRPPaise            int64
	Net                 string // "1 pair"
	MadeKind            string // "Manufactured" or "Imported"
	Made                string // "Nov 2026"
	Country             string
	Maker, MakerAddress string
	CareName, CarePhone string
	CareEmail           string
	// Order is the order the piece belongs to ("NRV-1042"), and Piece n of Pieces its place in it; on the label
	// printer they print as the order tag under the label, so no sticker is left half blank.
	Order           string
	PieceNo, Pieces int
}

// Sheets the labels print on: six to an A4 sheet with cut marks, or on a 4 by 6 inch label the piece's label above
// its order tag, cut apart along the line between them.
const (
	SheetA4    = "a4"
	SheetLabel = "4x6"
)

// Each label is 4 by 3 inches.
const (
	labelW   = 288.0
	labelH   = 216.0
	labelPad = 14.0
)

// ErrNoLabels is a print with nothing on it.
var ErrNoLabels = errors.New("invoicepdf: no piece labels to print")

// LabelProblem is a piece whose details do not fit a label that scans and reads well, in words for the team.
type LabelProblem struct {
	Product string
	What    string // "its SKU is too long for a barcode that scans"
}

func (e *LabelProblem) Error() string { return e.Product + ": " + e.What }

// minModule is the thinnest bar a 203 dpi label printer and a phone scanner still read (about 0.25 mm).
const minModule = 0.7

// barW is the width the barcode may take on a label.
const barW = 150.0

// RenderLabels prints the piece labels. brand is the brand as the store shows it (NORAVÉ); test marks a test
// order's labels so they never go on a real box by mistake.
func RenderLabels(labels []PieceLabel, sheet, brand string, test bool) ([]byte, error) {
	if len(labels) == 0 {
		return nil, ErrNoLabels
	}
	size, cols, rows := *gopdf.PageSizeA4, 2, 3
	if sheet == SheetLabel {
		size, cols, rows = gopdf.Rect{W: labelW, H: 2 * labelH}, 1, 1
	}
	pdf, err := startPDF(size, "Piece labels")
	if err != nil {
		return nil, err
	}
	p := &page{pdf: pdf, d: Doc{Seller: Seller{BrandName: brand}}}
	x0, y0 := (size.W-float64(cols)*labelW)/2, (size.H-float64(rows)*labelH)/2
	if sheet == SheetLabel {
		x0, y0 = 0, 0
	}
	per := cols * rows
	for _, l := range labels {
		if err := p.fits(l); err != nil {
			return nil, err
		}
	}
	for i, l := range labels {
		if i%per == 0 {
			pdf.AddPage()
			p.cuts(x0, y0, cols, rows, sheet != SheetLabel)
		}
		at := i % per
		p.pieceLabel(x0+float64(at%cols)*labelW, y0+float64(at/cols)*labelH, l, test)
		if sheet == SheetLabel {
			p.orderTag(0, labelH, l, test)
		}
	}
	if p.err != nil {
		return nil, fmt.Errorf("invoicepdf: %w", p.err)
	}
	out, err := pdf.GetBytesPdfReturnErr()
	if err != nil {
		return nil, fmt.Errorf("invoicepdf: write: %w", err)
	}
	return out, nil
}

// cuts marks where to cut: short marks outside the grid on A4, a light line between the label and its order tag on a
// 4 by 6.
func (p *page) cuts(x0, y0 float64, cols, rows int, marks bool) {
	p.pdf.SetLineWidth(0.4)
	if !marks {
		p.strokeColor(hairRGB)
		p.pdf.SetLineType("dashed")
		p.pdf.Line(x0+6, y0+labelH, x0+labelW-6, y0+labelH)
		p.pdf.SetLineType("")
		return
	}
	p.strokeColor(inkRGB)
	const gap, mark, edge = 3.0, 8.0, 5.0 // edge keeps the row marks 5 to 8 mm in from the paper, where printers print
	x1, y1 := x0+float64(cols)*labelW, y0+float64(rows)*labelH
	for c := 0; c <= cols; c++ {
		x := x0 + float64(c)*labelW
		p.pdf.Line(x, y0-gap-mark, x, y0-gap)
		p.pdf.Line(x, y1+gap, x, y1+gap+mark)
	}
	// The sheet is nearly as wide as A4, so the row marks sit inside the labels' own blank edge, where every printer
	// prints, instead of beside the sheet.
	for r := 0; r <= rows; r++ {
		y := y0 + float64(r)*labelH
		p.pdf.Line(x0+edge, y, x0+edge+mark, y)
		p.pdf.Line(x1-edge-mark, y, x1-edge, y)
	}
}

// hair is a hairline across one label.
func (p *page) hair(x, y, w float64) {
	p.pdf.SetLineWidth(0.4)
	p.strokeColor(hairRGB)
	p.pdf.Line(x, y, x+w, y)
}

// pieceLabel draws one label with its top left corner at (x, y).
func (p *page) pieceLabel(x, y float64, l PieceLabel, test bool) {
	in, w := x+labelPad, labelW-2*labelPad
	// The lockup, as on the invoice and the store's header.
	p.diamond(x+labelW/2, y+17, 3)
	p.font(serif, 10, 4.5, ink)
	p.spaced(in, y+23, w, p.wordmark(), 4.5, gopdf.Center)
	if test {
		p.label(in, y+12, w, "Test", gopdf.Right)
	}
	p.hair(in, y+43, w)

	// What the piece is, and its price.
	priceW := 84.0
	p.font(serif, 10.5, 0, ink)
	p.text(in, y+50, w-priceW, oneLine(p, l.Product, w-priceW-6), gopdf.Left)
	p.font(sans, 6.5, 0, muted)
	p.text(in, y+65, w-priceW, oneLine(p, joinNonEmpty([]string{l.Size, l.Colour, l.Piece}, " · "), w-priceW-6), gopdf.Left)
	p.label(in+w-priceW, y+50, priceW, "MRP", gopdf.Right)
	p.font(serif, 11, 0, ink)
	p.text(in+w-priceW, y+58, priceW, catalog.FormatRupees(l.MRPPaise), gopdf.Right)
	p.font(sans, 5.5, 0, muted)
	p.text(in+w-priceW, y+73, priceW, "Inclusive of all taxes", gopdf.Right)

	// The size's barcode, the one Mission Control's scanner reads (the SKU's own when it has none yet), and the
	// declarations beside it.
	if l.Barcode != "" {
		p.ean13(in, y+90, barW, 28, l.Barcode)
		p.font(sans, 6.5, 1.2, ink)
		p.spaced(in, y+120, barW, eanDigits(l.Barcode), 1.2, gopdf.Center)
		p.font(sans, 5.5, 0.4, muted)
		p.spaced(in, y+129, barW, oneLine(p, l.SKU, barW), 0.4, gopdf.Center)
	} else {
		p.barcode(in, y+90, barW, 30, l.SKU)
		p.caption(in, y+123, l.SKU)
	}
	fx, fw := in+barW+18, w-barW-18
	facts := [][2]string{{"Net quantity", l.Net}, {l.MadeKind, l.Made}, {"Country of origin", l.Country}}
	for i, f := range facts {
		fy := y + 88 + float64(i)*16
		p.label(fx, fy, fw, f[0], gopdf.Left)
		p.font(sans, 6.5, 0, ink)
		p.text(fx, fy+6, fw, f[1], gopdf.Left)
	}
	p.hair(in, y+140, w)

	// Who made and packed it, and who to call.
	half := (w - 12) / 2
	p.label(in, y+148, half, "Made and packed by", gopdf.Left)
	p.font(sans, 6.5, 0, ink)
	p.text(in, y+156, half, oneLine(p, l.Maker, half), gopdf.Left)
	lines, _ := p.addressLines(l.MakerAddress, half)
	for i, line := range lines {
		p.text(in, y+165+float64(i)*p.lead(), half, line, gopdf.Left)
	}
	cx := in + half + 12
	p.label(cx, y+148, half, "Consumer care", gopdf.Left)
	p.font(sans, 6.5, 0, ink)
	p.text(cx, y+156, half, oneLine(p, l.CareName, half), gopdf.Left)
	p.font(sans, 6, 0, muted)
	for i, line := range firstLines([]string{l.CarePhone, l.CareEmail}, 2) {
		p.text(cx, y+165+float64(i)*p.lead(), half, oneLine(p, line, half), gopdf.Left)
	}
}

// orderTag draws the order a piece belongs to under its label on a 4 by 6, with the order number as a barcode that
// Mission Control's search opens, so a packed box and its order are matched at a glance or a scan.
func (p *page) orderTag(x, y float64, l PieceLabel, test bool) {
	if l.Order == "" {
		return
	}
	in, w := x+labelPad, labelW-2*labelPad
	p.diamond(x+labelW/2, y+17, 3)
	p.font(serif, 10, 4.5, ink)
	p.spaced(in, y+23, w, p.wordmark(), 4.5, gopdf.Center)
	if test {
		p.label(in, y+12, w, "Test", gopdf.Right)
	}
	p.hair(in, y+43, w)
	p.label(in, y+56, w, "Order", gopdf.Center)
	p.font(serif, 22, 1.5, ink)
	p.spaced(in, y+66, w, l.Order, 1.5, gopdf.Center)
	p.barcode(in+(w-barW)/2, y+100, barW, 34, l.Order)
	p.font(sans, 6.5, 0, muted)
	what := oneLine(p, joinNonEmpty([]string{l.Product, l.Size}, ", "), w)
	if l.Pieces > 0 {
		what = fmt.Sprintf("Piece %d of %d", l.PieceNo, l.Pieces) + " · " + what
		what = oneLine(p, what, w)
	}
	p.text(in, y+146, w, what, gopdf.Center)
}

// addressMaxLines is how many address lines fit between the maker's name and the foot of the label.
const addressMaxLines = 5

// addressSizes are the sizes the maker's address may shrink to, so a long one still prints whole.
var addressSizes = []float64{6, 5.5, 5}

// addressLines sets the font to the largest size at which the whole address fits, and returns its lines; ok is
// false when even the smallest size does not fit.
func (p *page) addressLines(addr string, w float64) (lines []string, ok bool) {
	for _, size := range addressSizes {
		p.font(sans, size, 0, muted)
		if lines = firstLines(p.wrap(addr, w), addressMaxLines+1); len(lines) <= addressMaxLines {
			return lines, true
		}
	}
	return lines[:addressMaxLines], false
}

// fits refuses a label that would print a barcode no scanner reads or an address cut short.
func (p *page) fits(l PieceLabel) error {
	if l.Order != "" {
		if code, err := code128.Encode(l.Order); err != nil || barW/float64(code.Bounds().Dx()) < minModule {
			return &LabelProblem{Product: l.Product, What: "its order number " + l.Order + " does not fit a barcode that scans"}
		}
	}
	if l.Barcode != "" {
		if _, err := eanBars(l.Barcode); err != nil {
			return &LabelProblem{Product: l.Product, What: "its barcode " + l.Barcode + " is not a valid EAN-13"}
		}
		return p.fitsAddress(l)
	}
	code, err := code128.Encode(l.SKU)
	if err != nil {
		return &LabelProblem{Product: l.Product, What: "its SKU " + l.SKU + " has a letter a barcode cannot carry"}
	}
	if barW/float64(code.Bounds().Dx()) < minModule {
		return &LabelProblem{Product: l.Product, What: "its SKU " + l.SKU + " is too long for a barcode that scans on a box label"}
	}
	return p.fitsAddress(l)
}

func (p *page) fitsAddress(l PieceLabel) error {
	if _, ok := p.addressLines(l.MakerAddress, (labelW-2*labelPad-12)/2); !ok {
		return &LabelProblem{Product: l.Product, What: "the maker's address is too long for the label"}
	}
	return p.err
}

// caption writes the SKU under its barcode, closing up its letters (and then its size) until it fits the bars.
func (p *page) caption(x, y float64, sku string) {
	steps := []struct{ size, spacing float64 }{{6.5, 1.2}, {6.5, 0.4}, {5.5, 0}}
	pick := steps[len(steps)-1]
	for _, f := range steps {
		p.font(sans, f.size, f.spacing, ink)
		if w, err := p.pdf.MeasureTextWidth(sku); err == nil && w+f.spacing*float64(len([]rune(sku))) <= barW {
			pick = f
			break
		}
	}
	p.font(sans, pick.size, pick.spacing, ink)
	p.spaced(x, y, barW, sku, pick.spacing, gopdf.Center)
}

// barcode draws s as Code 128 in vector bars, so it scans sharp at any printer's resolution.
func (p *page) barcode(x, y, w, h float64, s string) {
	if s == "" || p.err != nil {
		return
	}
	code, err := code128.Encode(s)
	if err != nil {
		p.fail(fmt.Errorf("barcode for %s: %w", s, err))
		return
	}
	p.drawBars(barsOf(code, x, w/float64(code.Bounds().Dx())), y, h)
}

func isBar(c color.Color) bool {
	r, _, _, _ := c.RGBA()
	return r < 0x8000
}

// oneLine shortens s with an ellipsis until it fits w in the current font.
func oneLine(p *page, s string, w float64) string {
	lines := p.wrap(s, w)
	if len(lines) <= 1 {
		return s
	}
	cut := []rune(lines[0])
	for len(cut) > 0 {
		t := strings.TrimSpace(string(cut)) + "…"
		if tw, err := p.pdf.MeasureTextWidth(t); err == nil && tw <= w {
			return t
		}
		cut = cut[:len(cut)-1]
	}
	return lines[0]
}

func firstLines(lines []string, n int) []string {
	out := make([]string, 0, n)
	for _, l := range lines {
		if strings.TrimSpace(l) != "" && len(out) < n {
			out = append(out, l)
		}
	}
	return out
}
