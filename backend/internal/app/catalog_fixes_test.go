package app_test

import (
	"net/url"
	"strings"
	"testing"
)

// testReviewFixes covers the review fixes that need the real database and router.
func (c *catEnv) testReviewFixes(t *testing.T) {
	t.Run("list_price_range_with_some_variants_priced", func(t *testing.T) { c.testPartialPriceRange(t) })
	t.Run("images_compared_without_case", func(t *testing.T) { c.testImageCase(t) })
	t.Run("stock_cap", func(t *testing.T) { c.testStockCap(t) })
	t.Run("sale_mrp_per_variant", func(t *testing.T) { c.testSaleMRPPerVariant(t) })
	t.Run("sale_below_later_regular", func(t *testing.T) { c.testSaleAndLaterRegular(t) })
	t.Run("cancel_keeps_the_next_scheduled_row", func(t *testing.T) { c.testCancelWithLaterRow(t) })
	t.Run("deleted_sub_brand_is_not_reattached", func(t *testing.T) { c.testDeletedSubBrand(t) })
	t.Run("collection_trash_pages_and_restore_cap", func(t *testing.T) { c.testCollectionTrash(t) })
	t.Run("audit_rows_carry_a_name", func(t *testing.T) { c.testAuditNames(t) })
}

func (c *catEnv) testPartialPriceRange(t *testing.T) {
	id := c.newProduct("partial hat", c.skuPrefix("PART"))
	c.generate(id, []string{"S", "M"}, nil)
	ids, _ := c.variantIDs(id)
	find := func() map[string]any {
		r := c.viewer.b.get("/v1/products?q=" + url.QueryEscape(c.name("partial hat")))
		items := r.arr("items")
		if len(items) != 1 {
			t.Fatalf("list: %s", r.body)
		}
		return items[0].(map[string]any)
	}
	if it := find(); it["price_min_paise"] != nil || it["price_max_paise"] != nil {
		t.Errorf("no prices at all must show no price: %v", it)
	}
	c.setPrice(id, ids[:1], 49900, 59900)
	if it := find(); it["price_min_paise"] != float64(49900) || it["price_max_paise"] != float64(49900) {
		t.Errorf("one priced variant: %v", it)
	}
}

func (c *catEnv) testImageCase(t *testing.T) {
	id := c.newProduct("case hat", "")
	img := c.image(70, "Case picture")
	r := c.editor.b.put("/v1/products/"+id+"/images", map[string]any{"asset_ids": []string{img, strings.ToUpper(img)}})
	mustCode(t, "same image in two cases", r, 400, "VALIDATION")
	r = c.editor.b.put("/v1/products/"+id+"/images", map[string]any{"asset_ids": []string{strings.ToUpper(img)}})
	mustCode(t, "upper case id", c.wrote("set images", "product.images_updated", r), 200, "")
}

func (c *catEnv) testStockCap(t *testing.T) {
	id := c.newProduct("cap hat", c.skuPrefix("CAP"))
	c.generate(id, []string{"M"}, nil)
	ids, _ := c.variantIDs(id)
	r := c.adjust(ids[0], "add", 100000, "restock", "Full shelf")
	mustCode(t, "up to the cap", c.wrote("adjust stock", "stock.adjusted", r), 200, "")
	r = c.adjust(ids[0], "add", 1, "restock", "One too many")
	mustCode(t, "above the cap", r, 422, "STOCK_TOO_HIGH")
	if r.str("error", "message") != "Stock can be at most 1,00,000 for one size." {
		t.Errorf("message: %s", r.body)
	}
	if n := c.sqlCount(`SELECT stock_on_hand FROM catalog.variants WHERE id = $1::uuid`, ids[0]); n != 100000 {
		t.Errorf("stock changed to %d", n)
	}
}

func (c *catEnv) testSaleMRPPerVariant(t *testing.T) {
	id := c.newProduct("mrp hat", c.skuPrefix("MRP"))
	c.generate(id, []string{"S", "M"}, nil)
	ids, skus := c.variantIDs(id)
	c.setPrice(id, ids[:1], 40000, 50000)
	c.setPrice(id, ids[1:], 60000, 70000)
	sale := c.owner.b.post("/v1/products/"+id+"/prices", map[string]any{"variant_ids": ids, "kind": "sale", "price_paise": 30000, "ends_at": rfc(3600e9)})
	mustCode(t, "sale", c.wrote("set price", "price.set", sale), 201, "")
	var mrps, names string
	err := c.e.mig.QueryRow(ctxBackground(), `SELECT after->'mrps'::text, after->>'name' FROM admin.audit_log WHERE request_id = $1::text AND action = 'price.set'`,
		sale.header.Get("X-Request-ID")).Scan(&mrps, &names)
	if err != nil || mrps != "[50000, 70000]" || names != c.name("mrp hat") {
		t.Errorf("sale audit mrps %q name %q (%v), skus %v", mrps, names, err, skus)
	}
}

// A sale is checked against every regular price that runs during it, and a new regular price against every sale.
func (c *catEnv) testSaleAndLaterRegular(t *testing.T) {
	id := c.newProduct("later hat", c.skuPrefix("LATE"))
	c.generate(id, []string{"M"}, nil)
	ids, _ := c.variantIDs(id)
	c.setPrice(id, ids, 50000, 60000)
	later := c.owner.b.post("/v1/products/"+id+"/prices", map[string]any{"variant_ids": ids, "kind": "regular", "price_paise": 20000, "mrp_paise": 60000, "starts_at": rfc(2 * 3600e9)})
	mustCode(t, "scheduled regular", c.wrote("set price", "price.set", later), 201, "")
	// 30000 is below today's 50000 but not below the 20000 that starts in two hours and runs under the sale.
	r := c.owner.b.post("/v1/products/"+id+"/prices", map[string]any{"variant_ids": ids, "kind": "sale", "price_paise": 30000, "ends_at": rfc(3 * 3600e9)})
	mustCode(t, "sale above a later regular", r, 422, "SALE_NOT_BELOW_PRICE")
	ok := c.owner.b.post("/v1/products/"+id+"/prices", map[string]any{"variant_ids": ids, "kind": "sale", "price_paise": 10000, "ends_at": rfc(3 * 3600e9)})
	mustCode(t, "sale below both", c.wrote("set price", "price.set", ok), 201, "")
}

