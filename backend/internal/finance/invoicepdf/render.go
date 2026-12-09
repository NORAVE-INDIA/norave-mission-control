package invoicepdf

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/png" // signatures are PNG
	"strconv"
	"strings"
	"time"

	"github.com/signintech/gopdf"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
)

// A4 in points, with the margins and the line the content stops above (the page footer sits below it).
const (
	pageW       = 595.28
	pageH       = 841.89
	margin      = 40.0
	contentW    = pageW - 2*margin
	bottomLimit = pageH - 64.0
	pad         = 6.0 // space between table columns
)

const (
	sans      = "inter"
	sansBold  = "inter-semibold"
	serif     = "gelasio"
	serifBold = "gelasio-semibold"
)

var fontsByFamily = map[string]string{
	sans: "fonts/Inter-Regular.ttf", sansBold: "fonts/Inter-SemiBold.ttf",
	serif: "fonts/Gelasio-Regular.ttf", serifBold: "fonts/Gelasio-SemiBold.ttf",
	display: "fonts/CormorantGaramond-Medium.ttf",
}

// fontOrder fixes the order the fonts are added in, so the bytes never depend on map order.
var fontOrder = []string{sans, sansBold, serif, serifBold, display}

var ist = time.FixedZone("IST", 5*3600+1800)

// ErrNotPrintable is returned for a Doc that is not a complete issued invoice.
var ErrNotPrintable = errors.New("invoicepdf: an invoice needs a number, a date and at least one line")

type tone int

const (
	ink tone = iota
	muted
)

// page is the PDF being written and where the next thing goes. The first error is kept and the rest is skipped.
type page struct {
	pdf  *gopdf.GoPdf
	d    Doc
	y    float64
	size float64
	err  error
}

func titleOf(d Doc) string {
	if d.Specimen {
		return "Test, not a tax invoice"
	}
	if d.Credit != nil {
		return "Credit note " + d.Credit.Number
	}
	return "Tax invoice " + d.Number
}

// subjectOf is the kind of document, for the PDF's own details.
func subjectOf(d Doc) string {
	if d.Credit != nil {
		return "Credit note"
	}
	return "Tax invoice"
}

// createdAt is when the document was made: the credit note's own time, else the invoice's.
func createdAt(d Doc) time.Time {
	if d.Credit != nil {
		return d.Credit.IssuedAt
	}
	return d.IssuedAt
}

// totalLabel names the total: what the invoice comes to, or what a credit note gives back.
func totalLabel(d Doc) string {
	if d.Credit != nil {
		return "Total credited"
	}
	return "Total"
}

// Render prints the invoice.
func Render(d Doc) ([]byte, error) {
	if d.Number == "" || d.Date == "" || len(d.Lines) == 0 {
		return nil, ErrNotPrintable
	}
	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4, Unit: gopdf.UnitPT})
	pdf.SetInfo(gopdf.PdfInfo{
		Title:        titleOf(d),
		Author:       firstOf(d.Seller.LegalName, d.Seller.TradeName),
		Subject:      subjectOf(d),
		Creator:      "NORAVE Mission Control",
		Producer:     "NORAVE Mission Control",
		CreationDate: createdAt(d).In(ist).Truncate(time.Second),
	})
	for _, fam := range fontOrder {
		data, err := fontFiles.ReadFile(fontsByFamily[fam])
		if err != nil {
			return nil, fmt.Errorf("invoicepdf: read font %s: %w", fam, err)
		}
		if err := pdf.AddTTFFontData(fam, data); err != nil {
			return nil, fmt.Errorf("invoicepdf: add font %s: %w", fam, err)
		}
	}
	p := &page{pdf: pdf, d: d}
	pdf.AddPage()
	p.y = margin
	p.header()
	p.facts()
	p.parties()
	p.lines()
	p.totals()
	p.hsnTable()
	p.footer()
	p.pageNumbers()
	if p.err != nil {
		return nil, fmt.Errorf("invoicepdf: %w", p.err)
	}
	out, err := pdf.GetBytesPdfReturnErr()
	if err != nil {
		return nil, fmt.Errorf("invoicepdf: write: %w", err)
	}
	return out, nil
}

