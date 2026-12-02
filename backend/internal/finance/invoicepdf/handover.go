package invoicepdf

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/signintech/gopdf"
)

// Batch day (13b-4d): the courier handover list, signed by whoever collects the parcels. One A4 page per 20 parcels,
// the NORAVÉ lockup on each, every parcel's order, the shopper's first name, city and pincode, tracking number and
// weight, then the count and lines for the courier's name, signature and the time.

// HandoverRow is one parcel on the list.
type HandoverRow struct {
	Number, Name, City, Pincode, Tracking string
	WeightG                               int
}

// Handover is the list: the brand as the store shows it, the courier, the day and the parcels.
type Handover struct {
	Brand, Courier string
	Day            time.Time
	Rows           []HandoverRow
}

// ErrNoParcels is a handover list with nothing on it.
var ErrNoParcels = errors.New("invoicepdf: no parcels to hand over")

const handoverPerPage = 20

// RenderHandover prints the handover list.
func RenderHandover(h Handover) ([]byte, error) {
	if len(h.Rows) == 0 {
		return nil, ErrNoParcels
	}
	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4, Unit: gopdf.UnitPT})
	pdf.SetInfo(gopdf.PdfInfo{Title: "Courier handover", Creator: "NORAVE Mission Control", Producer: "NORAVE Mission Control", CreationDate: h.Day.In(ist).Truncate(time.Second)})
	for _, fam := range fontOrder {
		data, err := fontFiles.ReadFile(fontsByFamily[fam])
		if err != nil {
			return nil, fmt.Errorf("invoicepdf: read font %s: %w", fam, err)
		}
		if err := pdf.AddTTFFontData(fam, data); err != nil {
			return nil, fmt.Errorf("invoicepdf: add font %s: %w", fam, err)
		}
	}
	p := &page{pdf: pdf, d: Doc{Seller: Seller{BrandName: h.Brand}}}
	// Columns, left to right; their widths add up to the content width.
	type col struct {
		head  string
		w     float64
		align int
	}
	cols := []col{{"#", 24, gopdf.Left}, {"Order", 70, gopdf.Left}, {"Name", 92, gopdf.Left}, {"City", 92, gopdf.Left}, {"Pincode", 56, gopdf.Left},
		{"Tracking number", 125, gopdf.Left}, {"Weight", contentW - 24 - 70 - 92 - 92 - 56 - 125, gopdf.Right}}
	pages := (len(h.Rows) + handoverPerPage - 1) / handoverPerPage
	for pg := 0; pg < pages && p.err == nil; pg++ {
		pdf.AddPage()
		p.y = margin
		p.header()
		p.font(serif, 14, 0, ink)
		p.text(margin, p.y, contentW/2, "Courier handover", gopdf.Left)
		p.font(sans, 8, 0, muted)
		p.text(margin+contentW/2, p.y+3, contentW/2, fmt.Sprintf("%s, %s, page %d of %d", h.Courier, h.Day.In(ist).Format("2 Jan 2006"), pg+1, pages), gopdf.Right)
		p.y += 28
		p.font(sans, 6.5, 1.2, muted)
		x := margin
		for _, c := range cols {
			p.text(x, p.y, c.w, c.head, c.align)
			x += c.w
		}
		p.y += 12
		p.rule(p.y, 0.6, false)
		p.y += 8
		end := min((pg+1)*handoverPerPage, len(h.Rows))
		for i := pg * handoverPerPage; i < end; i++ {
			r := h.Rows[i]
			weight := "-" // never weighed: a dash, never a false 0
			if r.WeightG > 0 {
				weight = strconv.FormatFloat(float64(r.WeightG)/1000, 'f', 2, 64) + " kg"
			}
			cells := []string{strconv.Itoa(i + 1), r.Number, r.Name, r.City, r.Pincode, r.Tracking, weight}
			p.font(sans, 8.5, 0, ink)
			x := margin
			for j, c := range cols {
				p.text(x, p.y, c.w-6, p.fit(cells[j], c.w-6), c.align)
				x += c.w
			}
			p.y += 14
			p.rule(p.y, 0.4, true)
			p.y += 8
		}
		if pg == pages-1 {
			p.y += 10
			p.font(sans, 9, 0, ink)
			word := "parcels"
			if len(h.Rows) == 1 {
				word = "parcel"
			}
			p.text(margin, p.y, contentW, fmt.Sprintf("%d %s handed over", len(h.Rows), word), gopdf.Left)
			p.y += 34
			p.font(sans, 8, 0, muted)
			third := contentW / 3
			for k, label := range []string{"Courier's name", "Signature", "Time"} {
				lx := margin + float64(k)*third
				p.pdf.SetLineWidth(0.6)
				p.pdf.SetStrokeColor(0, 0, 0)
				p.pdf.Line(lx, p.y, lx+third-16, p.y)
				p.text(lx, p.y+6, third-16, label, gopdf.Left)
			}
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

// fit shortens s with an ellipsis until it fits w points in the current font, so a long city never runs into the
// next column.
func (p *page) fit(s string, w float64) string {
	if width, err := p.pdf.MeasureTextWidth(s); err != nil || width <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 1 {
		r = r[:len(r)-1]
		if width, err := p.pdf.MeasureTextWidth(string(r) + "…"); err == nil && width <= w {
			return string(r) + "…"
		}
	}
	return string(r)
}
