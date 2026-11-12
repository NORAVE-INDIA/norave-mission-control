package app_test

import (
	"net/http"
	"testing"
)

func (c *catEnv) testStock(t *testing.T) {
	id := c.newProduct("stock hat", c.skuPrefix("STK"))
	c.generate(id, []string{"M"}, nil)
	ids, _ := c.variantIDs(id)
	v := ids[0]
	adjust := func(b *browser, body map[string]any, mods ...func(*http.Request)) *resp {
		return b.call("POST", "/v1/variants/"+v+"/stock/adjust", body, mods...)
	}
	// Who may adjust.
	for name, p := range map[string]*person{"editor": c.editor, "finance": c.finance, "viewer": c.viewer} {
		mustCode(t, name, adjust(p.b, map[string]any{"mode": "add", "quantity": 1, "reason": "restock"}), 403, "FORBIDDEN")
	}
	// Opening stock by operations, with a retry key.
	key := "0192e5c3-2222-7000-8000-" + c.e.run + "0001"
	open := map[string]any{"mode": "add", "quantity": 20, "reason": "restock", "note": "Opening stock"}
	r := adjust(c.ops.b, open, idem(key))
	mustCode(t, "opening stock", c.wrote("adjust stock", "stock.adjusted", r), 200, "")
	if r.num("stock_on_hand") != 20 || r.num("delta") != 20 || r.num("available") != 20 || r.str("stock_state") != "ok" || r.num("reserved") != 0 {
		t.Fatalf("result: %s", r.body)
	}
	again := adjust(c.ops.b, open, idem(key))
	mustCode(t, "retry", again, 200, "")
	if again.num("stock_on_hand") != 20 {
		t.Errorf("a retry must not add again: %s", again.body)
	}
	if n := c.sqlCount(`SELECT count(*) FROM catalog.stock_movements WHERE variant_id = $1::uuid`, v); n != 1 {
		t.Errorf("%d movements after a retry, want 1", n)
	}
	// Low and none states follow the threshold.
	mustCode(t, "threshold", c.owner.b.patch("/v1/variants/"+v, map[string]any{"low_stock_threshold": 5}), 200, "")
	r = adjust(c.owner.b, map[string]any{"mode": "set", "quantity": 3, "reason": "adjustment", "note": "Counted the shelf"})
	mustCode(t, "set 3", c.wrote("adjust stock", "stock.adjusted", r), 200, "")
	if r.num("delta") != -17 || r.str("stock_state") != "low" {
		t.Errorf("low: %s", r.body)
	}
	// Two units in carts: 1 available, and a set to 1 is refused with the carts message.
	c.holdStock(v, 2)
	if p := c.product(id).arr("variants")[0].(map[string]any); p["available"] != float64(1) || p["reserved"] != float64(2) || p["stock_state"] != "low" {
		t.Errorf("held stock: %v", p)
	}
	r = adjust(c.owner.b, map[string]any{"mode": "set", "quantity": 1, "reason": "adjustment", "note": "Count"})
	mustCode(t, "set below held", r, 422, "BELOW_RESERVED")
	if r.str("error", "message") != "2 units are in customers' carts right now. Wait for them or set a higher number." {
		t.Errorf("message: %s", r.body)
	}
	mustCode(t, "same number", adjust(c.owner.b, map[string]any{"mode": "set", "quantity": 3, "reason": "adjustment", "note": "Same"}), 422, "NO_CHANGE")
	mustCode(t, "remove too many", adjust(c.owner.b, map[string]any{"mode": "remove", "quantity": 4, "reason": "adjustment", "note": "Too many"}), 422, "STOCK_BELOW_ZERO")
	// Validation.
	mustCode(t, "remove without a note", adjust(c.owner.b, map[string]any{"mode": "remove", "quantity": 1, "reason": "adjustment"}), 400, "VALIDATION")
	mustCode(t, "restock cannot remove", adjust(c.owner.b, map[string]any{"mode": "remove", "quantity": 1, "reason": "restock", "note": "Hm"}), 400, "VALIDATION")
	mustCode(t, "sale is not a reason", adjust(c.owner.b, map[string]any{"mode": "add", "quantity": 1, "reason": "sale"}), 400, "VALIDATION")
	mustCode(t, "bad key", adjust(c.owner.b, open, idem("nope")), 400, "VALIDATION")
	mustCode(t, "unknown variant", c.owner.b.post("/v1/variants/00000000-0000-7000-8000-000000000001/stock/adjust", open), 404, "NOT_FOUND")

	// The log.
	log := c.viewer.b.get("/v1/variants/" + v + "/stock-movements")
	mustCode(t, "log", log, 200, "")
	items := log.arr("items")
	if len(items) != 2 || log.num("total") != 2 || log.num("stock_on_hand") != 3 || log.num("reserved") != 2 || log.num("available") != 1 {
		t.Fatalf("log: %s", log.body)
	}
	first := items[0].(map[string]any)
	if first["reason"] != "adjustment" || first["actor"] != c.owner.name || first["note"] != "Counted the shelf" || first["delta"] != float64(-17) {
		t.Errorf("first line: %v", first)
	}
	// Nothing in the log yet for a fresh variant.
	c.generate(id, []string{"M", "L"}, nil)
	ids2, _ := c.variantIDs(id)
	empty := c.viewer.b.get("/v1/variants/" + ids2[len(ids2)-1] + "/stock-movements")
	if len(empty.arr("items")) != 0 || empty.num("total") != 0 {
		t.Errorf("empty log: %s", empty.body)
	}
	// Stock works on an archived variant and on a product that is no longer a draft, but not on a deleted one.
	mustCode(t, "archive the other", c.owner.b.patch("/v1/variants/"+ids2[len(ids2)-1], map[string]any{"status": "archived"}), 200, "")
	r = c.owner.b.post("/v1/variants/"+ids2[len(ids2)-1]+"/stock/adjust", map[string]any{"mode": "add", "quantity": 2, "reason": "restock"})
	mustCode(t, "archived variant", c.wrote("adjust stock", "stock.adjusted", r), 200, "")
	c.setStatus(id, "archived")
	mustCode(t, "non draft product", c.wrote("adjust stock", "stock.adjusted", adjust(c.owner.b, map[string]any{"mode": "add", "quantity": 1, "reason": "restock"})), 200, "")
	c.e.exec(`UPDATE catalog.products SET deleted_at = now() WHERE id = $1::uuid`, id)
	mustCode(t, "deleted product", adjust(c.owner.b, map[string]any{"mode": "add", "quantity": 1, "reason": "restock"}), 404, "NOT_FOUND")
}

