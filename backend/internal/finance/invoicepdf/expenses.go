package invoicepdf

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/signintech/gopdf"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
)

// A month's expenses as a printed report (9e3), in the invoice's hand: the NORAVÉ lockup, Gelasio for the figures,
// Inter for the rest, fine rules. The month's figures, where the money went as ink bars, each partner's share with
// dotted leaders, then every expense as a ledger closed by a double rule under the total.

// ReportCategory is one category's spend in the month.
type ReportCategory struct {
	Name       string
	TotalPaise int64
	Count      int
}

// ReportShare is one partner's share of the month.
type ReportShare struct {
	Name       string
	SharePaise int64
}

// ReportRow is one expense in the ledger.
type ReportRow struct {
	Day, PaidTo, WhatFor, Category, PaidBy string
	GSTPaise, TotalPaise                   int64
}

// ExpenseReport is everything printed for one month.
type ExpenseReport struct {
	Brand      string    // the wordmark, from Brand and site (NORAVÉ)
	Month      string    // "December 2026"
	MadeAt     time.Time // when it was downloaded
	MadeBy     string
	TotalPaise int64
	GSTPaise   int64
	Categories []ReportCategory // largest first
	Shares     []ReportShare
	Rows       []ReportRow // oldest first
}

// ledger columns, left to right; the widths add up to the content width.
var ledgerCols = []struct {
	head  string
	w     float64
	align int
}{{"Day", 44, gopdf.Left}, {"Paid to", 155, gopdf.Left}, {"Category", 100, gopdf.Left}, {"Paid by", 86, gopdf.Left},
	{"GST", 60, gopdf.Right}, {"Amount", contentW - 44 - 155 - 100 - 86 - 60, gopdf.Right}}

// reportPage starts an A4 page with the brand fonts.
func reportPage(r ExpenseReport) (*page, error) {
	return newReport(r.Brand, "Expenses, "+r.Month, "Monthly expenses", r.MadeAt)
}

// newReport starts an A4 report with the brand fonts (Expenses 9e3, profit and loss 13c).
func newReport(brand, title, subject string, madeAt time.Time) (*page, error) {
	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4, Unit: gopdf.UnitPT})
	pdf.SetInfo(gopdf.PdfInfo{Title: title, Subject: subject, Creator: "NORAVE Mission Control",
		Producer: "NORAVE Mission Control", CreationDate: madeAt.In(ist).Truncate(time.Second)})
	for _, fam := range fontOrder {
		data, err := fontFiles.ReadFile(fontsByFamily[fam])
		if err != nil {
			return nil, fmt.Errorf("invoicepdf: read font %s: %w", fam, err)
		}
		if err := pdf.AddTTFFontData(fam, data); err != nil {
			return nil, fmt.Errorf("invoicepdf: add font %s: %w", fam, err)
		}
	}
	pdf.AddPage()
	return &page{pdf: pdf, d: Doc{Seller: Seller{BrandName: brand}}}, nil
}

// figureSize is the size an amount prints at in family to fit w: the size asked for, smaller when it must be. A
// figure is never shortened, since a cut amount reads as a wrong one.
func (p *page) figureSize(family string, size float64, s string, w float64) float64 {
	for ; size > 5; size -= 0.5 {
		p.fail(p.pdf.SetFont(family, "", size))
		if width, err := p.pdf.MeasureTextWidth(s); err == nil && width <= w {
			break
		}
	}
	return size
}

// figure writes an amount in full, right aligned in w.
func (p *page) figure(family string, size float64, t tone, x, y, w float64, s string) {
	p.font(family, p.figureSize(family, size, s, w), 0, t)
	p.text(x, y, w, s, gopdf.Right)
}

