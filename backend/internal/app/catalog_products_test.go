package app_test

import (
	"strings"
	"testing"
)

func (c *catEnv) testSubBrands(t *testing.T) {
	name := c.name("wallets")
	r := c.editor.b.post("/v1/sub-brands", map[string]string{"name": name})
	mustCode(t, "create", c.wrote("create sub brand", "subbrand.created", r), 201, "")
	id := r.str("id")
	if r.str("name") != name || r.str("display_name") != name+" by NORAVÉ" {
		t.Errorf("sub brand: %s", r.body)
	}
	mustCode(t, "same name twice", c.editor.b.post("/v1/sub-brands", map[string]string{"name": strings.ToUpper(name)}), 409, "NAME_TAKEN")
	mustCode(t, "too short", c.editor.b.post("/v1/sub-brands", map[string]string{"name": "x"}), 400, "VALIDATION")
	mustCode(t, "too long", c.editor.b.post("/v1/sub-brands", map[string]string{"name": strings.Repeat("a", 41)}), 400, "VALIDATION")
	r = c.editor.b.patch("/v1/sub-brands/"+id, map[string]string{"name": name + "-b"})
	mustCode(t, "rename", c.wrote("rename sub brand", "subbrand.updated", r), 200, "")

	// A product that uses it blocks the delete.
	p := c.owner.b.post("/v1/products", map[string]any{"name": c.name("wallet one"), "sub_brand_id": id})
	mustCode(t, "create with sub brand", c.wrote("create product", "product.created", p), 201, "")
	if p.str("sub_brand", "display_name") != name+"-b by NORAVÉ" {
		t.Errorf("sub brand on the product: %s", p.body)
	}
	list := c.viewer.b.get("/v1/sub-brands")
	found := false
	for _, it := range list.arr("items") {
		if m := it.(map[string]any); m["id"] == id {
			found = true
			if m["product_count"] != float64(1) {
				t.Errorf("product_count = %v", m["product_count"])
			}
		}
	}
	if !found {
		t.Error("the sub brand is not in the list")
	}
	d := c.editor.b.del("/v1/sub-brands/" + id)
	mustCode(t, "delete while used", d, 409, "IN_USE")
	if !strings.Contains(d.str("error", "message"), "1 products use this sub brand") {
		t.Errorf("message: %s", d.str("error", "message"))
	}
	mustCode(t, "unknown sub brand on a product", c.owner.b.post("/v1/products", map[string]any{"name": c.name("x"), "sub_brand_id": "00000000-0000-7000-8000-000000000000"}), 400, "VALIDATION")
	// Clearing it with null frees the sub brand.
	pv := int(p.num("version"))
	r = c.owner.b.patch("/v1/products/"+p.str("id"), map[string]any{"version": pv, "sub_brand_id": nil})
	mustCode(t, "clear sub brand", c.wrote("edit product", "product.updated", r), 200, "")
	if r.json["sub_brand"] != nil {
		t.Errorf("sub brand should be cleared: %s", r.body)
	}
	mustCode(t, "delete", c.wrote("delete sub brand", "subbrand.deleted", c.editor.b.del("/v1/sub-brands/"+id)), 204, "")
	mustCode(t, "delete again", c.editor.b.del("/v1/sub-brands/"+id), 404, "NOT_FOUND")
}

