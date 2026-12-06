// Package invoice keeps GST invoices (S6d): drafts that can change, issuing with the next number of a gapless
// series, cancelling with a reason, and the one search box. The tax comes from the gst engine.
package invoice

import (
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
)

// Actor is who did something, for the audit log and the invoice's own history.
type Actor struct {
	ID   string
	Name string
}

// Sources: how the invoice was started.
const (
	SourceBlank       = "blank"
	SourceProduct     = "product"
	SourceOrder       = "order"
	SourceAmazonOrder = "amazon_order"
)

// Units printed on a line: pieces, pairs (boots) or sets.
var units = map[string]bool{"NOS": true, "PRS": true, "SET": true}

// MaxLines is the most lines one invoice holds.
const MaxLines = 100

// LineInput is one line as the form sends it. Prices include GST.
type LineInput struct {
	ProductID      *string `json:"product_id"`
	VariantID      *string `json:"variant_id"`
	SKU            string  `json:"sku"`
	Description    string  `json:"description"`
	HSN            string  `json:"hsn"`
	Quantity       int     `json:"quantity"`
	Unit           string  `json:"unit"`
	PricePaise     int64   `json:"price_paise"`
	DiscountPaise  int64   `json:"discount_paise"`
	RateBP         int     `json:"rate_bp"`
	OverRateBP     *int    `json:"over_rate_bp"`
	BandLimitPaise *int64  `json:"band_limit_paise"`
}

// Input is the invoice form: where it came from, the buyer, the addresses and the lines.
type Input struct {
	Source      string      `json:"source"`
	Reference   string      `json:"reference"`
	InvoiceDate string      `json:"invoice_date"` // YYYY-MM-DD, or "" for the day it is issued
	BuyerName   string      `json:"buyer_name"`
	BuyerGSTIN  string      `json:"buyer_gstin"`
	BuyerPhone  string      `json:"buyer_phone"`
	BuyerEmail  string      `json:"buyer_email"`
	BillLine1   string      `json:"bill_line1"`
	BillLine2   string      `json:"bill_line2"`
	BillCity    string      `json:"bill_city"`
	BillPincode string      `json:"bill_pincode"`
	BillState   string      `json:"bill_state"`
	ShipSame    bool        `json:"ship_same"`
	ShipName    string      `json:"ship_name"`
	ShipLine1   string      `json:"ship_line1"`
	ShipLine2   string      `json:"ship_line2"`
	ShipCity    string      `json:"ship_city"`
	ShipPincode string      `json:"ship_pincode"`
	ShipState   string      `json:"ship_state"`
	Notes       string      `json:"notes"`
	Lines       []LineInput `json:"lines"`
}

// PlaceOfSupply is the state the goods go to: the delivery address, or the billing address when they are the same.
func (in Input) PlaceOfSupply() string {
	if in.ShipSame {
		return in.BillState
	}
	return in.ShipState
}

// Line is a saved line with what the engine worked out.
type Line struct {
	LineInput
	// Barcode is the size's barcode copied when the invoice was issued ("" before Phase 3 or for a size without one).
	Barcode      string `json:"barcode"`
	RateApplied  int    `json:"rate_applied_bp"`
	TaxablePaise int64  `json:"taxable_paise"`
	CGSTPaise    int64  `json:"cgst_paise"`
	SGSTPaise    int64  `json:"sgst_paise"`
	IGSTPaise    int64  `json:"igst_paise"`
	TotalPaise   int64  `json:"total_paise"`
}

// Event is one entry in an invoice's own history.
type Event struct {
	Kind      string    `json:"kind"`
	Detail    string    `json:"detail"`
	ActorName string    `json:"actor_name"`
	At        time.Time `json:"at"`
}

// Seller is the seller as printed on an issued invoice, copied when it was issued.
type Seller struct {
	ProfileID      string  `json:"profile_id"`
	Version        int     `json:"version"`
	LegalName      string  `json:"legal_name"`
	TradeName      string  `json:"trade_name"`
	GSTIN          string  `json:"gstin"`
	StateCode      string  `json:"state_code"`
	StateName      string  `json:"state_name"`
	PAN            string  `json:"pan"`
	AddressLine1   string  `json:"address_line1"`
	AddressLine2   string  `json:"address_line2"`
	City           string  `json:"city"`
	Pincode        string  `json:"pincode"`
	Email          string  `json:"email"`
	Phone          string  `json:"phone"`
	LogoAssetID    *string `json:"logo_asset_id"`
	SignatureID    *string `json:"signature_id"`
	SignatoryName  string  `json:"signatory_name"`
	SignatoryTitle string  `json:"signatory_title"`
	Terms          string  `json:"terms"`
	Footer         string  `json:"footer"`
	// BrandName is the brand the lockup prints (NORAVÉ), from the published site when issued; empty on invoices
	// issued before it was kept, which print the trade name as they always did.
	BrandName string `json:"brand_name,omitempty"`
}

