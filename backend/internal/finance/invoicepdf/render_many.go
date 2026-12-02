package invoicepdf

import (
	"fmt"
	"time"

	"github.com/signintech/gopdf"
)

// RenderMany prints several invoices into one file for batch day (13b-4), so the packing table prints them all at
// once. Each starts on a new page and keeps its own page numbers ("Page 1 of 2" counts that invoice's pages only),
// laid out exactly as Render lays out one; Render itself is unchanged, so a stored invoice still matches its print.
func RenderMany(docs []Doc) ([]byte, error) {
	if len(docs) == 0 {
		return nil, ErrNotPrintable
	}
	for _, d := range docs {
		if d.Number == "" || d.Date == "" || len(d.Lines) == 0 {
			return nil, ErrNotPrintable
		}
	}
	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4, Unit: gopdf.UnitPT})
	// The file's date is its latest invoice's, so the same batch prints the same bytes twice.
	latest := createdAt(docs[0])
	for _, d := range docs[1:] {
		if t := createdAt(d); t.After(latest) {
			latest = t
		}
	}
	pdf.SetInfo(gopdf.PdfInfo{Title: "Invoices", Author: firstOf(docs[0].Seller.LegalName, docs[0].Seller.TradeName), Subject: "Invoices printed together",
		Creator: "NORAVE Mission Control", Producer: "NORAVE Mission Control", CreationDate: latest.In(ist).Truncate(time.Second)})
	for _, fam := range fontOrder {
		data, err := fontFiles.ReadFile(fontsByFamily[fam])
		if err != nil {
			return nil, fmt.Errorf("invoicepdf: read font %s: %w", fam, err)
		}
		if err := pdf.AddTTFFontData(fam, data); err != nil {
			return nil, fmt.Errorf("invoicepdf: add font %s: %w", fam, err)
		}
	}
	type span struct {
		p           *page
		first, last int
	}
	spans := make([]span, 0, len(docs))
	for _, d := range docs {
		p := &page{pdf: pdf, d: d}
		pdf.AddPage()
		first := pdf.GetNumberOfPages()
		p.y = margin
		p.header()
		p.facts()
		p.parties()
		p.lines()
		p.totals()
		p.hsnTable()
		p.footer()
		if p.err != nil {
			return nil, fmt.Errorf("invoicepdf: %s: %w", d.Number, p.err)
		}
		spans = append(spans, span{p: p, first: first, last: pdf.GetNumberOfPages()})
	}
	for _, s := range spans {
		s.p.numberPages(s.first, s.last)
		if s.p.err != nil {
			return nil, fmt.Errorf("invoicepdf: %w", s.p.err)
		}
	}
	out, err := pdf.GetBytesPdfReturnErr()
	if err != nil {
		return nil, fmt.Errorf("invoicepdf: write: %w", err)
	}
	return out, nil
}

// numberPages writes the invoice's number and "Page i of n" on its own pages first to last, as pageNumbers does for
// a file holding one invoice.
func (p *page) numberPages(first, last int) {
	n := last - first + 1
	for i := first; i <= last && p.err == nil; i++ {
		p.fail(p.pdf.SetPage(i))
		p.font(sans, 7, 0, muted)
		p.text(margin, pageH-44, contentW/2, p.d.Number, gopdf.Left)
		p.text(margin+contentW/2, pageH-44, contentW/2, fmt.Sprintf("Page %d of %d", i-first+1, n), gopdf.Right)
	}
}
