package catalog

import "testing"

func codes(items []ReadinessItem) map[string]string {
	out := map[string]string{}
	for _, i := range items {
		out[i.Code] = i.Level
	}
	return out
}

func completeProduct() *Product {
	rate, over, count, limit := 5, 18, 1, int64(250000)
	month := "2026-03"
	return &Product{
		Description: "A felt hat.", SEODescription: "Felt hat.", HSNCode: "6506", GSTRatePercent: &rate,
		MakerKind: "manufacturer", MakerName: "Agra Works", MakerAddress: "Agra", NetQuantityCount: &count, NetQuantityUnit: "unit",
		MadeMonth: &month, MadeKind: "manufacture", CarePhone: "+91 98765 43210", GSTOverRatePercent: &over, GSTBandLimitPaise: &limit,
		Images:          []Image{{AssetID: "a"}},
		Variants:        []Variant{{Status: "active", StockOnHand: 4, Price: &PriceView{PricePaise: 149900}, Barcode: &BarcodeView{Code: "2000000000015", Kind: BarcodeInHouse}}},
		Details:         []Detail{{Label: "Material", Value: "Wool felt"}},
		InStoreCategory: true,
	}
}

func TestReadinessEmptyProduct(t *testing.T) {
	got := codes(Readiness(&Product{}))
	want := []string{"NO_DESCRIPTION", "NO_IMAGE", "NO_VARIANT", "NO_SEO_DESCRIPTION", "NO_HSN", "NO_GST_RATE", "NO_LEGAL_MAKER",
		"NO_LEGAL_QUANTITY", "NO_LEGAL_DATE", "NO_CARE_CONTACT"}
	for _, c := range want {
		if got[c] != "required" {
			t.Errorf("%s should be required, got %q", c, got[c])
		}
	}
	for _, c := range []string{"NO_PRICE", "NO_STOCK", "GST_BAND_EDGE", "NO_BARCODE"} {
		if _, ok := got[c]; ok {
			t.Errorf("%s must not fire on a product with no variants", c)
		}
	}
}

func TestReadinessCompleteProduct(t *testing.T) {
	if got := Readiness(completeProduct()); len(got) != 0 {
		t.Errorf("a complete product has nothing missing, got %v", got)
	}
}

func TestReadinessVariantRules(t *testing.T) {
	p := completeProduct()
	p.Variants = []Variant{{Status: "active", Price: &PriceView{PricePaise: 149900}}, {Status: "active"}}
	got := codes(Readiness(p))
	if got["NO_PRICE"] != "required" {
		t.Errorf("a variant without a price: %v", got)
	}
	if got["NO_STOCK"] != "warning" {
		t.Errorf("all at zero stock is a warning: %v", got)
	}
	// A size without a barcode is a warning, never a blocker; an archived one is not counted.
	if got["NO_BARCODE"] != "warning" {
		t.Errorf("a size without a barcode is a warning: %v", got)
	}
	p.Variants = []Variant{{Status: "archived"}}
	if _, ok := codes(Readiness(p))["NO_PRICE"]; ok {
		t.Error("archived variants never need a price")
	}
	if codes(Readiness(p))["NO_VARIANT"] != "required" {
		t.Error("only archived variants means no variant")
	}
}

func TestReadinessCareContactAndSections(t *testing.T) {
	p := completeProduct()
	p.CarePhone, p.CareEmail = "", "care@norave.in"
	if _, ok := codes(Readiness(p))["NO_CARE_CONTACT"]; ok {
		t.Error("an email alone is enough")
	}
	p.CareEmail = ""
	for _, i := range Readiness(p) {
		if i.Code == "NO_CARE_CONTACT" && i.Section != "tax" {
			t.Errorf("section = %s", i.Section)
		}
	}
	empty := Readiness(&Product{})
	sections := map[string]string{"NO_IMAGE": "images", "NO_VARIANT": "variants", "NO_DESCRIPTION": "basics", "NO_SEO_DESCRIPTION": "seo", "NO_HSN": "tax"}
	for _, i := range empty {
		if want, ok := sections[i.Code]; ok && i.Section != want {
			t.Errorf("%s points at %s, want %s", i.Code, i.Section, want)
		}
		if i.Message == "" {
			t.Errorf("%s has no message", i.Code)
		}
	}
}

