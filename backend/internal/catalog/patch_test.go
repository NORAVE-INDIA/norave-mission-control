package catalog

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/publish"
)

func decodePatch(t *testing.T, body string) ProductPatch {
	t.Helper()
	var p ProductPatch
	dec := json.NewDecoder(strings.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return p
}

func TestFieldTellsNullFromMissing(t *testing.T) {
	p := decodePatch(t, `{"version":3,"sub_brand_id":null,"name":"Hat"}`)
	if !p.SubBrandID.Set || p.SubBrandID.Value != nil {
		t.Errorf("null must be set and empty: %+v", p.SubBrandID)
	}
	if !p.Name.Set || p.Name.Value == nil || *p.Name.Value != "Hat" {
		t.Errorf("name: %+v", p.Name)
	}
	if p.Slug.Set {
		t.Error("a key that was left out must not be set")
	}
}

var now = time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC)

func TestApplyPatch(t *testing.T) {
	e := productEdit{Name: "Hat", Slug: "hat", Country: "India", MakerKind: "manufacturer", HSN: "6506"}
	p := decodePatch(t, `{"version":1,"name":"  Classic hat ","description":"Line one\nLine two","sku_prefix":"nrv-hat","seo_title":"",
		"hsn_code":"","gst_rate_percent":5,"gst_over_rate_percent":18,"gst_band_limit_paise":250000,
		"amazon_asin":"https://www.amazon.in/dp/b0abcde123?th=1","care_phone":"+91 98765 43210","care_email":"care@norave.in",
		"made_month":"2026-03","maker_kind":"importer","net_quantity_count":2,"net_quantity_unit":"pair","uses_size":true}`)
	if bad := e.apply(p, now); len(bad) != 0 {
		t.Fatalf("unexpected problems: %v", bad)
	}
	checks := map[string][2]string{
		"name": {e.Name, "Classic hat"}, "description": {e.Description, "Line one\nLine two"}, "prefix": {e.SKUPrefix, "NRV-HAT"},
		"hsn cleared": {e.HSN, ""}, "asin": {e.ASIN, "B0ABCDE123"}, "phone": {e.CarePhone, "+91 98765 43210"},
		"month": {e.MadeMonth, "2026-03"}, "maker": {e.MakerKind, "importer"}, "unit": {e.NetUnit, "pair"},
	}
	for name, c := range checks {
		if c[0] != c[1] {
			t.Errorf("%s = %q, want %q", name, c[0], c[1])
		}
	}
	if e.GSTRate == nil || *e.GSTRate != 5 || e.GSTOver == nil || *e.GSTOver != 18 || e.BandLimit == nil || *e.BandLimit != 250000 {
		t.Errorf("gst fields: %v %v %v", e.GSTRate, e.GSTOver, e.BandLimit)
	}
	if e.NetCount == nil || *e.NetCount != 2 || !e.UsesSize || e.UsesColour {
		t.Error("count and option toggles")
	}
}

