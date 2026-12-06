package invoicepdf

import (
	"fmt"
	"time"

	"github.com/signintech/gopdf"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
)

// A financial year's profit and loss as a printed report (13c), in the same hand as the expenses report: the lockup,
// the year in the display face, three figures, then month by month, where the running costs went, and cash in and out,
// each table closed by a double rule under the year.

// PnlLine is one month (or the year) of the report, in paise before GST; cash is what moved, GST included.
type PnlLine struct {
	Month                                     string // "Apr 2026", or "Year"
	Sales, Cost, Gross, Fees, Running, Profit int64
	CashIn, CashOut, Stock                    int64
}

// PnlReport is everything printed for one year.
type PnlReport struct {
	Brand  string // the wordmark, from Brand and site (NORAVÉ)
	Year   string // "April 2026 to March 2027"
	MadeAt time.Time
	MadeBy string
	Months []PnlLine
	Total  PnlLine
	// Running costs over the year by category, the biggest first.
	Categories []ReportCategory
	// Pieces sold with no cost yet: profit reads high until they are set.
	Unknown int
}

type pnlCol struct {
	head string
	w    float64
}

// money prints paise with its sign before the ₹, as the screen does.
func money(p int64) string {
	if p < 0 {
		return "-" + catalog.FormatRupees(-p)
	}
	return catalog.FormatRupees(p)
}

// RenderPnl prints the year.
func RenderPnl(r PnlReport) ([]byte, error) {
	title := "Profit and loss, " + r.Year
	p, err := newReport(r.Brand, title, "Profit and loss", r.MadeAt)
	if err != nil {
		return nil, err
	}
	p.y = margin
	p.header()
	p.label(margin, p.y, contentW/2, "Profit and loss", gopdf.Left)
	p.font(sans, 7.5, 0, muted)
	p.text(margin+contentW/2, p.y-1, contentW/2, "Prepared "+r.MadeAt.In(ist).Format("2 Jan 2006, 3:04 PM"), gopdf.Right)
	if r.MadeBy != "" {
		p.text(margin+contentW/2, p.y+10, contentW/2, "by "+r.MadeBy, gopdf.Right)
	}
	p.y += 14
	p.font(serif, 22, 0.2, ink)
	p.text(margin, p.y, contentW, r.Year, gopdf.Left)
	p.y += 38
	p.pnlFigures(r.Total)
	if r.Unknown > 0 {
		p.font(sans, 8, 0, muted)
		p.y += p.block(margin, p.y, contentW, fmt.Sprintf("%d pieces sold have no cost yet, so the profit reads higher than it is until their cost is set.", r.Unknown), gopdf.Left) + 10
	}
	cols := []pnlCol{{"Month", 70}, {"Sales", 75}, {"Pieces cost", 75}, {"Gross", 75}, {"Fees", 60}, {"Running", 70}}
	cols = append(cols, pnlCol{"Profit", contentW - 70 - 75 - 75 - 75 - 60 - 70})
	p.pnlTable("Month by month, before GST", title, cols, r.Months, r.Total, func(l PnlLine) []int64 {
		return []int64{l.Sales, -l.Cost, l.Gross, -l.Fees, -l.Running, l.Profit}
	})
	if len(r.Categories) > 0 {
		p.categories(r.Categories, "Running costs over the year", title)
	}
	cash := []pnlCol{{"Month", 90}, {"Paid in", 110}, {"Running costs", 110}, {"Stock bought", 110}}
	cash = append(cash, pnlCol{"Left over", contentW - 90 - 330})
	p.pnlTable("Cash in and out, GST included", title, cash, r.Months, r.Total, func(l PnlLine) []int64 {
		return []int64{l.CashIn, -l.CashOut, -l.Stock, l.CashIn - l.CashOut - l.Stock}
	})
	p.footers(title)
	if p.err != nil {
		return nil, fmt.Errorf("invoicepdf: %w", p.err)
	}
	out, err := p.pdf.GetBytesPdfReturnErr()
	if err != nil {
		return nil, fmt.Errorf("invoicepdf: write: %w", err)
	}
	return out, nil
}

// pnlFigures is the year's three figures in the display face between hairlines.
func (p *page) pnlFigures(t PnlLine) {
	p.rule(p.y, 0.6, false)
	p.y += 16
	third := contentW / 3
	for i, f := range [][2]string{{"Sales before GST", money(t.Sales)}, {"Gross profit", money(t.Gross)}, {"Profit", money(t.Profit)}} {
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

// pnlTable is a table of months with the year under a double rule; the first column is the month, the rest amounts.
func (p *page) pnlTable(heading, title string, cols []pnlCol, months []PnlLine, total PnlLine, cells func(PnlLine) []int64) {
	head := func() {
		x := margin
		for i, c := range cols {
			align := gopdf.Right
			if i == 0 {
				align = gopdf.Left
			}
			p.label(x, p.y, c.w-pad, c.head, align)
			x += c.w
		}
		p.y += 12
		p.rule(p.y, 0.4, true)
		p.y += 6
	}
	p.reportRoom(23+20+3*16+totalH, title)
	p.section(heading)
	head()
	row := func(l PnlLine, strong bool) {
		x := margin
		tone := muted
		if strong {
			tone = ink
		}
		p.font(sans, 8, 0, tone)
		p.text(x, p.y, cols[0].w-pad, l.Month, gopdf.Left)
		x += cols[0].w
		for i, v := range cells(l) {
			p.figure(sans, 8, ink, x, p.y, cols[i+1].w-pad, money(v))
			x += cols[i+1].w
		}
		p.y += 14
	}
	for k, m := range months {
		need := 14.0
		if k == len(months)-1 {
			need += totalH // the last month goes with the year, so a total never stands alone
		}
		if p.reportRoom(need, title) {
			head()
		}
		row(m, false)
	}
	p.rule(p.y, 0.6, false)
	p.y += 6
	row(total, true)
	p.rule(p.y-2, 0.6, false)
	p.rule(p.y, 0.6, false)
	p.y += 20
}