// RenderExpenses prints the month.
func RenderExpenses(r ExpenseReport) ([]byte, error) {
	p, err := reportPage(r)
	if err != nil {
		return nil, err
	}
	pdf := p.pdf
	p.y = margin
	p.header()
	p.reportTitle(r)
	p.reportFigures(r)
	if len(r.Rows) == 0 {
		p.font(serif, 11, 0, muted)
		p.text(margin, p.y, contentW, "Nothing was recorded in "+r.Month+".", gopdf.Center)
	} else {
		p.reportCategories(r)
		p.reportShares(r)
		p.reportLedger(r)
	}
	p.reportFooters(r)
	if p.err != nil {
		return nil, fmt.Errorf("invoicepdf: %w", p.err)
	}
	out, err := pdf.GetBytesPdfReturnErr()
	if err != nil {
		return nil, fmt.Errorf("invoicepdf: write: %w", err)
	}
	return out, nil
}

// reportRoom starts a new page when h more points do not fit: the small lockup and the month on top, so a loose
// sheet is never anonymous.
func (p *page) reportRoom(h float64, title string) bool {
	if p.y+h <= bottomLimit {
		return false
	}
	p.pdf.AddPage()
	p.y = margin
	p.diamond(margin+3, p.y+5, 3)
	p.font(serif, 10, 4, ink)
	p.spaced(margin+12, p.y, contentW/2, p.wordmark(), 4, gopdf.Left)
	p.font(sans, 7.5, 0, muted)
	p.text(margin+contentW/2, p.y+2, contentW/2, title+", continued", gopdf.Right)
	p.y += 20
	p.rule(p.y, 0.5, true)
	p.y += 14
	return true
}

// reportTitle is the month in the display face, with when and by whom it was made on the right.
func (p *page) reportTitle(r ExpenseReport) {
	p.label(margin, p.y, contentW/2, "Monthly expenses", gopdf.Left)
	p.font(sans, 7.5, 0, muted)
	p.text(margin+contentW/2, p.y-1, contentW/2, "Prepared "+r.MadeAt.In(ist).Format("2 Jan 2006, 3:04 PM"), gopdf.Right)
	if r.MadeBy != "" {
		p.text(margin+contentW/2, p.y+10, contentW/2, "by "+r.MadeBy, gopdf.Right)
	}
	p.y += 14
	p.font(serif, 26, 0.2, ink)
	p.text(margin, p.y, contentW, r.Month, gopdf.Left)
	p.y += 44
}

// reportFigures is three figures in the display face between hairlines, the way the tiles read on screen.
func (p *page) reportFigures(r ExpenseReport) {
	p.rule(p.y, 0.6, false)
	p.y += 16
	third := contentW / 3
	figures := [][2]string{{"Spent", catalog.FormatRupees(r.TotalPaise)}, {"GST on the bills", catalog.FormatRupees(r.GSTPaise)},
		{"Expenses", strconv.Itoa(len(r.Rows))}}
	for i, f := range figures {
		x := margin + float64(i)*third
		if i > 0 {
			p.pdf.SetLineWidth(0.4)
			p.pdf.SetStrokeColor(0xc8, 0xc8, 0xc8)
			p.pdf.Line(x, p.y, x, p.y+44)
			x += 16
		}
		p.label(x, p.y, third-16, f[0], gopdf.Left)
		p.font(serif, 20, 0.2, ink)
		p.text(x, p.y+14, third-16, f[1], gopdf.Left)
	}
	p.y += 54
	p.rule(p.y, 0.5, true)
	p.y += 20
}

// section is a heading in small spaced capitals with a short ink rule under it.
func (p *page) section(s string) {
	p.label(margin, p.y, contentW, s, gopdf.Left)
	p.y += 11
	p.pdf.SetLineWidth(0.6)
	p.pdf.SetStrokeColor(0, 0, 0)
	p.pdf.Line(margin, p.y, margin+18, p.y)
	p.y += 12
}

// catH is one category's line with its bar.
const catH = 25.0

// reportCategories is where the money went: each category with its amount, and a fine ink bar on a hairline.
func (p *page) reportCategories(r ExpenseReport) {
	p.categories(r.Categories, "Where it went", "Expenses, "+r.Month)
}

