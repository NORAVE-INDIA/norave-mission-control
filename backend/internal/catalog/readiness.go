package catalog

import (
	"encoding/json"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/media/process"
)

// Editor sections a readiness item points at.
const (
	sectionBasics   = "basics"
	sectionImages   = "images"
	sectionVariants = "variants"
	sectionPrices   = "prices"
	sectionStock    = "stock"
	sectionSEO      = "seo"
	sectionStory    = "story"
	sectionFit      = "fit"
	sectionTax      = "tax"
)

// Readiness levels. Required items block publishing (in S5b), warnings never do.
const (
	levelRequired = "required"
	levelWarning  = "warning"
)

// readinessCheck is one line of the list below: when it fires, what it says and where it points.
type readinessCheck struct {
	code, message, section, level string
	missing                       func(p *Product, active []Variant) bool
}

// googleMinSide is the least pixels a side Google Shopping takes in a product's main photo: 500 by 500 for every kind of
// product, enforced from 31 Jan 2027 (Merchant Center product data specification update 2026).
const googleMinSide = 500

// smallForGoogle tells whether the copy of a photo the store sends to Google is under its minimum. The store sends its
// widest 4 by 5 cut, else the widest uncropped one (buildImageOf in the store's catalog). False when no copy is known.
func smallForGoogle(raw []byte) bool {
	var vs []media.VariantInfo
	if json.Unmarshal(raw, &vs) != nil {
		return false
	}
	for _, ratio := range []string{"4x5", process.RatioOrig} {
		var widest media.VariantInfo
		for _, v := range vs {
			if v.Ratio == ratio && v.Width > widest.Width {
				widest = v
			}
		}
		if widest.Width > 0 {
			return widest.Width < googleMinSide || widest.Height < googleMinSide
		}
	}
	return false
}

func has(s string) bool { return s != "" }

// readinessChecks is the one place that says what a product needs. To add or change a rule, change this list.
var readinessChecks = []readinessCheck{
	{"NO_DESCRIPTION", "Add a description.", sectionBasics, levelRequired,
		func(p *Product, _ []Variant) bool { return !has(p.Description) }},
	{"NO_IMAGE", "Add at least one image.", sectionImages, levelRequired,
		func(p *Product, _ []Variant) bool { return len(p.Images) == 0 }},
	// R4: a warning only. Google leaves a product out when its main photo is too small.
	{"SMALL_PHOTO", "The first photo is too small for Google Shopping. Choose a larger one.", sectionImages, levelWarning,
		func(p *Product, _ []Variant) bool { return len(p.Images) > 0 && p.Images[0].SmallForGoogle }},
	{"NO_VARIANT", "Add at least one variant.", sectionVariants, levelRequired,
		func(_ *Product, active []Variant) bool { return len(active) == 0 }},
	{"NO_PRICE", "Set a price for every variant.", sectionPrices, levelRequired,
		func(_ *Product, active []Variant) bool {
			for _, v := range active {
				if v.Price == nil {
					return true
				}
			}
			return false
		}},
	{"NO_SEO_DESCRIPTION", "Add a search description.", sectionSEO, levelRequired,
		func(p *Product, _ []Variant) bool { return !has(p.SEODescription) }},
	{"NO_HSN", "Add the HSN code.", sectionTax, levelRequired,
		func(p *Product, _ []Variant) bool { return !has(p.HSNCode) }},
	{"NO_GST_RATE", "Choose the GST rate.", sectionTax, levelRequired,
		func(p *Product, _ []Variant) bool { return p.GSTRatePercent == nil }},
	{"NO_LEGAL_MAKER", "Add who made it: type, name and address.", sectionTax, levelRequired,
		func(p *Product, _ []Variant) bool {
			return !has(p.MakerKind) || !has(p.MakerName) || !has(p.MakerAddress)
		}},
	{"NO_LEGAL_QUANTITY", "Add the net quantity.", sectionTax, levelRequired,
		func(p *Product, _ []Variant) bool { return p.NetQuantityCount == nil || !has(p.NetQuantityUnit) }},
	{"NO_LEGAL_DATE", "Add the month and year of making or import.", sectionTax, levelRequired,
		func(p *Product, _ []Variant) bool { return p.MadeMonth == nil || !has(p.MadeKind) }},
	{"NO_CARE_CONTACT", "Add a consumer care phone or email.", sectionTax, levelRequired,
		func(p *Product, _ []Variant) bool { return !has(p.CarePhone) && !has(p.CareEmail) }},
	{"NO_STOCK", "Nothing is in stock yet.", sectionStock, levelWarning,
		func(_ *Product, active []Variant) bool {
			if len(active) == 0 {
				return false
			}
			for _, v := range active {
				if v.StockOnHand > 0 {
					return false
				}
			}
			return true
		}},
	// Phase 1: a warning only. Labels, Stock in and packing by scanning need a barcode, selling does not.
	{"NO_BARCODE", "Some sizes have no barcode yet. Give them one under Variants, or on the Barcodes page.", sectionVariants, levelWarning,
		func(_ *Product, active []Variant) bool {
			for _, v := range active {
				if v.Barcode == nil {
					return true
				}
			}
			return false
		}},
	{"GST_BAND_EDGE", "A price sits close to the GST rate change. Ask your CA how it is read.", sectionTax, levelWarning,
		func(p *Product, active []Variant) bool { return bandEdgeHit(p, active) }},
	// Phase 2: a warning only. Search engines and AI assistants quote products with clear facts far more often.
	{"NO_DETAILS", "Add a few details, like the material and care, so shoppers and search engines get the facts.", sectionStory, levelWarning,
		func(p *Product, _ []Variant) bool { return len(p.Details) == 0 }},
	// Phase 4: a warning only. A chart beside the size picker heads off size returns.
	{"NO_CATEGORY", "Put it in a category and publish that category, so shoppers browsing the store find it.", sectionBasics, levelWarning,
		func(p *Product, _ []Variant) bool { return !p.InStoreCategory }},
	{"NO_SIZE_CHART", "Link a size chart, so shoppers can check their size before they order.", sectionFit, levelWarning,
		func(p *Product, _ []Variant) bool { return p.UsesSize && p.SizeChartID == nil }},
}