// Invoice is one invoice as Mission Control shows it.
type Invoice struct {
	ID              string        `json:"id"`
	Status          string        `json:"status"`
	Number          *string       `json:"number"`
	FY              *string       `json:"fy"`
	Input                         // the form fields
	PlaceOfSupply   string        `json:"place_of_supply"`
	PlaceName       string        `json:"place_of_supply_name"`
	Interstate      bool          `json:"interstate"`
	Totals          gst.Totals    `json:"totals"`
	AmountWords     string        `json:"amount_words"`
	SavedLines      []Line        `json:"saved_lines"`
	HSNSummary      []gst.HSNRow  `json:"hsn_summary"`
	Seller          *Seller       `json:"seller"`
	CancelReason    *string       `json:"cancel_reason"`
	CreatedByName   string        `json:"created_by_name"`
	CreatedAt       time.Time     `json:"created_at"`
	UpdatedByName   string        `json:"updated_by_name"`
	UpdatedAt       time.Time     `json:"updated_at"`
	IssuedByName    *string       `json:"issued_by_name"`
	IssuedAt        *time.Time    `json:"issued_at"`
	CancelledByName *string       `json:"cancelled_by_name"`
	CancelledAt     *time.Time    `json:"cancelled_at"`
	Events          []Event       `json:"events"`
	Issue           *IssuePreview `json:"issue"`       // drafts only: what issuing would give, or why not yet
	EmailReady      bool          `json:"email_ready"` // issued only: invoices can be emailed now
	// EwayNeeded: the consignment (GST included) is over its e-way bill limit, so it needs one before it ships (13e).
	EwayNeeded bool `json:"eway_needed"`
}

// IssuePreview tells a draft's page what issuing it would do now.
type IssuePreview struct {
	NextNumber string            `json:"next_number"`
	Today      string            `json:"today"`     // today in IST, YYYY-MM-DD
	MinDate    string            `json:"min_date"`  // the earliest date that may be picked
	Missing    map[string]string `json:"missing"`   // what still has to be filled in, by field
	Blocker    string            `json:"blocker"`   // a reason it cannot be issued at all yet ("" when it can)
	Duplicate  *string           `json:"duplicate"` // an invoice already issued for the same reference
}

// Row is one invoice in the list.
type Row struct {
	ID          string     `json:"id"`
	Status      string     `json:"status"`
	Source      string     `json:"source"`
	Reference   string     `json:"reference"`
	Number      *string    `json:"number"`
	InvoiceDate *string    `json:"invoice_date"`
	BuyerName   string     `json:"buyer_name"`
	TotalPaise  int64      `json:"total_paise"`
	UpdatedAt   time.Time  `json:"updated_at"`
	IssuedAt    *time.Time `json:"issued_at"`
	EwayNeeded  bool       `json:"eway_needed"` // over its e-way bill limit (13e)
}

// Filter narrows the list.
type Filter struct {
	Q        string
	Status   string
	DateFrom string
	DateTo   string
	Page     int
	Size     int
}

// ProductSize is one size of a product, ready to put on a line.
type ProductSize struct {
	ProductID   string `json:"product_id"`
	VariantID   string `json:"variant_id"`
	Description string `json:"description"` // "Ranch Felt Hat, size M"
	ProductName string `json:"product_name"`
	SizeLabel   string `json:"size_label"`
	SKU         string `json:"sku"`
	HSN         string `json:"hsn"`
	Unit        string `json:"unit"`
	PricePaise  int64  `json:"price_paise"`
	RateBP      *int   `json:"rate_bp"` // nil when the product has no GST rate yet
	OverRateBP  *int   `json:"over_rate_bp"`
	BandLimit   *int64 `json:"band_limit_paise"`
	Problem     string `json:"problem"` // what is missing before it can go on an invoice ("" when ready)
	Draft       bool   `json:"draft"`   // the product is not on the store yet
}

// Preview is the live total while the form is filled in.
type Preview struct {
	PlaceOfSupply string        `json:"place_of_supply"`
	PlaceName     string        `json:"place_of_supply_name"`
	SellerState   string        `json:"seller_state"`
	Interstate    bool          `json:"interstate"`
	Lines         []gst.LineTax `json:"lines"`
	Totals        gst.Totals    `json:"totals"`
	AmountWords   string        `json:"amount_words"`
	HSNSummary    []gst.HSNRow  `json:"hsn_summary"`
}