func TestApplyPatchRefusals(t *testing.T) {
	tests := []struct {
		name, body, field string
	}{
		{"empty name", `{"name":""}`, "name"},
		{"null name", `{"name":null}`, "name"},
		{"long name", `{"name":"` + strings.Repeat("a", 201) + `"}`, "name"},
		{"bad slug", `{"slug":"Not A Slug"}`, "slug"},
		{"empty slug", `{"slug":""}`, "slug"},
		{"description too long", `{"description":"` + strings.Repeat("a", 5001) + `"}`, "description"},
		{"seo title of 71", `{"seo_title":"` + strings.Repeat("a", 71) + `"}`, "seo_title"},
		{"seo title of 70", `{"seo_title":"` + strings.Repeat("a", 70) + `"}`, ""},
		{"seo description of 161", `{"seo_description":"` + strings.Repeat("a", 161) + `"}`, "seo_description"},
		{"hsn of 5", `{"hsn_code":"65061"}`, "hsn_code"},
		{"gst of 7", `{"gst_rate_percent":7}`, "gst_rate_percent"},
		{"over rate of 9", `{"gst_over_rate_percent":9}`, "gst_over_rate_percent"},
		{"band limit zero", `{"gst_band_limit_paise":0}`, "gst_band_limit_paise"},
		{"asin of 8", `{"amazon_asin":"B0ABCDE1"}`, "amazon_asin"},
		{"phone with letters", `{"care_phone":"98765abcde"}`, "care_phone"},
		{"bad email", `{"care_email":"care@"}`, "care_email"},
		{"made month in the future", `{"made_month":"2027-05"}`, "made_month"},
		{"made month before 2000", `{"made_month":"1999-12"}`, "made_month"},
		{"unknown maker kind", `{"maker_kind":"wizard"}`, "maker_kind"},
		{"unknown unit", `{"net_quantity_unit":"crate"}`, "net_quantity_unit"},
		{"count 0", `{"net_quantity_count":0}`, "net_quantity_count"},
		{"count 1001", `{"net_quantity_count":1001}`, "net_quantity_count"},
		{"empty country", `{"country_of_origin":""}`, "country_of_origin"},
		{"control character", `{"maker_name":"Agra\u0000Works"}`, "maker_name"},
		{"line break in a one line field", `{"care_name":"a\nb"}`, "care_name"},
		{"bad sub brand id", `{"sub_brand_id":"nope"}`, "sub_brand_id"},
		{"bad prefix", `{"sku_prefix":"a"}`, "sku_prefix"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := productEdit{Name: "Hat", Slug: "hat", Country: "India"}
			bad := e.apply(decodePatch(t, tt.body), now)
			if tt.field == "" {
				if len(bad) != 0 {
					t.Errorf("unexpected %v", bad)
				}
				return
			}
			if bad[tt.field] == "" {
				t.Errorf("want a problem on %s, got %v", tt.field, bad)
			}
		})
	}
}

func TestApplyNullClears(t *testing.T) {
	rate, over, limit := 5, 18, int64(250000)
	e := productEdit{Name: "Hat", Slug: "hat", Country: "India", SubBrandID: "0192e5c3-0000-7000-8000-000000000001", MadeMonth: "2026-03",
		GSTRate: &rate, GSTOver: &over, BandLimit: &limit, ASIN: "B0ABCDE123"}
	p := decodePatch(t, `{"sub_brand_id":null,"made_month":null,"gst_over_rate_percent":null,"gst_band_limit_paise":null,"amazon_asin":null}`)
	if bad := e.apply(p, now); len(bad) != 0 {
		t.Fatalf("unexpected %v", bad)
	}
	if e.SubBrandID != "" || e.MadeMonth != "" || e.GSTOver != nil || e.BandLimit != nil || e.ASIN != "" || e.GSTRate == nil {
		t.Errorf("null should clear what it names and nothing else: %+v", e)
	}
}

func TestDiffEditsKeepsOnlyChanges(t *testing.T) {
	before := productEdit{Name: "Hat", Slug: "hat", Country: "India"}
	after := before
	after.Name, after.HSN = "Classic hat", "6506"
	b, a := diffEdits(before, after)
	if len(a) != 2 || a["name"] != "Classic hat" || a["hsn_code"] != "6506" || b["name"] != "Hat" {
		t.Errorf("before %v after %v", b, a)
	}
	if b, a := diffEdits(before, before); len(a) != 0 || len(b) != 0 {
		t.Errorf("no change, no diff: %v %v", b, a)
	}
}