// Cancelling a scheduled change re-opens the earlier price only up to the next scheduled one.
func (c *catEnv) testCancelWithLaterRow(t *testing.T) {
	id := c.newProduct("cancel hat", c.skuPrefix("CAN"))
	c.generate(id, []string{"M"}, nil)
	ids, _ := c.variantIDs(id)
	c.setPrice(id, ids, 50000, 60000)
	a := c.owner.b.post("/v1/products/"+id+"/prices", map[string]any{"variant_ids": ids, "kind": "regular", "price_paise": 45000, "mrp_paise": 60000, "starts_at": rfc(2 * 3600e9)})
	mustCode(t, "first scheduled", c.wrote("set price", "price.set", a), 201, "")
	b := c.owner.b.post("/v1/products/"+id+"/prices", map[string]any{"variant_ids": ids, "kind": "regular", "price_paise": 40000, "mrp_paise": 60000, "starts_at": rfc(4 * 3600e9)})
	mustCode(t, "second scheduled", c.wrote("set price", "price.set", b), 201, "")
	// The middle row cannot be cancelled and leave the first open ended: it must end where the last one starts.
	mid := a.arr("created")[0].(map[string]any)["id"].(string)
	mustCode(t, "cancel the middle", c.wrote("cancel price", "price.cancelled", c.owner.b.del("/v1/prices/"+mid)), 204, "")
	if n := c.sqlCount(`SELECT count(*) FROM catalog.variant_prices WHERE variant_id = $1::uuid AND kind = 'regular' AND cancelled_at IS NULL AND ends_at IS NULL`, ids[0]); n != 1 {
		t.Errorf("%d open ended regular rows after the cancel, want 1", n)
	}
}

func (c *catEnv) testDeletedSubBrand(t *testing.T) {
	sb := c.owner.b.post("/v1/sub-brands", map[string]string{"name": c.name("gone")})
	mustCode(t, "sub brand", c.wrote("create sub brand", "subbrand.created", sb), 201, "")
	p := c.owner.b.post("/v1/products", map[string]any{"name": c.name("brand hat"), "sub_brand_id": sb.str("id")})
	mustCode(t, "create", c.wrote("create product", "product.created", p), 201, "")
	id := p.str("id")
	mustCode(t, "delete product", c.owner.b.del("/v1/products/"+id), 204, "")
	// The trashed product no longer counts as using the sub brand, or it does and the delete is refused: either way it must not come back attached.
	c.e.exec(`UPDATE catalog.sub_brands SET deleted_at = now() WHERE id = $1::uuid`, sb.str("id"))
	r := c.owner.b.post("/v1/products/"+id+"/restore", nil)
	mustCode(t, "restore", c.wrote("restore product", "product.restored", r), 200, "")
	if r.json["sub_brand"] != nil {
		t.Errorf("a restored product points at a deleted sub brand: %s", r.body)
	}
}

func (c *catEnv) testCollectionTrash(t *testing.T) {
	var ids []string
	for _, n := range []string{"trash one", "trash two", "trash three"} {
		r := c.owner.b.post("/v1/collections", map[string]string{"name": c.name(n)})
		mustCode(t, "create "+n, c.wrote("create collection", "collection.created", r), 201, "")
		ids = append(ids, r.str("id"))
		mustCode(t, "delete "+n, c.wrote("delete collection", "collection.deleted", c.owner.b.del("/v1/collections/"+r.str("id"))), 204, "")
	}
	r := c.viewer.b.get("/v1/collections?view=trash&size=10&q=" + c.e.prefix + "trash")
	if r.num("total") != 3 || r.num("size") != 10 || len(r.arr("items")) != 3 {
		t.Errorf("trash page: %s", r.body)
	}
	// Restore refuses when 200 live collections exist. Fill the rest with rows made through the migrator.
	live := c.sqlCount(`SELECT count(*) FROM catalog.collections WHERE deleted_at IS NULL`)
	c.e.exec(`INSERT INTO catalog.collections (name, slug, position)
		SELECT $1::text || 'fill ' || g, $1::text || 'fill-' || g, 1000000 + g FROM generate_series(1, $2::int) g`, c.e.prefix, 200-live)
	mustCode(t, "restore at the cap", c.owner.b.post("/v1/collections/"+ids[0]+"/restore", nil), 422, "TOO_MANY_COLLECTIONS")
}

// Every catalog audit row names what it is about, because the audit sentence reads "name".
func (c *catEnv) testAuditNames(t *testing.T) {
	n := c.sqlCount(`SELECT count(*) FROM admin.audit_log
		WHERE entity IN ('product','variant','price','collection','sub_brand') AND actor_label <> ''
		  AND request_id = ANY($1::text[]) AND COALESCE(after->>'name', before->>'name', '') = ''`, c.requestIDs())
	if n != 0 {
		t.Errorf("%d catalog audit rows have no name", n)
	}
}

func (c *catEnv) requestIDs() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	ids := make([]string, 0, len(c.writes))
	for _, w := range c.writes {
		ids = append(ids, w.requestID)
	}
	return ids
}