func (p *page) fail(err error) {
	if p.err == nil && err != nil {
		p.err = err
	}
}

// font sets the face, the size and the letter spacing.
func (p *page) font(family string, size, spacing float64, t tone) {
	p.fail(p.pdf.SetFont(family, "", size))
	p.fail(p.pdf.SetCharSpacing(spacing))
	p.size = size
	if t == muted {
		p.textColor(mutedRGB)
	} else {
		p.textColor(inkRGB)
	}
}

func (p *page) lead() float64 { return p.size * 1.4 }

// text writes one line in a box of width w at (x, y), aligned gopdf.Left, gopdf.Center or gopdf.Right.
func (p *page) text(x, y, w float64, s string, align int) {
	if s == "" || p.err != nil {
		return
	}
	p.pdf.SetXY(x, y)
	p.fail(p.pdf.CellWithOption(&gopdf.Rect{W: w, H: p.lead()}, s, gopdf.CellOption{Align: align | gopdf.Top}))
}

// wrap breaks text into lines that fit w in the current font, keeping the line breaks the person typed.
func (p *page) wrap(s string, w float64) []string {
	var out []string
	for _, par := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		par = strings.TrimSpace(par)
		if par == "" {
			out = append(out, "")
			continue
		}
		lines, err := p.pdf.SplitTextWithWordWrap(par, w)
		if err != nil {
			lines, err = p.pdf.SplitText(par, w) // one word wider than the box: break it anywhere
		}
		if err != nil {
			p.fail(err)
			return out
		}
		out = append(out, lines...)
	}
	return out
}

// block writes wrapped lines from y and returns the height used.
func (p *page) block(x, y, w float64, s string, align int) float64 {
	lines := p.wrap(s, w)
	for i, l := range lines {
		p.text(x, y+float64(i)*p.lead(), w, l, align)
	}
	return float64(len(lines)) * p.lead()
}

// rule draws a line across the content at y: heavy for the letterhead, hair for the rest.
func (p *page) rule(y, width float64, light bool) {
	p.pdf.SetLineWidth(width)
	if light {
		p.strokeColor(hairRGB)
	} else {
		p.strokeColor(inkRGB)
	}
	p.pdf.Line(margin, y, pageW-margin, y)
}

// room starts a new page when h more points do not fit, and says whether it did. A continued page carries the
// small lockup and the invoice number, so a loose sheet is never anonymous.
func (p *page) room(h float64) bool {
	if p.y+h <= bottomLimit {
		return false
	}
	p.pdf.AddPage()
	p.y = margin
	p.diamond(margin+3, p.y+5, 3)
	p.font(wordmarkFace(p.wordmark()), 11, 4, ink)
	p.spaced(margin+12, p.y, contentW/2, p.wordmark(), 4, gopdf.Left)
	p.font(sans, 7.5, 0, muted)
	p.text(margin+contentW/2, p.y+2, contentW/2, p.title()+" "+p.d.Number+", continued", gopdf.Right)
	p.y += 20
	p.rule(p.y, 0.5, true)
	p.y += 10
	return true
}

// label is the small spaced capitals over a section, the store's label style.
func (p *page) label(x, y, w float64, s string, align int) {
	p.font(sans, 6, 1.6, muted)
	p.spaced(x, y, w, strings.ToUpper(s), 1.6, align)
}

// spaced writes tracked text. Letter spacing also follows the last letter, so centred and right aligned text is
// moved back by that much to sit where the eye expects.
func (p *page) spaced(x, y, w float64, s string, spacing float64, align int) {
	switch align {
	case gopdf.Center:
		x += spacing / 2
	case gopdf.Right:
		x += spacing
	}
	p.text(x, y, w, s, align)
}