// testNotDraft: every write on something that is not a draft is refused until S5b relaxes it.
func (c *catEnv) testNotDraft(t *testing.T) {
	id := c.newProduct("frozen hat", c.skuPrefix("FRZ"))
	c.generate(id, []string{"M"}, nil)
	ids, _ := c.variantIDs(id)
	c.setPrice(id, ids, 149900, 179900)
	img := c.image(10, "A frozen hat")
	mustCode(t, "images", c.editor.b.put("/v1/products/"+id+"/images", map[string]any{"asset_ids": []string{img}}), 200, "")
	prices := c.owner.b.get("/v1/variants/" + ids[0] + "/prices")
	priceID := prices.arr("items")[0].(map[string]any)["id"].(string)
	c.setStatus(id, "archived")
	p := c.product(id)
	if p.json["can_edit"] != false {
		t.Errorf("can_edit = %v", p.json["can_edit"])
	}
	calls := []struct {
		label, method, path string
		body                any
	}{
		{"edit", "PATCH", "/v1/products/" + id, map[string]any{"version": 1, "name": c.name("frozen")}},
		{"images", "PUT", "/v1/products/" + id + "/images", map[string]any{"asset_ids": []string{}}},
		{"delete", "DELETE", "/v1/products/" + id, nil},
		{"generate", "POST", "/v1/products/" + id + "/variants/generate", map[string]any{"sizes": []string{"L"}}},
		{"edit variant", "PATCH", "/v1/variants/" + ids[0], map[string]any{"low_stock_threshold": 3}},
		{"variant order", "PUT", "/v1/products/" + id + "/variants/order", map[string]any{"ids": ids}},
		{"set price", "POST", "/v1/products/" + id + "/prices", map[string]any{"variant_ids": ids, "kind": "regular", "price_paise": 1000, "mrp_paise": 2000}},
		{"cancel price", "DELETE", "/v1/prices/" + priceID, nil},
		{"end sale", "POST", "/v1/prices/" + priceID + "/end", nil},
	}
	for _, cl := range calls {
		mustCode(t, cl.label, c.owner.b.call(cl.method, cl.path, cl.body), 409, "NOT_DRAFT")
	}
	// Reading still works.
	mustCode(t, "read", c.viewer.b.get("/v1/products/"+id), 200, "")
	// A collection that is not a draft is frozen too.
	col := c.owner.b.post("/v1/collections", map[string]string{"name": c.name("frozen collection")})
	mustCode(t, "create collection", c.wrote("create collection", "collection.created", col), 201, "")
	c.e.exec(`UPDATE catalog.collections SET status = 'active' WHERE id = $1::uuid`, col.str("id"))
	mustCode(t, "edit collection", c.owner.b.patch("/v1/collections/"+col.str("id"), map[string]any{"version": 1, "name": c.name("x")}), 409, "NOT_DRAFT")
	mustCode(t, "delete collection", c.owner.b.del("/v1/collections/"+col.str("id")), 409, "NOT_DRAFT")
	mustCode(t, "collection products", c.owner.b.put("/v1/collections/"+col.str("id")+"/products", map[string]any{"product_ids": []string{}}), 409, "NOT_DRAFT")
}
