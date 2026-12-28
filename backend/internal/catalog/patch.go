package catalog

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// Field is one value of a patch. Set tells a key that was sent (even as null) from one that was left out.
// A null or an empty text clears the value.
type Field[T any] struct {
	Set   bool
	Value *T
}

// UnmarshalJSON marks the field as sent. Decoding calls it for null too.
func (f *Field[T]) UnmarshalJSON(b []byte) error {
	f.Set = true
	if string(b) == "null" {
		f.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	f.Value = &v
	return nil
}

// The three ways a product is sold. Notify me is the start: people join a list.
const (
	SellNotify   = "notify"
	SellPreorder = "preorder"
	SellReady    = "ready"
)

// sellStateName is the plain name of a selling state, for the changes view.
func sellStateName(s string) string {
	switch s {
	case SellNotify:
		return "Notify me"
	case SellPreorder:
		return "Pre-order"
	case SellReady:
		return "Ready to ship"
	}
	return ""
}

// Who a product is for (R4). Google Shopping asks it of every product; men is the start.
const (
	MadeForMen      = "men"
	MadeForWomen    = "women"
	MadeForEveryone = "everyone"
)

// madeForName is the plain name of who a product is for, for the changes view.
func madeForName(s string) string {
	switch s {
	case MadeForMen:
		return "Men"
	case MadeForWomen:
		return "Women"
	case MadeForEveryone:
		return "Everyone"
	}
	return ""
}

// ProductPatch is the body of PATCH /products/{id}. Every key except version is optional.
// To add a product field: add it here, to productEdit, to textRules (or the number part of apply), to
// editFields, to editFromRow and to params.
type ProductPatch struct {
	Version            int               `json:"version" validate:"required,min=1"`
	Name               Field[string]     `json:"name"`
	Slug               Field[string]     `json:"slug"`
	Description        Field[string]     `json:"description"`
	SKUPrefix          Field[string]     `json:"sku_prefix"`
	SubBrandID         Field[string]     `json:"sub_brand_id"`
	UsesSize           Field[bool]       `json:"uses_size"`
	UsesColour         Field[bool]       `json:"uses_colour"`
	SellState          Field[string]     `json:"sell_state"`
	SEOTitle           Field[string]     `json:"seo_title"`
	SEODescription     Field[string]     `json:"seo_description"`
	HSNCode            Field[string]     `json:"hsn_code"`
	GSTRatePercent     Field[int]        `json:"gst_rate_percent"`
	GSTOverRatePercent Field[int]        `json:"gst_over_rate_percent"`
	GSTBandLimitPaise  Field[int64]      `json:"gst_band_limit_paise"`
	AmazonASIN         Field[string]     `json:"amazon_asin"`
	CountryOfOrigin    Field[string]     `json:"country_of_origin"`
	MakerKind          Field[string]     `json:"maker_kind"`
	MakerName          Field[string]     `json:"maker_name"`
	MakerAddress       Field[string]     `json:"maker_address"`
	NetQuantityCount   Field[int]        `json:"net_quantity_count"`
	NetQuantityUnit    Field[string]     `json:"net_quantity_unit"`
	MadeMonth          Field[string]     `json:"made_month"`
	MadeKind           Field[string]     `json:"made_kind"`
	CareName           Field[string]     `json:"care_name"`
	CarePhone          Field[string]     `json:"care_phone"`
	CareEmail          Field[string]     `json:"care_email"`
	Details            Field[[]Detail]   `json:"details"`
	Questions          Field[[]Question] `json:"questions"`
	// SizeChartID and FitNote (Phase 4): the chart shoppers open from the size picker, and a short line on fit.
	SizeChartID Field[string] `json:"size_chart_id"`
	FitNote     Field[string] `json:"fit_note"`
	// Pairs (U4): the Wear it with picks, product ids in the order the store shows them.
	Pairs Field[[]string] `json:"pairs"`
	// MadeFor (R4): men, women or everyone.
	MadeFor Field[string] `json:"made_for"`
}

// productEdit is the working copy of a product's editable fields. Empty text means not set. The json names are
// the API names of the fields: they are the keys of a snapshot and of a working copy stored in the database.
type productEdit struct {
	Name           string `json:"name"`
	Slug           string `json:"slug"`
	Description    string `json:"description"`
	SKUPrefix      string `json:"sku_prefix"`
	SubBrandID     string `json:"sub_brand_id"`
	SEOTitle       string `json:"seo_title"`
	SEODescription string `json:"seo_description"`
	HSN            string `json:"hsn_code"`
	ASIN           string `json:"amazon_asin"`
	Country        string `json:"country_of_origin"`
	MakerKind      string `json:"maker_kind"`
	MakerName      string `json:"maker_name"`
	MakerAddress   string `json:"maker_address"`
	NetUnit        string `json:"net_quantity_unit"`
	MadeMonth      string `json:"made_month"`
	MadeKind       string `json:"made_kind"`
	CareName       string `json:"care_name"`
	CarePhone      string `json:"care_phone"`
	CareEmail      string `json:"care_email"`
	UsesSize       bool   `json:"uses_size"`
	UsesColour     bool   `json:"uses_colour"`
	SellState      string `json:"sell_state"`
	// LookbookEnabled is set from the Lookbook section (SetLookbook), never from a patch.
	LookbookEnabled bool   `json:"lookbook_enabled"`
	GSTRate         *int   `json:"gst_rate_percent"` // GST in percent
	GSTOver         *int   `json:"gst_over_rate_percent"`
	NetCount        *int   `json:"net_quantity_count"`
	BandLimit       *int64 `json:"gst_band_limit_paise"`
	// Details and Questions (Phase 2) are the product's facts and questions, always lists.
	Details   []Detail   `json:"details"`
	Questions []Question `json:"questions"`
	// SizeChartID and FitNote (Phase 4): the linked size chart (empty for none) and the fit line.
	SizeChartID string `json:"size_chart_id"`
	FitNote     string `json:"fit_note"`
	// Pairs (U4): the Wear it with picks, always a list.
	Pairs []string `json:"pairs"`
	// MadeFor (R4): men, women or everyone, never empty.
	MadeFor string `json:"made_for"`
}

func percentOf(bp *int32) *int {
	if bp == nil {
		return nil
	}
	v := int(*bp) / 100
	return &v
}

func intOf(n *int32) *int {
	if n == nil {
		return nil
	}
	v := int(*n)
	return &v
}

func editFromRow(r dbq.CatalogProduct) productEdit {
	e := productEdit{
		Name: r.Name, Slug: r.Slug, Description: r.Description, SKUPrefix: deref(r.SkuPrefix), SubBrandID: deref(r.SubBrandID),
		SEOTitle: deref(r.SeoTitle), SEODescription: deref(r.SeoDescription), HSN: deref(r.HsnCode), ASIN: deref(r.AmazonAsin),
		Country: r.CountryOfOrigin, MakerKind: deref(r.MakerKind), MakerName: deref(r.MakerName), MakerAddress: deref(r.MakerAddress),
		NetUnit: deref(r.NetQuantityUnit), MadeKind: deref(r.MadeKind), CareName: deref(r.CareName), CarePhone: deref(r.CarePhone),
		CareEmail: deref(r.CareEmail), UsesSize: r.UsesSize, UsesColour: r.UsesColour, LookbookEnabled: r.LookbookEnabled, SellState: r.SellState,
		GSTRate: percentOf(r.GstRateBp), GSTOver: percentOf(r.GstOverRateBp), NetCount: intOf(r.NetQuantityCount), BandLimit: r.GstBandLimitPaise,
		Details: detailsOf(r.Details), Questions: questionsOf(r.Questions), SizeChartID: deref(r.SizeChartID), FitNote: r.FitNote,
		Pairs: listOf(r.Pairs), MadeFor: r.MadeFor,
	}
	if r.MadeOn.Valid {
		e.MadeMonth = r.MadeOn.Time.Format("2006-01")
	}
	return e
}

func bpOf(p *int) *int32 {
	if p == nil {
		return nil
	}
	v := int32(*p * 100) //nolint:gosec // percent is one of the allowed rates
	return &v
}

func countOf(p *int) *int32 {
	if p == nil {
		return nil
	}
	v := int32(*p) //nolint:gosec // 1 to 1000, checked before
	return &v
}

func (e productEdit) params(id string) dbq.UpdateProductParams {
	var madeOn pgtype.Date
	if t, err := time.Parse("2006-01", e.MadeMonth); err == nil {
		madeOn = pgtype.Date{Time: t, Valid: true}
	}
	return dbq.UpdateProductParams{
		ID: id, Name: e.Name, Slug: e.Slug, Description: e.Description, SkuPrefix: nilIfEmpty(e.SKUPrefix),
		SubBrandID: nilIfEmpty(e.SubBrandID), UsesSize: e.UsesSize, UsesColour: e.UsesColour,
		SeoTitle: nilIfEmpty(e.SEOTitle), SeoDescription: nilIfEmpty(e.SEODescription), HsnCode: nilIfEmpty(e.HSN),
		GstRateBp: bpOf(e.GSTRate), GstOverRateBp: bpOf(e.GSTOver), GstBandLimitPaise: e.BandLimit, AmazonAsin: nilIfEmpty(e.ASIN),
		CountryOfOrigin: e.Country, MakerKind: nilIfEmpty(e.MakerKind), MakerName: nilIfEmpty(e.MakerName),
		MakerAddress: nilIfEmpty(e.MakerAddress), NetQuantityCount: countOf(e.NetCount), NetQuantityUnit: nilIfEmpty(e.NetUnit),
		MadeOn: madeOn, MadeKind: nilIfEmpty(e.MadeKind), CareName: nilIfEmpty(e.CareName), CarePhone: nilIfEmpty(e.CarePhone),
		CareEmail: nilIfEmpty(e.CareEmail), LookbookEnabled: e.LookbookEnabled, SellState: e.SellState,
		Details: storyJSON(e.Details), Questions: storyJSON(e.Questions), SizeChartID: nilIfEmpty(e.SizeChartID), FitNote: e.FitNote,
		Pairs: listOf(e.Pairs), MadeFor: e.MadeFor,
	}
}

// editFields lists every editable field by its API name, for the audit row (only changed fields are kept).
var editFields = []struct {
	key string
	get func(e *productEdit) any
}{
	{"name", func(e *productEdit) any { return e.Name }},
	{"slug", func(e *productEdit) any { return e.Slug }},
	{"description", func(e *productEdit) any { return e.Description }},
	{"sku_prefix", func(e *productEdit) any { return e.SKUPrefix }},
	{"sub_brand_id", func(e *productEdit) any { return e.SubBrandID }},
	{"uses_size", func(e *productEdit) any { return e.UsesSize }},
	{"uses_colour", func(e *productEdit) any { return e.UsesColour }},
	{"sell_state", func(e *productEdit) any { return e.SellState }},
	{"seo_title", func(e *productEdit) any { return e.SEOTitle }},
	{"seo_description", func(e *productEdit) any { return e.SEODescription }},
	{"hsn_code", func(e *productEdit) any { return e.HSN }},
	{"gst_rate_percent", func(e *productEdit) any { return e.GSTRate }},
	{"gst_over_rate_percent", func(e *productEdit) any { return e.GSTOver }},
	{"gst_band_limit_paise", func(e *productEdit) any { return e.BandLimit }},
	{"amazon_asin", func(e *productEdit) any { return e.ASIN }},
	{"country_of_origin", func(e *productEdit) any { return e.Country }},
	{"maker_kind", func(e *productEdit) any { return e.MakerKind }},
	{"maker_name", func(e *productEdit) any { return e.MakerName }},
	{"maker_address", func(e *productEdit) any { return e.MakerAddress }},
	{"net_quantity_count", func(e *productEdit) any { return e.NetCount }},
	{"net_quantity_unit", func(e *productEdit) any { return e.NetUnit }},
	{"made_month", func(e *productEdit) any { return e.MadeMonth }},
	{"made_kind", func(e *productEdit) any { return e.MadeKind }},
	{"care_name", func(e *productEdit) any { return e.CareName }},
	{"care_phone", func(e *productEdit) any { return e.CarePhone }},
	{"care_email", func(e *productEdit) any { return e.CareEmail }},
	{"details", func(e *productEdit) any { return e.Details }},
	{"questions", func(e *productEdit) any { return e.Questions }},
	{"size_chart_id", func(e *productEdit) any { return e.SizeChartID }},
	{"fit_note", func(e *productEdit) any { return e.FitNote }},
	{"pairs", func(e *productEdit) any { return listOf(e.Pairs) }},
	{"made_for", func(e *productEdit) any { return e.MadeFor }},
}

// diffEdits returns the changed fields before and after, for the audit row.
func diffEdits(before, after productEdit) (b, a map[string]any) {
	b, a = map[string]any{}, map[string]any{}
	for _, f := range editFields {
		old, now := f.get(&before), f.get(&after)
		if !sameValue(old, now) {
			b[f.key], a[f.key] = old, now
		}
	}
	return b, a
}

func sameValue(x, y any) bool {
	bx, _ := json.Marshal(x)
	by, _ := json.Marshal(y)
	return string(bx) == string(by)
}

// textRule is one text field of the patch: its name, where it lives, its limit and any extra check.
type textRule[P, E any] struct {
	key       string
	sent      func(p *P) Field[string]
	dst       func(e *E) *string
	max       int
	multiline bool
	required  bool
	// check may fix the value up (case, ASIN from a link) or return a message when it is not acceptable.
	check func(v string, now time.Time) (string, string)
}

func oneOf(msg string, allowed ...string) func(string, time.Time) (string, string) {
	return func(v string, _ time.Time) (string, string) {
		for _, a := range allowed {
			if v == a {
				return v, ""
			}
		}
		return "", msg
	}
}

// textRules is the list of text fields. To change a limit or a format, change its line.
var textRules = []textRule[ProductPatch, productEdit]{
	{key: "name", sent: func(p *ProductPatch) Field[string] { return p.Name }, dst: func(e *productEdit) *string { return &e.Name }, max: 200, required: true},
	{key: "slug", sent: func(p *ProductPatch) Field[string] { return p.Slug }, dst: func(e *productEdit) *string { return &e.Slug }, max: MaxSlugLen, required: true,
		check: func(v string, _ time.Time) (string, string) {
			if !ValidSlug(v) {
				return "", "Use lower case letters, numbers and single hyphens."
			}
			return v, ""
		}},
	{key: "description", sent: func(p *ProductPatch) Field[string] { return p.Description }, dst: func(e *productEdit) *string { return &e.Description }, max: maxDescription, multiline: true},
	{key: "sku_prefix", sent: func(p *ProductPatch) Field[string] { return p.SKUPrefix }, dst: func(e *productEdit) *string { return &e.SKUPrefix }, max: 20,
		check: func(v string, _ time.Time) (string, string) {
			v = strings.ToUpper(v)
			if !ValidSKUPrefix(v) {
				return "", "Use 2 to 20 capital letters, numbers or hyphens, for example NRV-HAT."
			}
			return v, ""
		}},
	{key: "sell_state", sent: func(p *ProductPatch) Field[string] { return p.SellState }, dst: func(e *productEdit) *string { return &e.SellState }, max: 10, required: true,
		check: oneOf("Choose Notify me, Pre-order or Ready to ship.", SellNotify, SellPreorder, SellReady)},
	{key: "made_for", sent: func(p *ProductPatch) Field[string] { return p.MadeFor }, dst: func(e *productEdit) *string { return &e.MadeFor }, max: 10, required: true,
		check: oneOf("Choose Men, Women or Everyone.", MadeForMen, MadeForWomen, MadeForEveryone)},
	{key: "seo_title", sent: func(p *ProductPatch) Field[string] { return p.SEOTitle }, dst: func(e *productEdit) *string { return &e.SEOTitle }, max: 70},
	{key: "seo_description", sent: func(p *ProductPatch) Field[string] { return p.SEODescription }, dst: func(e *productEdit) *string { return &e.SEODescription }, max: 160},
	{key: "hsn_code", sent: func(p *ProductPatch) Field[string] { return p.HSNCode }, dst: func(e *productEdit) *string { return &e.HSN }, max: 8,
		check: func(v string, _ time.Time) (string, string) {
			if !ValidHSN(v) {
				return "", "The HSN code has 4, 6 or 8 digits."
			}
			return v, ""
		}},
	{key: "amazon_asin", sent: func(p *ProductPatch) Field[string] { return p.AmazonASIN }, dst: func(e *productEdit) *string { return &e.ASIN }, max: 300,
		check: func(v string, _ time.Time) (string, string) {
			asin, ok := ParseASIN(v)
			if !ok {
				return "", "Paste the 10 character ASIN or an amazon.in product link."
			}
			return asin, ""
		}},
	{key: "country_of_origin", sent: func(p *ProductPatch) Field[string] { return p.CountryOfOrigin }, dst: func(e *productEdit) *string { return &e.Country }, max: 60, required: true},
	{key: "maker_kind", sent: func(p *ProductPatch) Field[string] { return p.MakerKind }, dst: func(e *productEdit) *string { return &e.MakerKind }, max: 20,
		check: oneOf("Choose manufacturer, packer or importer.", "manufacturer", "packer", "importer")},
	{key: "maker_name", sent: func(p *ProductPatch) Field[string] { return p.MakerName }, dst: func(e *productEdit) *string { return &e.MakerName }, max: 150},
	{key: "maker_address", sent: func(p *ProductPatch) Field[string] { return p.MakerAddress }, dst: func(e *productEdit) *string { return &e.MakerAddress }, max: 400, multiline: true},
	{key: "net_quantity_unit", sent: func(p *ProductPatch) Field[string] { return p.NetQuantityUnit }, dst: func(e *productEdit) *string { return &e.NetUnit }, max: 10,
		check: oneOf("Choose unit, pair or set.", "unit", "pair", "set")},
	{key: "made_month", sent: func(p *ProductPatch) Field[string] { return p.MadeMonth }, dst: func(e *productEdit) *string { return &e.MadeMonth }, max: 7,
		check: func(v string, now time.Time) (string, string) {
			if _, ok := ParseMadeMonth(v, now); !ok {
				return "", "Use a month like 2026-03, from January 2000 to next month."
			}
			return v, ""
		}},
	{key: "made_kind", sent: func(p *ProductPatch) Field[string] { return p.MadeKind }, dst: func(e *productEdit) *string { return &e.MadeKind }, max: 20,
		check: oneOf("Choose manufacture or import.", "manufacture", "import")},
	{key: "care_name", sent: func(p *ProductPatch) Field[string] { return p.CareName }, dst: func(e *productEdit) *string { return &e.CareName }, max: 100},
	{key: "care_phone", sent: func(p *ProductPatch) Field[string] { return p.CarePhone }, dst: func(e *productEdit) *string { return &e.CarePhone }, max: 20,
		check: func(v string, _ time.Time) (string, string) {
			p, ok := NormalizePhone(v)
			if !ok {
				return "", "Use digits, spaces and an optional leading plus, 8 to 15 digits."
			}
			return p, ""
		}},
	{key: "fit_note", sent: func(p *ProductPatch) Field[string] { return p.FitNote }, dst: func(e *productEdit) *string { return &e.FitNote }, max: 200},
	{key: "care_email", sent: func(p *ProductPatch) Field[string] { return p.CareEmail }, dst: func(e *productEdit) *string { return &e.CareEmail }, max: 254,
		check: func(v string, _ time.Time) (string, string) {
			if !ValidEmail(v) {
				return "", "Enter a valid email address."
			}
			return v, ""
		}},
}

// applyTexts puts the text fields of a patch on a working copy and returns the problem per field. A text that is
// sent empty clears the value (unless the field is required). Products and collections share it.
func applyTexts[P, E any](rules []textRule[P, E], p *P, e *E, now time.Time) map[string]string {
	bad := map[string]string{}
	for _, r := range rules {
		f := r.sent(p)
		if !f.Set {
			continue
		}
		raw := ""
		if f.Value != nil {
			raw = *f.Value
		}
		v, ok := CleanText(raw, r.multiline)
		switch {
		case !ok:
			bad[r.key] = "Remove the special characters."
		case tooLong(v, r.max):
			bad[r.key] = "Keep this to " + itoa(r.max) + " characters or fewer."
		case v == "" && r.required:
			bad[r.key] = "This is required."
		case v != "" && r.check != nil:
			fixed, msg := r.check(v, now)
			if msg != "" {
				bad[r.key] = msg
			} else {
				*r.dst(e) = fixed
			}
		default:
			*r.dst(e) = v
		}
	}
	return bad
}

// apply puts the patch on the working copy and returns the problem per field. A text that is sent empty clears
// the value (unless the field is required).
func (e *productEdit) apply(p ProductPatch, now time.Time) map[string]string {
	bad := applyTexts(textRules, &p, e, now)
	if p.SubBrandID.Set {
		id := ""
		if p.SubBrandID.Value != nil {
			id = strings.TrimSpace(*p.SubBrandID.Value)
		}
		if id != "" && !auth.IsUUID(id) {
			bad["sub_brand_id"] = "Choose a sub brand from the list."
		} else {
			e.SubBrandID = id
		}
	}
	if p.SizeChartID.Set {
		id := ""
		if p.SizeChartID.Value != nil {
			id = strings.ToLower(strings.TrimSpace(*p.SizeChartID.Value))
		}
		if id != "" && !auth.IsUUID(id) {
			bad["size_chart_id"] = "Choose a size chart from the list."
		} else {
			e.SizeChartID = id
		}
	}
	if p.UsesSize.Set && p.UsesSize.Value != nil {
		e.UsesSize = *p.UsesSize.Value
	}
	if p.UsesColour.Set && p.UsesColour.Value != nil {
		e.UsesColour = *p.UsesColour.Value
	}
	e.applyNumbers(p, bad)
	if p.Details.Set {
		var in []Detail
		if p.Details.Value != nil {
			in = *p.Details.Value
		}
		e.Details = checkDetails(in, bad) // a refused list fails the whole patch, so nothing half saves
	}
	if p.Questions.Set {
		var in []Question
		if p.Questions.Value != nil {
			in = *p.Questions.Value
		}
		e.Questions = CheckQuestions(in, "questions", bad)
	}
	if p.Pairs.Set {
		var in []string
		if p.Pairs.Value != nil {
			in = *p.Pairs.Value
		}
		if ids, msg := cleanPairs(in); msg != "" {
			bad["pairs"] = msg
		} else {
			e.Pairs = ids
		}
	}
	return bad
}

// applyNumbers handles the numeric fields: GST rates, the band limit and the net quantity.
func (e *productEdit) applyNumbers(p ProductPatch, bad map[string]string) {
	if p.GSTRatePercent.Set {
		e.GSTRate = checkRate(p.GSTRatePercent.Value, "gst_rate_percent", bad, e.GSTRate)
	}
	if p.GSTOverRatePercent.Set {
		e.GSTOver = checkRate(p.GSTOverRatePercent.Value, "gst_over_rate_percent", bad, e.GSTOver)
	}
	if p.GSTBandLimitPaise.Set {
		if v := p.GSTBandLimitPaise.Value; v != nil && (*v < 1 || *v > MaxPriceInPaise) {
			bad["gst_band_limit_paise"] = "Enter a price limit above zero, up to ₹10,00,000."
		} else {
			e.BandLimit = v
		}
	}
	if p.NetQuantityCount.Set {
		if v := p.NetQuantityCount.Value; v != nil && (*v < 1 || *v > 1000) {
			bad["net_quantity_count"] = "Enter a number from 1 to 1000."
		} else {
			e.NetCount = v
		}
	}
}

// checkRate accepts one of the allowed GST rates, or null to clear it. On a bad value it records the problem
// and keeps the old one.
func checkRate(v *int, key string, bad map[string]string, old *int) *int {
	if v == nil {
		return nil
	}
	if _, ok := GSTRateBP(*v); !ok {
		bad[key] = "Choose 0, 3, 5, 12, 18 or 28 percent."
		return old
	}
	return v
}