func TestParseProductList(t *testing.T) {
	ok := httptest.NewRequest("GET", "/v1/products?page=2&size=50&q=%20hat%20&status=draft&stock=low&for=women&view=trash&sort=name_desc&sub_brand=0192e5c3-0000-7000-8000-000000000001", nil)
	q, p := parseProductList(ok)
	if p != nil {
		t.Fatalf("unexpected %v", p)
	}
	if q.Page != 2 || q.Size != 50 || q.Q != "hat" || q.Status != "draft" || q.Stock != "low" || q.For != "women" || !q.Trash || q.Sort != SortNameDesc {
		t.Errorf("query = %+v", q)
	}
	def, p := parseProductList(httptest.NewRequest("GET", "/v1/products", nil))
	if p != nil || def.Page != 1 || def.Size != 20 || def.Sort != SortUpdated || def.Trash || def.Status != "" || def.Stock != "" || def.For != "" {
		t.Errorf("defaults = %+v, %v", def, p)
	}
	for _, bad := range []string{"page=0", "page=x", "size=15", "stock=few", "for=girls", "status=deleted", "view=all", "sort=price", "sub_brand=1", "sub_brand=none", "collection=x", "q=" + strings.Repeat("a", 101)} {
		if _, p := parseProductList(httptest.NewRequest("GET", "/v1/products?"+bad, nil)); p == nil || p.Code != "VALIDATION" || len(p.Fields) == 0 {
			t.Errorf("%s should be refused with VALIDATION, got %v", bad, p)
		}
	}
	if none, p := parseProductList(httptest.NewRequest("GET", "/v1/products?collection=none", nil)); p != nil || !none.NoCategory || none.Collection != "" {
		t.Errorf("collection=none = %+v, %v", none, p)
	}
	for _, s := range []string{"status=all", "status=active", "status=archived", "stock=all", "for=all", "for=everyone", "view=live"} {
		if _, p := parseProductList(httptest.NewRequest("GET", "/v1/products?"+s, nil)); p != nil {
			t.Errorf("%s should pass", s)
		}
	}
}

func TestPlanGenerate(t *testing.T) {
	prefix := "NRV-HAT"
	withPrefix := dbq.CatalogProduct{SkuPrefix: &prefix}
	have := []dbq.ListProductVariantKeysRow{
		{ID: "v-active", Sku: "NRV-HAT-S-TAN", Size: "S", Colour: "Tan", Status: "active", Position: 0},
		{ID: "v-old", Sku: "NRV-HAT-L-TAN", Size: "L", Colour: "Tan", Status: "archived", Position: 1},
	}
	want := combos([]string{"S", "M", "L"}, []string{"tan"})
	plan, err := planGenerate(withPrefix, have, want, nil)
	if err != nil {
		t.Fatal(err)
	}
	if plan.existing != 1 || len(plan.unarchive) != 1 || plan.unarchive[0] != "v-old" {
		t.Errorf("existing %d, unarchive %v", plan.existing, plan.unarchive)
	}
	if len(plan.add) != 1 || plan.add[0].sku != "NRV-HAT-M-TAN" || plan.nextPosition != 2 || !plan.usesSize || !plan.usesColour {
		t.Errorf("plan = %+v", plan)
	}
	// Running it again with the same values creates nothing.
	var again []dbq.ListProductVariantKeysRow
	again = append(again, have[0], dbq.ListProductVariantKeysRow{ID: "v-m", Sku: "NRV-HAT-M-TAN", Size: "M", Colour: "Tan", Status: "active"},
		dbq.ListProductVariantKeysRow{ID: "v-old", Sku: "NRV-HAT-L-TAN", Size: "L", Colour: "Tan", Status: "active"})
	plan, err = planGenerate(withPrefix, again, want, nil)
	if err != nil || len(plan.add) != 0 || len(plan.unarchive) != 0 || plan.existing != 3 {
		t.Errorf("second run should create nothing: %+v %v", plan, err)
	}
	// A typed SKU wins over the suggestion, keyed ignoring case.
	plan, err = planGenerate(withPrefix, nil, combos([]string{"M"}, []string{"Tan"}), map[string]string{"m|tan": "MY-OWN-SKU"})
	if err != nil || plan.add[0].sku != "MY-OWN-SKU" {
		t.Errorf("typed sku: %+v %v", plan, err)
	}
	// One plain variant for a product without options.
	plan, err = planGenerate(withPrefix, nil, combos(nil, nil), nil)
	if err != nil || len(plan.add) != 1 || plan.add[0].sku != "NRV-HAT" || plan.usesSize || plan.usesColour {
		t.Errorf("plain variant: %+v %v", plan, err)
	}
	if _, err := planGenerate(dbq.CatalogProduct{}, nil, combos([]string{"M"}, nil), nil); err == nil || !strings.Contains(err.Error(), "SKU_PREFIX_REQUIRED") {
		t.Errorf("no prefix and no typed SKU: %v", err)
	}
	sizes := make([]string, 61)
	for i := range sizes {
		sizes[i] = "S" + string(rune('A'+i/26)) + string(rune('a'+i%26))
	}
	if _, err := planGenerate(withPrefix, nil, combos(sizes, nil), nil); err == nil {
		t.Error("61 variants must be refused")
	}
}