// categories is where the money went: each category with its amount, and a fine ink bar on a hairline.
func (p *page) categories(cats []ReportCategory, heading, title string) {
	p.reportRoom(23+float64(min(len(cats), 3))*catH, title)
	p.section(heading)
	top := int64(1)
	for _, c := range cats {
		top = max(top, c.TotalPaise)
	}
	const nameW = contentW - 200
	for _, c := range cats {
		p.reportRoom(catH, title)
		amount := catalog.FormatRupees(c.TotalPaise)
		p.font(sans, 8.5, 0, ink)
		p.text(margin, p.y, nameW, p.fit(c.Name, nameW), gopdf.Left)
		p.text(margin, p.y, contentW, amount, gopdf.Right)
		amountW, _ := p.pdf.MeasureTextWidth(amount)
		word := "expenses"
		if c.Count == 1 {
			word = "expense"
		}
		p.font(sans, 7, 0, muted)
		p.text(margin+nameW, p.y+1.5, 200-amountW-10, fmt.Sprintf("%d %s", c.Count, word), gopdf.Right)
		y := p.y + 14
		p.pdf.SetLineWidth(0.4)
		p.pdf.SetStrokeColor(0xe0, 0xe0, 0xe0)
		p.pdf.Line(margin, y, pageW-margin, y)
		p.pdf.SetLineWidth(1.6)
		p.pdf.SetStrokeColor(0, 0, 0)
		p.pdf.Line(margin, y, margin+contentW*float64(c.TotalPaise)/float64(top), y)
		p.y += catH
	}
	p.y += 8
}

// reportShares is each partner's share of the month, the amount joined to the name by a dotted leader.
func (p *page) reportShares(r ExpenseReport) {
	if len(r.Shares) == 0 {
		return
	}
	p.reportRoom(23+float64(len(r.Shares))*18+16, "Expenses, "+r.Month)
	p.section("Each partner's share")
	for _, s := range r.Shares {
		p.font(sans, 8.5, 0, ink)
		amount := catalog.FormatRupees(s.SharePaise)
		nameW, _ := p.pdf.MeasureTextWidth(s.Name)
		amountW, _ := p.pdf.MeasureTextWidth(amount)
		p.text(margin, p.y, contentW/2, p.fit(s.Name, contentW/2), gopdf.Left)
		p.text(margin, p.y, contentW, amount, gopdf.Right)
		if from, to := margin+min(nameW, contentW/2)+6, pageW-margin-amountW-6; to > from {
			p.pdf.SetLineWidth(0.7)
			p.pdf.SetStrokeColor(0x8a, 0x8a, 0x8a)
			p.pdf.SetCustomLineType([]float64{0.01, 2.4}, 0)
			p.pdf.Line(from, p.y+8.5, to, p.y+8.5)
			p.pdf.SetLineType("")
		}
		p.y += 18
	}
	p.font(sans, 7, 0, muted)
	p.text(margin, p.y, contentW, "Each partner's part of every expense this month, as split when it was saved.", gopdf.Left)
	p.y += 24
}

// cellW is the room for text in ledger column i: the last column runs to the margin, so amounts line up with the total.
func cellW(i int) float64 {
	if i == len(ledgerCols)-1 {
		return ledgerCols[i].w
	}
	return ledgerCols[i].w - pad
}

// ledgerHead writes the ledger's column names over an ink rule.
func (p *page) ledgerHead() {
	x := margin
	for i, c := range ledgerCols {
		p.font(sans, 6, 1.4, muted)
		p.spaced(x, p.y, cellW(i), strings.ToUpper(c.head), 1.4, c.align)
		x += c.w
	}
	p.y += 12
	p.rule(p.y, 0.6, false)
	p.y += 8
}

// totalH is the room the ledger's total takes with its double rule.
const totalH = 32.0