// diamond draws the brand's solid diamond centred on (cx, cy), r from the centre to each point.
func (p *page) diamond(cx, cy, r float64) {
	p.fillColor(inkRGB)
	p.pdf.Polygon([]gopdf.Point{{X: cx, Y: cy - r}, {X: cx + r, Y: cy}, {X: cx, Y: cy + r}, {X: cx - r, Y: cy}}, "F")
}

// wordmark is the brand as the store shows it (NORAVÉ), never the GST trade name, which has no accent; an old
// invoice without a kept brand name prints the trade name as it always did.
func (p *page) wordmark() string {
	s := p.d.Seller
	return strings.ToUpper(firstOf(s.BrandName, s.TradeName, s.LegalName))
}

func (p *page) title() string {
	if p.d.Specimen {
		return "Test, not a tax invoice"
	}
	return subjectOf(p.d)
}

// header is the lockup: the diamond over the wordmark with ESTD 2026, the same as the store's header.
func (p *page) header() {
	cx := pageW / 2
	p.diamond(cx, p.y+5, 5)
	p.y += 18
	p.font(wordmarkFace(p.wordmark()), 25, 9, ink)
	p.spaced(margin, p.y-1, contentW, p.wordmark(), 9, gopdf.Center)
	p.y += 33
	p.font(sans, 6, 3.2, muted)
	p.spaced(margin, p.y, contentW, "ESTD 2026", 3.2, gopdf.Center)
	p.y += 26
	p.rule(p.y, 0.6, false)
	p.y += 20
}

// facts is the title on the left and the invoice's facts on the right: number, date, order, place of supply.
func (p *page) facts() {
	const factsW = 220.0
	y := p.y
	p.font(display, 22, 0, ink)
	p.text(margin, y-3, contentW-factsW, p.title(), gopdf.Left)
	copy := "Original for recipient"
	if p.d.Specimen {
		copy = "A specimen for a test order, outside the invoice series"
	}
	p.label(margin, y+28, contentW-factsW-16, copy, gopdf.Left)
	rows := [][2]string{{"Invoice number", p.d.Number}, {"Invoice date", day(p.d.Date)}}
	if c := p.d.Credit; c != nil {
		// A credit note: its own number and date first, then the invoice it reduces and why (Rule 53(1A)).
		rows = [][2]string{{"Credit note number", c.Number}, {"Credit note date", day(c.Date)}, {"Against invoice", p.d.Number},
			{"Invoice date", day(p.d.Date)}}
	}
	if p.d.Reference != "" {
		rows = append(rows, [2]string{p.d.ReferenceLabel, p.d.Reference})
	}
	rows = append(rows, [2]string{"Place of supply", fmt.Sprintf("%s (%s)", p.d.PlaceName, p.d.PlaceCode)}, [2]string{"Reverse charge", "No"})
	x := pageW - margin - factsW
	fy := y + 2
	for i, r := range rows {
		p.font(sans, 7.5, 0, muted)
		p.text(x, fy, 90, r[0], gopdf.Left)
		if i == 0 {
			p.font(sansBold, 8.5, 0, ink)
		} else {
			p.font(sans, 8, 0, ink)
		}
		fy += p.block(x+90, fy, factsW-90, r[1], gopdf.Right) + 1.5
	}
	if !p.d.Specimen && p.d.Number != "" {
		// The invoice number as bars: a scan in Mission Control's search opens this invoice (3c1).
		p.barcode(x, fy+6, factsW, 22, p.d.Number)
		fy += 28
	}
	p.y = max(y+44, fy) + 16
	if c := p.d.Credit; c != nil {
		// What it does and why, across the page (Rule 53(1A)): a reason never squeezes the facts column.
		p.font(sans, 8, 0, ink)
		p.y += p.block(margin, p.y, contentW, "This credit note reduces invoice "+p.d.Number+" in full. Reason: "+c.Reason, gopdf.Left) + 10
	}
	p.rule(p.y, 0.5, true)
	p.y += 16
}

