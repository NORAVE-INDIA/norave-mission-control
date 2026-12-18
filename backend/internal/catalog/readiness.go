package catalog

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

func has(s string) bool { return s != "" }

// readinessChecks is the one place that says what a product needs. To add or change a rule, change this list.
var readinessChecks = []readinessCheck{
	{"NO_DESCRIPTION", "Add a description.", sectionBasics, levelRequired,
		func(p *Product, _ []Variant) bool { return !has(p.Description) }},
	{"NO_IMAGE", "Add at least one image.", sectionImages, levelRequired,
		func(p *Product, _ []Variant) bool { return len(p.Images) == 0 }},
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
		if c.missing(p, active) {
			out = append(out, ReadinessItem{Code: c.code, Message: c.message, Section: c.section, Level: c.level})
		}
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