// reportLedger is every expense, oldest first, hairlines between, the total closed by a double rule.
func (p *page) reportLedger(r ExpenseReport) {
	p.reportRoom(23+20+3*24, "Expenses, "+r.Month)
	p.section("Every expense")
	p.ledgerHead()
	var gst int64
	for k, row := range r.Rows {
		h := 12.0
		if row.WhatFor != "" {
			h = 22
		}
		need := h + 9
		if k == len(r.Rows)-1 {
			need += totalH // the last expense goes with the total, so a total never stands alone on a page
		}
		if p.reportRoom(need, "Expenses, "+r.Month) {
			p.ledgerHead()
		}
		cells := []string{row.Day, row.PaidTo, row.Category, row.PaidBy, "", catalog.FormatRupees(row.TotalPaise)}
		if row.GSTPaise > 0 {
			cells[4] = catalog.FormatRupees(row.GSTPaise)
		}
		gst += row.GSTPaise
		x := margin
		for i, c := range ledgerCols {
			switch i {
			case 4:
				p.figure(sans, 8, muted, x, p.y, cellW(i), cells[i])
				x += c.w
				continue
			case 5:
				p.figure(sans, 8, ink, x, p.y, cellW(i), cells[i])
				x += c.w
				continue
			case 0:
				p.font(sans, 8, 0, muted)
			default:
				p.font(sans, 8, 0, ink)
			}
			p.text(x, p.y, cellW(i), p.fit(cells[i], cellW(i)), c.align)
			if i == 1 && row.WhatFor != "" {
				p.font(sans, 7, 0, muted)
				p.text(x, p.y+11, c.w-pad, p.fit(row.WhatFor, c.w-pad), gopdf.Left)
			}
			x += c.w
		}
		p.y += h + 3
		p.pdf.SetLineWidth(0.3)
		p.pdf.SetStrokeColor(0xdc, 0xdc, 0xdc)
		p.pdf.Line(margin, p.y, pageW-margin, p.y)
		p.y += 6
	}
	p.y += 2
	p.rule(p.y, 0.6, false)
	p.y += 8
	p.font(serif, 11, 0.2, ink)
	p.text(margin, p.y-1, 200, "Total", gopdf.Left)
	amountX := pageW - margin - ledgerCols[5].w
	gstX := amountX - ledgerCols[4].w
	if gst > 0 {
		p.figure(sans, 8, muted, gstX, p.y+1, cellW(4), catalog.FormatRupees(gst))
	}
	p.figure(sansBold, 9, ink, amountX, p.y, cellW(5), catalog.FormatRupees(r.TotalPaise))
	p.y += 17
	// The accountant's double rule under the total.
	p.pdf.SetLineWidth(0.5)
	p.pdf.SetStrokeColor(0, 0, 0)
	p.pdf.Line(amountX-24, p.y, pageW-margin, p.y)
	p.pdf.Line(amountX-24, p.y+2.2, pageW-margin, p.y+2.2)
	// The closing diamond, where it fits above the page's foot.
	if p.y+34 < pageH-60 {
		p.y += 34
		p.diamond(pageW/2, p.y, 2.6)
	}
}

// reportFooters writes the brand and the month on the left and "Page 1 of 2" on the right of every page, under a
// hairline.
func (p *page) reportFooters(r ExpenseReport) { p.footers("Expenses, " + r.Month) }

// footers puts a hairline, the wordmark with what the report is, and the page number at the foot of every page.
func (p *page) footers(title string) {
	n := p.pdf.GetNumberOfPages()
	for i := 1; i <= n && p.err == nil; i++ {
		p.fail(p.pdf.SetPage(i))
		p.pdf.SetLineWidth(0.4)
		p.pdf.SetStrokeColor(0xc8, 0xc8, 0xc8)
		p.pdf.Line(margin, pageH-52, pageW-margin, pageH-52)
		p.font(sans, 7, 0, muted)
		p.text(margin, pageH-44, contentW/2, p.wordmark()+" · "+title, gopdf.Left)
		p.text(margin+contentW/2, pageH-44, contentW/2, fmt.Sprintf("Page %d of %d", i, n), gopdf.Right)
	}
}