func TestReadinessBandEdge(t *testing.T) {
	// 5 percent up to ₹2,500 and 18 percent above: a price from ₹2,625 to ₹2,950 is close to the change.
	tests := []struct {
		paise int64
		want  bool
	}{{249900, false}, {262499, false}, {262500, true}, {280000, true}, {295000, true}, {295001, false}}
	for _, tt := range tests {
		p := completeProduct()
		p.Variants = []Variant{{Status: "active", StockOnHand: 1, Price: &PriceView{PricePaise: tt.paise}}}
		_, got := codes(Readiness(p))["GST_BAND_EDGE"]
		if got != tt.want {
			t.Errorf("price %d: edge = %v, want %v", tt.paise, got, tt.want)
		}
	}
	p := completeProduct()
	p.GSTOverRatePercent, p.GSTBandLimitPaise = nil, nil
	p.Variants = []Variant{{Status: "active", StockOnHand: 1, Price: &PriceView{PricePaise: 280000}}}
	if _, ok := codes(Readiness(p))["GST_BAND_EDGE"]; ok {
		t.Error("no band, no edge warning")
	}
}

func TestReadinessNoCategoryIsAWarningOnly(t *testing.T) {
	p := completeProduct()
	p.InStoreCategory = false
	if got := codes(Readiness(p)); len(got) != 1 || got["NO_CATEGORY"] != "warning" {
		t.Errorf("in no category on the store: %v", got)
	}
}

func TestReadinessDetailsAreAWarningOnly(t *testing.T) {
	p := completeProduct()
	p.Details = nil
	items := Readiness(p)
	if len(items) != 1 || items[0].Code != "NO_DETAILS" || items[0].Level != levelWarning || items[0].Section != "story" {
		t.Fatalf("a product without details gets one warning in its own section, got %v", items)
	}
}

// R4: Google refuses a main photo under its minimum. What counts is the copy the store sends (the widest 4 by 5 cut,
// else the uncropped one), because the saved copies step down: a photo 600 wide is only sent 320 wide.
func TestReadinessSmallPhotoForGoogle(t *testing.T) {
	size := func(ratio string, w, h int) string {
		return `{"ratio":"` + ratio + `","width":` + itoa(w) + `,"height":` + itoa(h) + `,"key":"k"}`
	}
	tests := []struct {
		name, variants string
		small          bool
	}{
		{"large enough", `[` + size("4x5", 320, 400) + `,` + size("4x5", 640, 800) + `]`, false},
		{"only the smallest copy", `[` + size("4x5", 320, 400) + `,` + size("orig", 640, 480) + `]`, true},
		{"exactly the minimum", `[` + size("orig", 500, 500) + `]`, false},
		{"one side short", `[` + size("orig", 960, 499) + `]`, true},
		{"no copies known", `[]`, false},
		{"not readable", `nope`, false},
	}
	for _, tt := range tests {
		if got := smallForGoogle([]byte(tt.variants)); got != tt.small {
			t.Errorf("%s: %v", tt.name, got)
		}
	}
	p := completeProduct()
	p.Images = []Image{{AssetID: "a", SmallForGoogle: true}, {AssetID: "b"}}
	got := Readiness(p)
	if len(got) != 1 || got[0].Code != "SMALL_PHOTO" || got[0].Level != "warning" || got[0].Section != "images" {
		t.Errorf("a small first photo is one reminder on Images: %v", got)
	}
	p.Images = []Image{{AssetID: "b"}, {AssetID: "a", SmallForGoogle: true}}
	if got := Readiness(p); len(got) != 0 {
		t.Errorf("only the first photo counts: %v", got)
	}
}

func TestReadinessComingSoonNeedsNoSaleFacts(t *testing.T) {
	// Only pictures and words: enough for Notify me, never enough to sell.
	p := &Product{SellState: SellNotify, Description: "A boot.", SEODescription: "Boot.", Images: []Image{{AssetID: "a"}}, Variants: []Variant{{Status: "active"}}}
	for _, i := range Readiness(p) {
		if i.Level == levelRequired {
			t.Errorf("%s blocks a coming soon piece", i.Code)
		}
		if i.Code == "NO_PRICE" && i.Message != soonPrice {
			t.Errorf("message: %q", i.Message)
		}
	}
	for _, state := range []string{SellPreorder, SellReady} {
		p.SellState = state
		got := codes(Readiness(p))
		for _, c := range []string{"NO_PRICE", "NO_HSN", "NO_GST_RATE", "NO_LEGAL_MAKER", "NO_LEGAL_QUANTITY", "NO_LEGAL_DATE", "NO_CARE_CONTACT"} {
			if got[c] != levelRequired {
				t.Errorf("%s must block %s, got %q", c, state, got[c])
			}
		}
	}
	p.SellState, p.Images = SellNotify, nil
	if codes(Readiness(p))["NO_IMAGE"] != levelRequired {
		t.Error("a coming soon piece still needs a picture")
	}
}