// party writes a name and address block and returns its height. The name is in the display face, like a letter.
func (p *page) party(x, y, w float64, title string, who Party) float64 {
	start := y
	p.label(x, y, w, title, gopdf.Left)
	y += 13
	p.font(serif, 11, 0, ink)
	y += p.block(x, y, w, who.Name, gopdf.Left) + 1
	p.font(sans, 8, 0, muted)
	for _, l := range who.Address {
		if l != "" {
			y += p.block(x, y, w, l, gopdf.Left)
		}
	}
	if who.GSTIN != "" {
		p.font(sans, 8, 0, ink)
		p.text(x, y, w, "GSTIN "+who.GSTIN, gopdf.Left)
		y += p.lead()
	}
	if who.Phone != "" {
		p.font(sans, 8, 0, muted)
		p.text(x, y, w, who.Phone, gopdf.Left)
		y += p.lead()
	}
	return y - start
}

func (p *page) parties() {
	col := (contentW - 32) / 2
	var h float64
	if p.d.ShipTo == nil {
		h = p.party(margin, p.y, col, "Billed and delivered to", p.d.BillTo)
	} else {
		h = max(p.party(margin, p.y, col, "Billed to", p.d.BillTo), p.party(margin+col+32, p.y, col, "Delivered to", *p.d.ShipTo))
	}
	p.y += h + 22
}

// column is one table column: its width and whether its text sits on the right.
type column struct {
	title string
	w     float64
	right bool
}

// cols places the columns from the left margin; the first column with no width takes what is left.
func cols(cs []column) ([]float64, []column) {
	fixed := 0.0
	for _, c := range cs {
		fixed += c.w
	}
	xs := make([]float64, len(cs))
	x := margin
	for i := range cs {
		if cs[i].w == 0 {
			cs[i].w = contentW - fixed
		}
		xs[i] = x
		x += cs[i].w
	}
	return xs, cs
}

// cell writes text in a column, leaving the gap on the side away from the alignment.
func (p *page) cell(x float64, c column, y float64, s string) {
	if c.right {
		p.text(x+pad, y, c.w-pad, s, gopdf.Right)
	} else {
		p.text(x, y, c.w-pad, s, gopdf.Left)
	}
}

func (p *page) head(xs []float64, cs []column) {
	for i, c := range cs {
		if c.right {
			p.label(xs[i]+pad, p.y, c.w-pad, c.title, gopdf.Right)
		} else {
			p.label(xs[i], p.y, c.w-pad, c.title, gopdf.Left)
		}
	}
	p.y += 13
	p.rule(p.y, 0.6, false)
	p.y += 9
}

var lineCols = []column{
	{"Item", 0, false}, {"HSN", 50, false}, {"Qty", 46, true},
	{"Price", 62, true}, {"Taxable", 62, true}, {"GST", 52, true}, {"Amount", 66, true},
}

// itemParts splits a line's description into the piece's name and what tells it apart (size, colour, number):
// "Ranch Hat, M, Black" is the name "Ranch Hat" over "M, Black".
func itemParts(desc string) (string, string) {
	name, rest, _ := strings.Cut(firstOf(desc, "Item"), ", ")
	return name, rest
}

