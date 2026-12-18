package app_test

import (
	"strings"
	"testing"
)

func names(r *resp) []string {
	var out []string
	for _, it := range r.arr("items") {
		out = append(out, it.(map[string]any)["name"].(string))
	}
	return out
}

func (c *catEnv) testList(t *testing.T) {
	tag := c.e.prefix + "list-"
	sb := c.owner.b.post("/v1/sub-brands", map[string]string{"name": c.name("lst")})
	mustCode(t, "sub brand", c.wrote("create sub brand", "subbrand.created", sb), 201, "")
	mk := func(name string) string {
		r := c.owner.b.post("/v1/products", map[string]any{"name": tag + name, "sku_prefix": c.skuPrefix("L" + strings.ToUpper(name[:1])), "sub_brand_id": sb.str("id")})
		mustCode(t, "create "+name, c.wrote("create product", "product.created", r), 201, "")
		return r.str("id")
	}
	apple, banana, cherry := mk("apple"), mk("banana"), mk("cherry")
	mk("none")
	for _, p := range []string{apple, banana, cherry} {
		c.generate(p, []string{"M"}, nil)
	}
	ai, _ := c.variantIDs(apple)
	bi, bskus := c.variantIDs(banana)
	ci, _ := c.variantIDs(cherry)
	c.setPrice(apple, ai, 49900, 59900)
	c.setPrice(banana, bi, 89900, 99900)
	sale := c.owner.b.post("/v1/products/"+banana+"/prices", map[string]any{"variant_ids": bi, "kind": "sale", "price_paise": 79900, "ends_at": rfc(3600e9)})
	mustCode(t, "sale", c.wrote("set price", "price.set", sale), 201, "")
	c.adjust(ai[0], "add", 50, "restock", "Opening stock") // ok
	c.adjust(bi[0], "add", 3, "restock", "Opening stock")  // low (threshold 5)
	_ = ci                                                 // cherry stays at zero: none

	q := "/v1/products?q=" + tag
	all := c.viewer.b.get(q + "&sort=name")
	mustCode(t, "list", all, 200, "")
	if got := names(all); len(got) != 4 || got[0] != tag+"apple" || got[3] != tag+"none" || all.num("total") != 4 || all.num("page") != 1 || all.num("size") != 20 {
		t.Fatalf("sorted by name: %v %s", got, all.body)
	}
	if got := names(c.viewer.b.get(q + "&sort=name_desc")); got[0] != tag+"none" {
		t.Errorf("name_desc: %v", got)
	}
	sum := map[string]map[string]any{}
	for _, it := range all.arr("items") {
		m := it.(map[string]any)
		sum[m["name"].(string)] = m
	}
	a, b, ch, e := sum[tag+"apple"], sum[tag+"banana"], sum[tag+"cherry"], sum[tag+"none"]
	if a["stock_state"] != "ok" || a["available_total"] != float64(50) || a["price_min_paise"] != float64(49900) || a["on_sale"] != false || a["status"] != "draft" || a["image_url"] != nil {
		t.Errorf("apple: %v", a)
	}
	if b["stock_state"] != "low" || b["on_sale"] != true || b["price_min_paise"] != float64(79900) || b["variant_count"] != float64(1) {
		t.Errorf("banana: %v", b)
	}
	if ch["stock_state"] != "none" || ch["price_min_paise"] != nil {
		t.Errorf("cherry: %v", ch)
	}
	if e["stock_state"] != "no_variants" || e["variant_count"] != float64(0) || e["price_max_paise"] != nil || e["sub_brand_name"] != c.name("lst") {
		t.Errorf("no variants: %v", e)
	}
	// Filters.
	for filter, want := range map[string]string{"stock=ok": "apple", "stock=low": "banana", "stock=none": "cherry"} {
		got := names(c.viewer.b.get(q + "&" + filter))
		if len(got) != 1 || got[0] != tag+want {
			t.Errorf("%s: %v", filter, got)
		}
	}
	if got := names(c.viewer.b.get(q + "&stock=all&status=draft&status=all")); len(got) != 4 {
		t.Errorf("stock=all: %v", got)
	}
	if got := names(c.viewer.b.get("/v1/products?sub_brand=" + sb.str("id"))); len(got) != 4 {
		t.Errorf("sub brand filter: %v", got)
	}
	if got := names(c.viewer.b.get("/v1/products?sub_brand=00000000-0000-7000-8000-000000000001")); len(got) != 0 {
		t.Errorf("unknown sub brand: %v", got)
	}
	// Lowest stock first.
	if got := names(c.viewer.b.get(q + "&sort=stock")); got[len(got)-1] != tag+"apple" {
		t.Errorf("stock sort: %v", got)
	}
	// Search by SKU (contains), by slug, case insensitive, with LIKE characters taken literally.
	if got := names(c.viewer.b.get("/v1/products?q=" + strings.ToLower(bskus[0][5:]))); len(got) != 1 || got[0] != tag+"banana" {
		t.Errorf("search by SKU part: %v", got)
	}
	for _, wild := range []string{"%25", "_", "%25%25"} {
		if got := names(c.viewer.b.get("/v1/products?q=" + wild)); len(got) != 0 {
			t.Errorf("q=%s should match nothing, got %v", wild, got)
		}
	}
	// Paging.
	p1 := c.viewer.b.get(q + "&sort=name&size=10&page=1")
	p9 := c.viewer.b.get(q + "&sort=name&size=10&page=9")
	if p1.num("total") != 4 || len(p9.arr("items")) != 0 || p9.num("total") != 4 {
		t.Errorf("paging: %s / %s", p1.body, p9.body)
	}
	// Wrong values.
	for _, bad := range []string{"size=15", "page=0", "stock=lots", "status=sold", "view=all", "sort=price", "sub_brand=x"} {
		r := c.viewer.b.get("/v1/products?" + bad)
		mustCode(t, bad, r, 400, "VALIDATION")
	}
	// Collection filter.
	col := c.owner.b.post("/v1/collections", map[string]string{"name": c.name("list collection")})
	mustCode(t, "collection", c.wrote("create collection", "collection.created", col), 201, "")
	mustCode(t, "add", c.wrote("collection products", "collection.products_updated", c.owner.b.put("/v1/collections/"+col.str("id")+"/products", map[string]any{"product_ids": []string{cherry}})), 200, "")
	if got := names(c.viewer.b.get("/v1/products?collection=" + col.str("id"))); len(got) != 1 || got[0] != tag+"cherry" {
		t.Errorf("collection filter: %v", got)
	}
	// In no category, and the Category column (E3a).
	if got := names(c.viewer.b.get(q + "&sort=name&collection=none")); len(got) != 3 || got[0] != tag+"apple" || got[2] != tag+"none" {
		t.Errorf("collection=none: %v", got)
	}
	for _, it := range c.viewer.b.get(q + "&sort=name").arr("items") {
		m := it.(map[string]any)
		cats, _ := m["categories"].([]any)
		if want := m["name"] == tag+"cherry"; want != (len(cats) == 1 && cats[0] == c.name("list collection")) || (!want && len(cats) != 0) {
			t.Errorf("%s categories: %v", m["name"], m["categories"])
		}
	}
}