func TestCleanOptionValues(t *testing.T) {
	bad := map[string]string{}
	if got := cleanOptionValues("sizes", []string{" S ", "M"}, bad); len(bad) != 0 || len(got) != 2 || got[0] != "S" {
		t.Errorf("good values: %v %v", got, bad)
	}
	for name, in := range map[string][]string{
		"twice, ignoring case": {"M", "m"}, "empty": {"S", " "}, "too long": {strings.Repeat("a", 31)}, "too many": make([]string, 13),
	} {
		bad := map[string]string{}
		if got := cleanOptionValues("sizes", in, bad); got != nil || bad["sizes"] == "" {
			t.Errorf("%s: want a refusal, got %v %v", name, got, bad)
		}
	}
}

func TestApplyPatchSellState(t *testing.T) {
	for _, state := range []string{SellNotify, SellPreorder, SellReady} {
		e := productEdit{Name: "Hat", Slug: "hat", Country: "India", SellState: SellNotify}
		if bad := e.apply(decodePatch(t, `{"version":1,"sell_state":"`+state+`"}`), now); len(bad) != 0 || e.SellState != state {
			t.Errorf("%s: state %q, problems %v", state, e.SellState, bad)
		}
	}
	for _, body := range []string{`{"version":1,"sell_state":"sold"}`, `{"version":1,"sell_state":""}`} {
		e := productEdit{Name: "Hat", Slug: "hat", Country: "India", SellState: SellReady}
		if bad := e.apply(decodePatch(t, body), now); bad["sell_state"] == "" || e.SellState != SellReady {
			t.Errorf("%s must be refused and keep the old state, got %q %v", body, e.SellState, bad)
		}
	}
}

func TestSellStateNames(t *testing.T) {
	for state, want := range map[string]string{SellNotify: "Notify me", SellPreorder: "Pre-order", SellReady: "Ready to ship", "x": ""} {
		if got := sellStateName(state); got != want {
			t.Errorf("%q: %q", state, got)
		}
	}
	if m := productSnapshot(productEdit{SellState: SellPreorder}, nil, nil, "", nil); m["sell_state"] != SellPreorder || m["sell_state_name"] != "Pre-order" {
		t.Errorf("snapshot: %v %v", m["sell_state"], m["sell_state_name"])
	}
}

