package invoicepdf

import (
	"errors"
	"fmt"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/ean"
	"github.com/signintech/gopdf"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
)

// Sheets size stickers print on: an A4 sheet of 65 (5 across, 13 down, 38.1 by 21.2 mm, the common office label
// sheet) or a label printer's 50 by 25 mm roll, one sticker a page.
const (
	SheetStickersA4 = "a4"
	SheetRoll       = "roll"
	// StickersPerA4 is how many stickers an A4 sheet holds, for starting part way down a used sheet.
	StickersPerA4 = 65
)

const mm = 72 / 25.4

// The A4 sheet of 65: margins and pitch of the common 38.1 by 21.2 mm sheet.
var a4Stickers = struct{ w, h, left, top, pitchX, pitchY float64 }{
	w: 38.1 * mm, h: 21.2 * mm, left: 4.65 * mm, top: 10.7 * mm, pitchX: 40.64 * mm, pitchY: 21.2 * mm,
}

var roll = struct{ w, h float64 }{w: 50 * mm, h: 25 * mm}

// EAN-13 bars: the thinnest bar a shop scanner reads is 0.264 mm (80% of the standard size); the standard 0.33 mm is
// the most a sticker needs. Quiet zones of 11 and 7 bar widths stay white either side.
const (
	eanMinModule = 0.264 * mm
	eanMaxModule = 0.33 * mm
	eanModules   = 95
	eanQuietL    = 11
	eanQuietR    = 7
)

// ErrNoSizeLabels is a print with nothing on it.
var ErrNoSizeLabels = errors.New("invoicepdf: no size labels to print")

// RenderSizeLabels prints the stickers. skip leaves that many stickers blank at the start of an A4 sheet that was
// used before. brand is the brand as the store shows it (NORAVÉ).
func RenderSizeLabels(labels []catalog.SizeLabel, sheet, brand string, skip int) ([]byte, error) {
	if len(labels) == 0 {
		return nil, ErrNoSizeLabels
	}
	w, h := a4Stickers.w, a4Stickers.h
	size := *gopdf.PageSizeA4
	if sheet == SheetRoll {
		w, h, skip = roll.w, roll.h, 0
		size = gopdf.Rect{W: roll.w, H: roll.h}
	}
	if skip < 0 || skip >= StickersPerA4 {
		skip = 0
	}
	for _, l := range labels {
		if _, err := eanBars(l.Barcode); err != nil {
			return nil, &LabelProblem{Product: l.Product, What: "its barcode " + l.Barcode + " is not a valid EAN-13"}
		}
	}
	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: size, Unit: gopdf.UnitPT})
	pdf.SetInfo(gopdf.PdfInfo{Title: "Barcode labels", Creator: "NORAVE Mission Control", Producer: "NORAVE Mission Control"})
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
	for i, l := range labels {
		if sheet == SheetRoll {
			pdf.AddPage()
			p.sizeSticker(0, 0, w, h, l)
			continue
		}
		at := (i + skip) % StickersPerA4
		if i == 0 || at == 0 {
			pdf.AddPage()
		}
		x := a4Stickers.left + float64(at%5)*a4Stickers.pitchX
		y := a4Stickers.top + float64(at/5)*a4Stickers.pitchY
		p.sizeSticker(x, y, w, h, l)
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

// stickerPad is the white edge of a sticker, wider on a bigger one.
func stickerPad(h float64) float64 { return 3.2 * h / 60 }

// sizeSticker draws one sticker with its top left corner at (x, y): the lockup, what the piece is and its MRP, the
// barcode with its digits, and the SKU. Laid out for a 60 point tall sticker and scaled to the one given.
func (p *page) sizeSticker(x, y, w, h float64, l catalog.SizeLabel) {
	s := h / 60
	pad := stickerPad(h)
	in, iw := x+pad, w-2*pad
	p.diamond(x+w/2, y+4.6*s, 1.3*s)
	p.font(serif, 4.2*s, 1.8*s, ink)
	p.spaced(in, y+6.4*s, iw, p.wordmark(), 1.8*s, gopdf.Center)

	mrpW := 30 * s
	p.font(sans, 4.8*s, 0, ink)
	p.text(in, y+12.6*s, iw-mrpW, oneLine(p, l.Product, iw-mrpW-2*s), gopdf.Left)
	p.font(sansBold, 4.8*s, 0, ink)
	p.text(in+iw-mrpW, y+12.6*s, mrpW, "MRP "+catalog.FormatRupees(l.MRPPaise), gopdf.Right)
	p.font(sans, 4.2*s, 0, muted)
	p.text(in, y+18.2*s, iw-mrpW, oneLine(p, joinNonEmpty([]string{l.Size, l.Colour}, " · "), iw-mrpW-2*s), gopdf.Left)
	p.font(sans, 3.3*s, 0, muted)
	p.text(in+iw-mrpW, y+18.8*s, mrpW, "Incl. of all taxes", gopdf.Right)

	p.ean13(in, y+24*s, iw, 19.5*s, l.Barcode)
	p.font(sans, 5*s, 0.9*s, ink)
	p.spaced(in, y+44.2*s, iw, eanDigits(l.Barcode), 0.9*s, gopdf.Center)
	p.font(sans, 3.6*s, 0.4*s, muted)
	p.spaced(in, y+51*s, iw, oneLine(p, l.SKU, iw), 0.4*s, gopdf.Center)
}

// eanDigits is the code as printed under its bars: the first digit, then two groups of six.
func eanDigits(code string) string {
	if len(code) != 13 {
		return code
	}
	return code[:1] + " " + code[1:7] + " " + code[7:]
}

// eanBars encodes a 13 digit code, refusing a wrong last digit.
func eanBars(code string) (barcode.Barcode, error) {
	if len(code) != 13 {
		return nil, errors.New("an EAN-13 has 13 digits")
	}
	return ean.Encode(code)
}

// bar is one black bar: its left edge and width, in points from the left of the drawing.
type bar struct{ x, w float64 }

// barsOf lays out a one line barcode with bars m points wide per module, starting at x. The PDF draws exactly these
// bars, and the print then scan test reads exactly these bars back.
func barsOf(code barcode.Barcode, x, m float64) []bar {
	n := code.Bounds().Dx()
	var out []bar
	for i := 0; i < n; {
		if !isBar(code.At(i, 0)) {
			i++
			continue
		}
		j := i
		for j < n && isBar(code.At(j, 0)) {
			j++
		}
		out = append(out, bar{x: x + float64(i)*m, w: float64(j-i) * m})
		i = j
	}
	return out
}

// eanLayout is where an EAN-13 sits in a box w points wide starting at x: centred, its bars as wide as the box allows
// with the quiet zones still inside it, never wider than the standard size.
func eanLayout(x, w float64) (start, m float64) {
	m = min(eanMaxModule, w/(eanModules+eanQuietL+eanQuietR))
	return x + (w-eanModules*m)/2, m
}

// ean13 draws a 13 digit code centred in a box w points wide, in vector bars so it scans sharp on any printer.
func (p *page) ean13(x, y, w, h float64, code string) {
	if p.err != nil {
		return
	}
	bc, err := eanBars(code)
	if err != nil {
		p.fail(fmt.Errorf("barcode %s: %w", code, err))
		return
	}
	start, m := eanLayout(x, w)
	p.drawBars(barsOf(bc, start, m), y, h)
}

func (p *page) drawBars(bars []bar, y, h float64) {
	p.pdf.SetFillColor(0, 0, 0)
	for _, b := range bars {
		p.pdf.RectFromUpperLeftWithStyle(b.x, y, b.w, h, "F")
	}
}
