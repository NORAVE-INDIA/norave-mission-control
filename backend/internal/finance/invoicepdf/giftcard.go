package invoicepdf

import (
	"bytes"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/signintech/gopdf"
)

// GiftCard is the card that goes in a gift's box (U7): the small lockup on top and the shopper's note under it, on
// the visiting card's size and in its faces. No prices and no order number, so it can travel inside the box.
type GiftCard struct{ Brand, Note string }

// RenderGiftCard is the gift card as a one page PDF at the card's size.
func RenderGiftCard(g GiftCard) ([]byte, error) {
	pdf, err := startPDF(gopdf.Rect{W: cardW, H: cardH}, "Gift card")
	if err != nil {
		return nil, err
	}
	p := &pdfPen{pdf: pdf}
	pdf.AddPage()
	giftCard(p, g)
	if p.err != nil {
		return nil, fmt.Errorf("invoicepdf: draw the gift card: %w", p.err)
	}
	var b bytes.Buffer
	if _, err := pdf.WriteTo(&b); err != nil {
		return nil, fmt.Errorf("invoicepdf: write the gift card: %w", err)
	}
	return b.Bytes(), nil
}

// giftCard draws the small lockup centred at the top and the note centred in the room below it, in the largest size
// that fits.
func giftCard(p cardPen, g GiftCard) {
	cx := cardW / 2
	p.diamond(cx, cardMargin+2, 1.6)
	write(p, cx, cardMargin+7.6, strings.ToUpper(g.Brand), cardFont{serif, 8.6, 2.6, false}, gopdf.Center)
	top := cardMargin + 26
	room := cardH - cardMargin - top
	for _, size := range []float64{10, 9, 8, 7} {
		f := cardFont{serif, size, 0, false}
		lines := wrapNote(p, g.Note, f, cardW-2*cardMargin)
		lh := size * 1.5
		if float64(len(lines))*lh <= room || size == 7 {
			y := top + max(room-float64(len(lines))*lh, 0)/2
			for i, l := range lines {
				write(p, cx, y+float64(i)*lh, l, f, gopdf.Center)
			}
			return
		}
	}
}

// wrapNote breaks the note into lines no wider than w: the shopper's own line breaks first, then between words, and
// inside a word only when the word alone is wider than the card.
func wrapNote(p cardPen, note string, f cardFont, w float64) []string {
	var out []string
	for _, para := range strings.Split(strings.TrimSpace(note), "\n") {
		line := ""
		for _, word := range strings.Fields(para) {
			if next := strings.TrimSpace(line + " " + word); line == "" || p.width(next, f) <= w {
				line = next
			} else {
				out = append(out, line)
				line = word
			}
			for p.width(line, f) > w && utf8.RuneCountInString(line) > 1 { // one sign alone stays, never loops
				r := []rune(line)
				cut := len(r) - 1
				for cut > 1 && p.width(string(r[:cut]), f) > w {
					cut--
				}
				out = append(out, string(r[:cut]))
				line = string(r[cut:])
			}
		}
		out = append(out, line)
	}
	return out
}