func (p *page) lines() {
	xs, cs := cols(append([]column(nil), lineCols...))
	p.head(xs, cs)
	for _, l := range p.d.Lines {
		name, rest := itemParts(l.Description)
		p.font(serif, 9.5, 0, ink)
		names := p.wrap(name, cs[0].w-pad)
		nameLead := p.lead()
		p.font(sans, 7.5, 0, muted)
		var sub []string
		if what := joinNonEmpty([]string{rest, l.SKU}, " · "); what != "" {
			sub = append(sub, p.wrap(what, cs[0].w-pad)...)
		}
		if l.Barcode != "" {
			sub = append(sub, "Barcode "+eanDigits(l.Barcode))
		}
		if l.DiscountPaise > 0 {
			sub = append(sub, "Discount "+catalog.FormatRupees(l.DiscountPaise))
		}
		subLead := p.lead()
		h := max(float64(len(names))*nameLead+float64(len(sub))*subLead, 2*nameLead) + 12
		if p.room(h) {
			p.head(xs, cs)
		}
		y := p.y
		p.font(serif, 9.5, 0, ink)
		for j, n := range names {
			p.cell(xs[0], cs[0], y+float64(j)*nameLead, n)
		}
		p.font(sans, 8.5, 0, ink)
		p.cell(xs[1], cs[1], y+1, l.HSN)
		p.cell(xs[2], cs[2], y+1, fmt.Sprintf("%d %s", l.Quantity, unitName(l.Unit)))
		p.cell(xs[3], cs[3], y+1, catalog.FormatRupees(l.PricePaise))
		p.cell(xs[4], cs[4], y+1, catalog.FormatRupees(l.TaxablePaise))
		p.cell(xs[5], cs[5], y+1, percent(l.RateBP))
		p.font(sansBold, 8.5, 0, ink)
		p.cell(xs[6], cs[6], y+1, catalog.FormatRupees(l.TotalPaise))
		p.font(sans, 7.5, 0, muted)
		p.cell(xs[5], cs[5], y+1+nameLead, catalog.FormatRupees(l.CGSTPaise+l.SGSTPaise+l.IGSTPaise))
		sy := y + float64(len(names))*nameLead
		for _, n := range sub {
			p.cell(xs[0], cs[0], sy, n)
			sy += subLead
		}
		p.y += h
		p.rule(p.y-5, 0.4, true)
	}
	p.y += 10
}

func (p *page) totals() {
	t := p.d.Totals
	rows := [][2]string{{"Taxable value", catalog.FormatRupees(t.TaxablePaise)}}
	if p.d.Interstate {
		rows = append(rows, [2]string{"IGST", catalog.FormatRupees(t.IGSTPaise)})
	} else {
		rows = append(rows, [2]string{"CGST", catalog.FormatRupees(t.CGSTPaise)}, [2]string{"SGST", catalog.FormatRupees(t.SGSTPaise)})
	}
	const boxW = 210.0
	wordsW := contentW - boxW - 40
	p.font(serif, 9.5, 0, ink)
	words := p.wrap(p.d.Words, wordsW)
	h := max(14+float64(len(words))*p.lead(), float64(len(rows))*14+40) + 14
	p.room(h)
	y := p.y
	p.label(margin, y, wordsW, "Amount in words", gopdf.Left)
	p.font(serif, 9.5, 0, ink)
	for i, w := range words {
		p.text(margin, y+14+float64(i)*p.lead(), wordsW, w, gopdf.Left)
	}
	x := pageW - margin - boxW
	for _, r := range rows {
		p.font(sans, 8, 0, muted)
		p.text(x, y, boxW/2, r[0], gopdf.Left)
		p.font(sans, 8.5, 0, ink)
		p.text(x+boxW/2, y, boxW/2, r[1], gopdf.Right)
		y += 14
	}
	y += 6
	// The total on a rounded paper panel, the store's card corner, inside the margin like every other line.
	p.panel(x-12, y, pageW-margin, y+34, 10)
	y += 7
	p.label(x, y+6, boxW/2, totalLabel(p.d), gopdf.Left)
	p.font(serif, 16, 0, ink)
	p.text(x+boxW/2-12, y, boxW/2, catalog.FormatRupees(t.TotalPaise), gopdf.Right)
	p.y += h + 6
}