func (c *catEnv) testProductBasics(t *testing.T) {
	r := c.owner.b.post("/v1/products", map[string]any{"name": c.name("Classic Felt Hat"), "sku_prefix": "test-" + c.e.run + "-hat"})
	mustCode(t, "create", c.wrote("create product", "product.created", r), 201, "")
	id := r.str("id")
	if r.str("status") != "draft" || r.str("slug") != c.name("classic-felt-hat") || r.num("version") != 1 || r.json["can_edit"] != true ||
		r.str("sku_prefix") != "TEST-"+strings.ToUpper(c.e.run)+"-HAT" || r.str("country_of_origin") != "India" {
		t.Fatalf("new product: %s", r.body)
	}
	// The same name again gets -2.
	r2 := c.owner.b.post("/v1/products", map[string]any{"name": c.name("Classic Felt Hat")})
	mustCode(t, "same name", c.wrote("create product", "product.created", r2), 201, "")
	if r2.str("slug") != c.name("classic-felt-hat-2") {
		t.Errorf("second slug = %s", r2.str("slug"))
	}
	mustCode(t, "empty name", c.owner.b.post("/v1/products", map[string]any{"name": " "}), 400, "VALIDATION")
	mustCode(t, "name of 201", c.owner.b.post("/v1/products", map[string]any{"name": strings.Repeat("a", 201)}), 400, "VALIDATION")
	mustCode(t, "unknown field", c.owner.b.post("/v1/products", map[string]any{"name": "a", "price": 1}), 400, "BAD_JSON")

	// Save a full set of fields.
	v := int(r.num("version"))
	body := map[string]any{
		"version": v, "name": c.name("Classic felt hat"), "description": "Line one\nLine two", "seo_title": "Classic felt hat", "seo_description": "A felt hat.",
		"hsn_code": "6506", "gst_rate_percent": 5, "gst_over_rate_percent": 18, "gst_band_limit_paise": 250000,
		"amazon_asin": "https://www.amazon.in/dp/b0abcde123?th=1", "country_of_origin": "India", "maker_kind": "manufacturer",
		"maker_name": "Agra Works", "maker_address": "12 Leather Lane, Agra", "net_quantity_count": 1, "net_quantity_unit": "unit",
		"made_month": "2026-03", "made_kind": "manufacture", "care_name": "NORAVE Care", "care_phone": "+91 98765 43210", "care_email": "care@norave.in",
		"uses_size": true,
	}
	saved := c.owner.b.patch("/v1/products/"+id, body)
	mustCode(t, "save", c.wrote("edit product", "product.updated", saved), 200, "")
	if saved.num("version") != 2 || saved.str("amazon_asin") != "B0ABCDE123" || saved.str("amazon_url") != "https://www.amazon.in/dp/B0ABCDE123" ||
		saved.num("gst_rate_percent") != 5 || saved.num("gst_over_rate_percent") != 18 || saved.num("gst_band_limit_paise") != 250000 ||
		saved.str("made_month") != "2026-03" || saved.str("description") != "Line one\nLine two" || !strings.Contains(string(saved.body), `"uses_size":true`) {
		t.Fatalf("saved product: %s", saved.body)
	}
	// A save that changes nothing keeps the version and the updated time and writes no audit row.
	updatedBefore := saved.str("updated_at")
	again := c.owner.b.patch("/v1/products/"+id, map[string]any{"version": 2, "slug": saved.str("slug")})
	mustCode(t, "no op save", again, 200, "")
	if again.num("version") != 2 || again.str("updated_at") != updatedBefore {
		t.Errorf("a save of nothing changed the product: version %v, updated %s then %s", again.num("version"), updatedBefore, again.str("updated_at"))
	}
	if n := c.auditCount(again.header.Get("X-Request-ID"), "product.updated"); n != 0 {
		t.Errorf("a save of nothing wrote %d audit rows", n)
	}
	stale := c.owner.b.patch("/v1/products/"+id, map[string]any{"version": 1, "name": c.name("other")})
	mustCode(t, "stale", stale, 409, "STALE_VERSION")
	if stale.field("current_version") != "2" || stale.str("error", "message") != "Someone else changed this. Reload to see their changes." {
		t.Errorf("stale body: %s", stale.body)
	}
	mustCode(t, "no version", c.owner.b.patch("/v1/products/"+id, map[string]any{"name": "x"}), 400, "VALIDATION")

	// Every field limit refuses with the field named.
	bad := map[string]any{
		"slug": "Not A Slug", "seo_title": strings.Repeat("a", 71), "seo_description": strings.Repeat("a", 161), "hsn_code": "12345",
		"gst_rate_percent": 7, "amazon_asin": "B0ABCDE1", "care_phone": "98765abcde", "care_email": "care@", "made_month": "2999-01",
		"net_quantity_count": 0, "maker_kind": "wizard", "description": strings.Repeat("a", 5001),
	}
	for field, value := range bad {
		r := c.owner.b.patch("/v1/products/"+id, map[string]any{"version": 2, field: value})
		if r.code != 400 || r.errCode() != "VALIDATION" || r.field(field) == "" {
			t.Errorf("%s=%v: %d %s", field, value, r.code, r.body)
		}
	}
	if r := c.owner.b.patch("/v1/products/"+id, map[string]any{"version": 2, "amazon_asin": "B0ABCDE1"}); r.field("amazon_asin") != "Paste the 10 character ASIN or an amazon.in product link." {
		t.Errorf("asin message: %s", r.body)
	}
	// Only one of the band fields.
	r = c.owner.b.patch("/v1/products/"+id, map[string]any{"version": 2, "gst_over_rate_percent": nil})
	mustCode(t, "band needs both", r, 400, "VALIDATION")
	// Importer needs import.
	r = c.owner.b.patch("/v1/products/"+id, map[string]any{"version": 2, "maker_kind": "importer"})
	mustCode(t, "maker and date", r, 422, "MAKER_DATE_MISMATCH")

	// The slug is taken by another live product.
	r = c.owner.b.patch("/v1/products/"+id, map[string]any{"version": 2, "slug": r2.str("slug")})
	mustCode(t, "slug taken", r, 409, "SLUG_TAKEN")
	if r.field("slug") != "That web address is already used." {
		t.Errorf("slug message: %s", r.body)
	}

	// The prefix locks once variants exist; options in use cannot be turned off.
	c.generate(id, []string{"M"}, []string{"Tan"})
	r = c.owner.b.patch("/v1/products/"+id, map[string]any{"version": 2, "sku_prefix": "OTHER-PFX"})
	mustCode(t, "prefix locked", r, 422, "SKU_PREFIX_LOCKED")
	r = c.owner.b.patch("/v1/products/"+id, map[string]any{"version": 2, "uses_size": false})
	mustCode(t, "option in use", r, 422, "OPTION_IN_USE")
	// Clearing text with an empty string and a number with null works.
	r = c.owner.b.patch("/v1/products/"+id, map[string]any{"version": 2, "care_email": "", "gst_over_rate_percent": nil, "gst_band_limit_paise": nil, "amazon_asin": ""})
	mustCode(t, "clear", c.wrote("edit product", "product.updated", r), 200, "")
	if r.str("care_email") != "" || r.json["gst_over_rate_percent"] != nil || r.json["amazon_url"] != nil {
		t.Errorf("cleared: %s", r.body)
	}
	// Readiness points at sections.
	if len(r.arr("readiness")) == 0 {
		t.Error("an unfinished product has readiness items")
	}
	// The audit row holds only the changed fields.
	var after string
	if err := c.e.mig.QueryRow(ctxBackground(), `SELECT after::text FROM admin.audit_log WHERE entity_id = $1::text AND action = 'product.updated' ORDER BY id DESC LIMIT 1`, id).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(after, "care_email") || strings.Contains(after, "hsn_code") {
		t.Errorf("audit after = %s", after)
	}
	// Nothing is published: the product stays a draft and the views do not show it.
	if n := c.sqlCount(`SELECT count(*) FROM catalog_public.products_v1 WHERE id = $1::uuid`, id); n != 0 {
		t.Errorf("a draft shows in the public view")
	}
	mustCode(t, "unknown id", c.owner.b.get("/v1/products/00000000-0000-7000-8000-000000000000"), 404, "NOT_FOUND")
	mustCode(t, "bad id", c.owner.b.get("/v1/products/nope"), 404, "NOT_FOUND")
}