// soonPrice is what NO_PRICE says while a piece is on Notify me.
const soonPrice = "No price yet. The store says Coming soon in its place."

// waitsForSale tells whether a check asks for something only a sale needs: the price, and the tax and legal facts. A
// piece on Notify me cannot be bought, so these remind and never block. Selling it asks for all of them again: here
// when its state changes, in OpenBatch, and for the price in the database (products_active_guard).
func waitsForSale(c readinessCheck) bool { return c.code == "NO_PRICE" || c.section == sectionTax }

// Readiness lists what a product still needs, in the order of readinessChecks.
func Readiness(p *Product) []ReadinessItem {
	active := make([]Variant, 0, len(p.Variants))
	for _, v := range p.Variants {
		if v.Status == "active" {
			active = append(active, v)
		}
	}
	out := []ReadinessItem{}
	for _, c := range readinessChecks {
		if !c.missing(p, active) {
			continue
		}
		it := ReadinessItem{Code: c.code, Message: c.message, Section: c.section, Level: c.level}
		if p.SellState == SellNotify && waitsForSale(c) {
			it.Level = levelWarning
			if c.code == "NO_PRICE" {
				it.Message = soonPrice
			}
		}
		out = append(out, it)
	}
	return out
}

// bandEdgeHit: a band is set and some price is between limit plus the lower rate and limit plus the higher rate
// (for 5 and 18 percent and ₹2,500 that is ₹2,625 to ₹2,950).
func bandEdgeHit(p *Product, active []Variant) bool {
	if p.GSTRatePercent == nil || p.GSTOverRatePercent == nil || p.GSTBandLimitPaise == nil {
		return false
	}
	lo, hi := *p.GSTRatePercent, *p.GSTOverRatePercent
	if lo > hi {
		lo, hi = hi, lo
	}
	limit := *p.GSTBandLimitPaise
	from := limit * int64(100+lo) / 100
	to := limit * int64(100+hi) / 100
	for _, v := range active {
		if v.Price != nil && v.Price.PricePaise >= from && v.Price.PricePaise <= to {
			return true
		}
	}
	return false
}
