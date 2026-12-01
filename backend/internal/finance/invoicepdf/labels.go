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
	MRPPaise                     int64
	Net                          string // "1 pair"
	MadeKind                     string // "Manufactured" or "Imported"
	Made                         string // "Nov 2026"
	Country                      string
	Maker, MakerAddress          string
	CareName, CarePhone          string
	CareEmail                    string
}

// Sheets the labels print on: six to an A4 sheet with cut marks, or two to a 4 by 6 inch label.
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

// RenderLabels prints the piece labels. brand is the brand as the store shows it (NORAVÉ); test marks a test
// order's labels so they never go on a real box by mistake.
func RenderLabels(labels []PieceLabel, sheet, brand string, test bool) ([]byte, error) {
	if len(labels) == 0 {
		return nil, ErrNoLabels
	}
	size, cols, rows := *gopdf.PageSizeA4, 2, 3
	if sheet == SheetLabel {
		size, cols, rows = gopdf.Rect{W: labelW, H: 2 * labelH}, 1, 2
	}
	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: size, Unit: gopdf.UnitPT})
	pdf.SetInfo(gopdf.PdfInfo{Title: "Piece labels", Creator: "NORAVE Mission Control", Producer: "NORAVE Mission Control"})
	for _, fam := range fontOrder {
		data, err := fontFiles.ReadFile(fontsByFamily[fam])
		if err != nil {
			return nil, fmt.Errorf("invoicepdf: read font %s: %w", fam, err)
		}
		if err := pdf.AddTTFFontData(fam, data); err != nil {
			return nil, fmt.Errorf("invoicepdf: add font %s: %w", fam, err)
		}
	}
	p := &page{pdf: pdf, d: Doc{Seller: Seller{BrandName: brand}}}
	x0, y0 := (size.W-float64(cols)*labelW)/2, (size.H-float64(rows)*labelH)/2
	per := cols * rows
	for i, l := range labels {
		if i%per == 0 {
			pdf.AddPage()
			p.cuts(x0, y0, cols, rows, sheet != SheetLabel)
		}
		at := i % per
		p.pieceLabel(x0+float64(at%cols)*labelW, y0+float64(at/cols)*labelH, l, test)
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

// cuts marks where to cut: short marks outside the grid on A4, a light line between the two labels of a 4 by 6.
func (p *page) cuts(x0, y0 float64, cols, rows int, marks bool) {
	p.pdf.SetLineWidth(0.4)
	if !marks {
		p.pdf.SetStrokeColor(0xc8, 0xc8, 0xc8)
		p.pdf.SetLineType("dashed")
		p.pdf.Line(x0+6, y0+labelH, x0+labelW-6, y0+labelH)
		p.pdf.SetLineType("")
		return
	}
	p.pdf.SetStrokeColor(0, 0, 0)
	const gap, mark = 3.0, 8.0
	x1, y1 := x0+float64(cols)*labelW, y0+float64(rows)*labelH
	for c := 0; c <= cols; c++ {
		x := x0 + float64(c)*labelW
		p.pdf.Line(x, y0-gap-mark, x, y0-gap)
		p.pdf.Line(x, y1+gap, x, y1+gap+mark)
	}
	for r := 0; r <= rows; r++ {
		y := y0 + float64(r)*labelH
		p.pdf.Line(x0-gap-mark, y, x0-gap, y)
		p.pdf.Line(x1+gap, y, x1+gap+mark, y)
	}
}

// hair is a hairline across one label.
func (p *page) hair(x, y, w float64) {
	p.pdf.SetLineWidth(0.4)
	p.pdf.SetStrokeColor(0xc8, 0xc8, 0xc8)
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

	// The SKU barcode (the one S17 scans) and the declarations beside it.
	barW := 150.0
	p.barcode(in, y+90, barW, 30, l.SKU)
	p.font(sans, 6.5, 1.2, ink)
	p.spaced(in, y+123, barW, l.SKU, 1.2, gopdf.Center)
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
	p.text(in, y+156, half, l.Maker, gopdf.Left)
	p.font(sans, 6, 0, muted)
	for i, line := range firstLines(p.wrap(l.MakerAddress, half), 4) {
		p.text(in, y+165+float64(i)*p.lead(), half, line, gopdf.Left)
	}
	cx := in + half + 12
	p.label(cx, y+148, half, "Consumer care", gopdf.Left)
	p.font(sans, 6.5, 0, ink)
	p.text(cx, y+156, half, l.CareName, gopdf.Left)
	p.font(sans, 6, 0, muted)
	for i, line := range firstLines([]string{l.CarePhone, l.CareEmail}, 2) {
		p.text(cx, y+165+float64(i)*p.lead(), half, line, gopdf.Left)
	}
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
	n := code.Bounds().Dx()
	m := w / float64(n)
	p.pdf.SetFillColor(0, 0, 0)
	for i := 0; i < n; {
		if !isBar(code.At(i, 0)) {
			i++
			continue
		}
		j := i
		for j < n && isBar(code.At(j, 0)) {
			j++
		}
		p.pdf.RectFromUpperLeftWithStyle(x+float64(i)*m, y, float64(j-i)*m, h, "F")
		i = j
	}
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