func (c *catEnv) testSlugHistory(t *testing.T) {
	id := c.newProduct("history hat", "")
	slug := c.product(id).str("slug")
	// A slug of a product that was never published leaves no history.
	r := c.owner.b.patch("/v1/products/"+id, map[string]any{"version": 1, "slug": c.name("history-two")})
	mustCode(t, "rename", c.wrote("edit product", "product.updated", r), 200, "")
	if len(r.arr("slug_history")) != 0 {
		t.Errorf("unpublished product keeps no history: %s", r.body)
	}
	// After it was published once, the old address is kept.
	c.e.exec(`UPDATE catalog.products SET first_published_at = now() WHERE id = $1::uuid`, id)
	r = c.owner.b.patch("/v1/products/"+id, map[string]any{"version": 2, "slug": c.name("history-three")})
	mustCode(t, "rename published", c.wrote("edit product", "product.updated", r), 200, "")
	hist := r.arr("slug_history")
	if len(hist) != 1 || hist[0].(map[string]any)["old_slug"] != c.name("history-two") {
		t.Fatalf("history: %s", r.body)
	}
	// Another product cannot take an old address, live or kept.
	other := c.newProduct("history other", "")
	r = c.owner.b.patch("/v1/products/"+other, map[string]any{"version": 1, "slug": c.name("history-two")})
	mustCode(t, "kept address", r, 409, "SLUG_TAKEN")
	// New products never get a kept address either.
	r = c.owner.b.post("/v1/products", map[string]any{"name": c.name("history two")})
	mustCode(t, "create with kept address", c.wrote("create product", "product.created", r), 201, "")
	if r.str("slug") == c.name("history-two") {
		t.Error("a new product took a kept address")
	}
	// Going back to its own old address frees the history row.
	r = c.owner.b.patch("/v1/products/"+id, map[string]any{"version": 3, "slug": c.name("history-two")})
	mustCode(t, "back to old", c.wrote("edit product", "product.updated", r), 200, "")
	hist = r.arr("slug_history")
	if len(hist) != 1 || hist[0].(map[string]any)["old_slug"] != c.name("history-three") {
		t.Errorf("history after going back: %s", r.body)
	}
	_ = slug
}
