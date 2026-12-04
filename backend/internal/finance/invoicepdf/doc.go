// Package invoicepdf prints an issued invoice as a PDF (S6e): black and white, the seller's letterhead, the
// buyer, the lines with their tax, the tax by HSN code, the amount in words and the signature. It follows the
// same letterhead layout as the paper on screen.
//
// The same Doc always gives the same bytes: the creation date is the issue time, the fonts are embedded from
// this package and nothing reads the clock, so the SHA-256 stored when an invoice is issued proves that a copy
// sent again later is the original. Changing the layout here changes the bytes of new prints only: an issued
// invoice's stored PDF stays its original, and a reprint that no longer matches is refused rather than sent.
package invoicepdf

import (
	"embed"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
)

// The brand fonts, both under the SIL Open Font License (the licence files sit beside them).
//
//go:embed fonts/*.ttf
var fontFiles embed.FS

// Party is a name with its address as printed: the buyer or the delivery address.
type Party struct {
	Name    string
	Address []string // address lines in order, empty ones are skipped
	GSTIN   string
	Phone   string
}

// Seller is the seller as copied onto the invoice when it was issued.
type Seller struct {
	TradeName      string
	LegalName      string
	Address        []string
	GSTIN          string
	StateCode      string
	StateName      string
	Email          string
	Phone          string
	SignatoryName  string
	SignatoryTitle string
	Terms          string
	Footer         string
	Signature      []byte // a see-through PNG, nil prints an empty line to sign by hand
	BrandName      string // the lockup's wordmark (NORAVÉ); the legal lines keep the registered trade name
}

// Line is one saved invoice line with its tax.
type Line struct {
	Description   string
	SKU           string
	Barcode       string // the size's barcode when the invoice was issued, "" when none
	HSN           string
	Quantity      int
	Unit          string // NOS, PRS or SET
	PricePaise    int64
	DiscountPaise int64
	RateBP        int
	TaxablePaise  int64
	CGSTPaise     int64
	SGSTPaise     int64
	IGSTPaise     int64
	TotalPaise    int64
}

// Doc is everything printed on one invoice.
type Doc struct {
	Number         string
	Date           string    // YYYY-MM-DD, the invoice date
	IssuedAt       time.Time // written as the PDF's creation date
	Seller         Seller
	BillTo         Party
	ShipTo         *Party // nil when the goods go to the billing address
	PlaceCode      string
	PlaceName      string
	Interstate     bool
	ReferenceLabel string // "Order" or "Amazon order", with Reference
	Reference      string
	Lines          []Line
	Totals         gst.Totals
	Words          string
	HSN            []gst.HSNRow
	Notes          string
	Specimen       bool // a test order's look at its invoice: marked as a test, never a tax invoice
	// Credit, when set, prints a credit note against this invoice (13b-3d): its own number and date, the invoice it
	// reduces and the reason, with the invoice's lines and totals as the amounts credited.
	Credit *Credit
}

// Credit is a credit note's own facts (Rule 53(1A)).
type Credit struct {
	Number   string
	Date     string // YYYY-MM-DD
	Reason   string
	IssuedAt time.Time // written as the PDF's creation date
}
