package invoicepdf

import (
	"fmt"
	"time"

	"github.com/signintech/gopdf"
)

// Join puts printed invoices one after another in one file for batch day (13b-4), page for page, so the packing
// table prints them all at once. Each is the invoice's stored original, never a fresh print: an invoice issued before
// a layout change still prints exactly as it was issued. at is the file's date. The joined file itself is never
// stored or fingerprinted (the importer orders objects freely); each invoice inside it is its fingerprinted original.
func Join(files [][]byte, at time.Time) (out []byte, err error) {
	if len(files) == 0 {
		return nil, ErrNotPrintable
	}
	// The page importer panics on a damaged file rather than returning an error.
	defer func() {
		if r := recover(); r != nil {
			out, err = nil, fmt.Errorf("invoicepdf: join: %v", r)
		}
	}()
	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4, Unit: gopdf.UnitPT})
	pdf.SetInfo(gopdf.PdfInfo{Title: "Invoices", Subject: "Invoices printed together", Creator: "NORAVE Mission Control",
		Producer: "NORAVE Mission Control", CreationDate: at.In(ist).Truncate(time.Second)})
	for i, f := range files {
		if err := pdf.ImportPagesFromSource(f, "/MediaBox"); err != nil {
			return nil, fmt.Errorf("invoicepdf: join file %d: %w", i+1, err)
		}
	}
	out, err = pdf.GetBytesPdfReturnErr()
	if err != nil {
		return nil, fmt.Errorf("invoicepdf: write: %w", err)
	}
	return out, nil
}