func (p *page) hsnTable() {
	if len(p.d.HSN) == 0 {
		return
	}
	cs := []column{{"HSN", 0, false}, {"Rate", 60, true}, {"Taxable value", 100, true}}
	if p.d.Interstate {
		cs = append(cs, column{"IGST", 100, true})
	} else {
		cs = append(cs, column{"CGST", 100, true}, column{"SGST", 100, true})
	}
	xs, cs := cols(cs)
	p.room(14 + 22 + 13)
	p.label(margin, p.y, contentW, "Tax by HSN code", gopdf.Left)
	p.y += 14
	p.rule(p.y, 0.4, true)
	p.y += 8
	for i, c := range cs {
		if c.right {
			p.label(xs[i]+pad, p.y, c.w-pad, c.title, gopdf.Right)
		} else {
			p.label(xs[i], p.y, c.w-pad, c.title, gopdf.Left)
		}
	}
	p.y += 13
	for _, r := range p.d.HSN {
		if p.room(13) {
			p.y += 4
		}
		p.font(sans, 8, 0, ink)
		vals := []string{r.HSN, percent(r.RateBP), catalog.FormatRupees(r.TaxablePaise)}
		if p.d.Interstate {
			vals = append(vals, catalog.FormatRupees(r.IGSTPaise))
		} else {
			vals = append(vals, catalog.FormatRupees(r.CGSTPaise), catalog.FormatRupees(r.SGSTPaise))
		}
		for i, v := range vals {
			p.cell(xs[i], cs[i], p.y, v)
		}
		p.y += 13
	}
	p.y += 14
}

// footer is the seller ("Sold by"), the note and the terms on the left and the signature on the right, kept
// together on one page, then the closing line under a small diamond.
func (p *page) footer() {
	s := p.d.Seller
	const sigW = 180.0
	leftW := contentW - sigW - 32
	p.font(sans, 7.5, 0, muted)
	seller := p.wrap(joinNonEmpty(s.Address, ", "), leftW)
	place := fmt.Sprintf("GSTIN %s · %s (%s)", s.GSTIN, s.StateName, s.StateCode)
	contact := joinNonEmpty([]string{s.Email, s.Phone}, " · ")
	p.font(sans, 8, 0, ink)
	notes := p.wrap(p.d.Notes, leftW)
	if p.d.Notes == "" {
		notes = nil
	}
	p.font(sans, 7.5, 0, muted)
	terms := p.wrap(s.Terms, leftW)
	if s.Terms == "" {
		terms = nil
	}
	leftH := 13 + 8*1.4 + float64(len(seller)+2)*7.5*1.4 + float64(len(notes))*8*1.4 + float64(len(terms))*7.5*1.4 + 18
	sigH := 12 + 52 + 8 + 12 + 11.0
	foot := 0.0
	if s.Footer != "" {
		p.font(serif, 10, 0, ink)
		foot = float64(len(p.wrap(s.Footer, contentW)))*p.lead() + 34
	}
	p.room(max(leftH, sigH) + foot + 16)
	p.rule(p.y, 0.5, true)
	p.y += 14
	y := p.y
	p.label(margin, y, leftW, "Sold by", gopdf.Left)
	y += 13
	p.font(sans, 8, 0, ink)
	p.text(margin, y, leftW, firstOf(s.LegalName, s.TradeName), gopdf.Left)
	y += p.lead()
	p.font(sans, 7.5, 0, muted)
	for _, l := range append(seller, place, contact) {
		if l != "" {
			p.text(margin, y, leftW, l, gopdf.Left)
			y += p.lead()
		}
	}
	if len(notes) > 0 {
		y += 8
		p.font(sans, 8, 0, ink)
		for _, l := range notes {
			p.text(margin, y, leftW, l, gopdf.Left)
			y += p.lead()
		}
	}
	if len(terms) > 0 {
		y += 6
		p.font(sans, 7.5, 0, muted)
		for _, l := range terms {
			p.text(margin, y, leftW, l, gopdf.Left)
			y += p.lead()
		}
	}
	x := pageW - margin - sigW
	p.font(sans, 8, 0, ink)
	p.text(x, p.y, sigW, "For "+firstOf(s.TradeName, s.LegalName), gopdf.Center)
	p.signature(x, p.y+12, sigW, 52)
	ly := p.y + 12 + 52 + 4
	p.pdf.SetLineWidth(0.5)
	p.strokeColor(inkRGB)
	p.pdf.Line(x+20, ly, x+sigW-20, ly)
	p.font(sans, 8, 0, ink)
	p.text(x, ly+4, sigW, firstOf(s.SignatoryName, "Authorised signatory"), gopdf.Center)
	if s.SignatoryName != "" && s.SignatoryTitle != "" {
		p.font(sans, 7.5, 0, muted)
		p.text(x, ly+16, sigW, s.SignatoryTitle, gopdf.Center)
	}
	p.y = max(y, p.y+sigH) + 10
	if s.Footer != "" {
		p.y += 10
		p.diamond(pageW/2, p.y+3, 2.6)
		p.y += 14
		p.font(serif, 10, 0, ink)
		p.y += p.block(margin, p.y, contentW, s.Footer, gopdf.Center)
	}
}