// Wear it with (U4): the picks arrive as product ids, at most four, each once; null clears them; a change is audited.
func TestApplyPatchPairs(t *testing.T) {
	a, b := "11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222"
	e := productEdit{Pairs: []string{}}
	if bad := e.apply(decodePatch(t, `{"version":1,"pairs":["`+strings.ToUpper(a)+`"," `+b+`"]}`), time.Now()); len(bad) > 0 {
		t.Fatalf("good picks refused: %v", bad)
	}
	if len(e.Pairs) != 2 || e.Pairs[0] != a || e.Pairs[1] != b {
		t.Fatalf("picks kept in order and lower case: %v", e.Pairs)
	}
	_, after := diffEdits(productEdit{Pairs: []string{}}, e)
	if _, ok := after["pairs"]; !ok {
		t.Error("a change of picks must reach the audit row")
	}
	for _, body := range []string{
		`{"version":1,"pairs":["` + a + `","` + a + `"]}`,
		`{"version":1,"pairs":["not-an-id"]}`,
		`{"version":1,"pairs":["` + a + `","` + b + `","33333333-3333-4333-8333-333333333333","44444444-4444-4444-8444-444444444444","55555555-5555-4555-8555-555555555555"]}`,
	} {
		f := productEdit{Pairs: []string{a}}
		if bad := f.apply(decodePatch(t, body), time.Now()); bad["pairs"] == "" || len(f.Pairs) != 1 {
			t.Errorf("%s must be refused and leave the picks: %v %v", body, bad, f.Pairs)
		}
	}
	if bad := e.apply(decodePatch(t, `{"version":1,"pairs":null}`), time.Now()); len(bad) > 0 || e.Pairs == nil || len(e.Pairs) != 0 {
		t.Errorf("null clears to an empty list: %v %v", bad, e.Pairs)
	}
	if p := e.params("x"); p.Pairs == nil {
		t.Error("the saved list is never null, the column refuses null")
	}
}

// Made for (R4): who a piece is for, one of three, never empty; it reaches the saved row, the audit row and the history.
func TestApplyPatchMadeFor(t *testing.T) {
	for madeFor, name := range map[string]string{MadeForMen: "Men", MadeForWomen: "Women", MadeForEveryone: "Everyone"} {
		e := productEdit{Name: "Hat", Slug: "hat", Country: "India", MadeFor: "x"}
		if bad := e.apply(decodePatch(t, `{"version":1,"made_for":"`+madeFor+`"}`), now); len(bad) != 0 || e.MadeFor != madeFor {
			t.Errorf("%s: %q, problems %v", madeFor, e.MadeFor, bad)
		}
		if got := e.params("x").MadeFor; got != madeFor {
			t.Errorf("%s: the row would save %q", madeFor, got)
		}
		if _, after := diffEdits(productEdit{MadeFor: "x"}, e); after["made_for"] != madeFor {
			t.Errorf("%s: a change must reach the audit row, got %v", madeFor, after)
		}
		if m := productSnapshot(e, nil, nil, "", nil); m["made_for"] != madeFor || m["made_for_name"] != name {
			t.Errorf("%s: snapshot %v %v", madeFor, m["made_for"], m["made_for_name"])
		}
	}
	for _, body := range []string{`{"version":1,"made_for":"kids"}`, `{"version":1,"made_for":""}`, `{"version":1,"made_for":null}`} {
		e := productEdit{Name: "Hat", Slug: "hat", Country: "India", MadeFor: MadeForWomen}
		if bad := e.apply(decodePatch(t, body), now); bad["made_for"] == "" || e.MadeFor != MadeForWomen {
			t.Errorf("%s must be refused and keep the old choice, got %q %v", body, e.MadeFor, bad)
		}
	}
	// A working copy holds a changed Made for over the live one, and the merged product shows it.
	live := editFromRow(dbq.CatalogProduct{Name: "Hat", MadeFor: MadeForMen})
	merged := mergeEdit(live, workCopy{"made_for": json.RawMessage(`"women"`)})
	if live.MadeFor != MadeForMen || merged.MadeFor != MadeForWomen {
		t.Errorf("live %q merged %q", live.MadeFor, merged.MadeFor)
	}
	if got := productView(rowWithEdit(dbq.CatalogProduct{MadeFor: MadeForMen}, merged)).MadeFor; got != MadeForWomen {
		t.Errorf("the editor shows %q", got)
	}
	// A version from before Made for has no such key: a restore keeps today's choice instead of clearing it.
	if _, ok := restoreFields(publish.ProductFields, editKeys, map[string]any{"name": "Hat"})["made_for"]; ok {
		t.Error("an old version must not carry an empty Made for into the product")
	}
	if got := restoreFields(publish.ProductFields, editKeys, map[string]any{"made_for": "women"})["made_for"]; string(got) != `"women"` {
		t.Errorf("a restore brings Made for back, got %s", got)
	}
}