// signature fits the signature picture inside w by h, centred. No picture leaves the space to sign by hand.
func (p *page) signature(x, y, w, h float64) {
	sig := p.d.Seller.Signature
	if len(sig) == 0 || p.err != nil {
		return
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(sig))
	if err != nil {
		p.fail(fmt.Errorf("signature: %w", err))
		return
	}
	if cfg.Width == 0 || cfg.Height == 0 {
		p.fail(errors.New("signature: the picture is empty"))
		return
	}
	iw, ih := fit(cfg.Width, cfg.Height, w, h)
	holder, err := gopdf.ImageHolderByBytes(sig)
	if err != nil {
		p.fail(err)
		return
	}
	p.fail(p.pdf.ImageByHolder(holder, x+(w-iw)/2, y+(h-ih)/2, &gopdf.Rect{W: iw, H: ih}))
}

// fit sizes a picture of pw by ph pixels inside w by h points. It shrinks to fit and never enlarges, so a small
// upload stays small instead of turning into a blurred block, the same as the paper on screen.
func fit(pw, ph int, w, h float64) (float64, float64) {
	scale := min(w/float64(pw), h/float64(ph), 1)
	return float64(pw) * scale, float64(ph) * scale
}

// pageNumbers writes the invoice number and "Page 1 of 2" under every page.
func (p *page) pageNumbers() {
	n := p.pdf.GetNumberOfPages()
	for i := 1; i <= n && p.err == nil; i++ {
		p.fail(p.pdf.SetPage(i))
		p.font(sans, 7, 0, muted)
		p.text(margin, pageH-44, contentW/2, p.d.Number, gopdf.Left)
		p.text(margin+contentW/2, pageH-44, contentW/2, fmt.Sprintf("Page %d of %d", i, n), gopdf.Right)
	}
}

func unitName(u string) string {
	switch u {
	case "PRS":
		return "Pairs"
	case "SET":
		return "Sets"
	}
	return "Pcs"
}

// percent writes basis points as a rate: 1200 is 12%, 250 is 2.5%.
func percent(bp int) string {
	return strconv.FormatFloat(float64(bp)/100, 'f', -1, 64) + "%"
}

// day writes 2026-11-13 as 13 Nov 2026.
func day(d string) string {
	t, err := time.Parse(time.DateOnly, d)
	if err != nil {
		return d
	}
	return t.Format("2 Jan 2006")
}

func firstOf(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func joinNonEmpty(parts []string, sep string) string {
	var keep []string
	for _, s := range parts {
		if s = strings.TrimSpace(s); s != "" {
			keep = append(keep, s)
		}
	}
	return strings.Join(keep, sep)
}
