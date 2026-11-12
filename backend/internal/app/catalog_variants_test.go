package app_test

import (
	"strings"
	"sync"
	"testing"
)

func (c *catEnv) testVariants(t *testing.T) {
	prefix := c.skuPrefix("VHAT")
	id := c.newProduct("variant hat", prefix)
	r := c.owner.b.post("/v1/products/"+id+"/variants/generate", map[string]any{"sizes": []string{"S", "M", "L"}, "colours": []string{"Tan", "Black"}})
	mustCode(t, "generate", c.wrote("generate variants", "variant.generated", r), 200, "")
	if len(r.arr("created")) != 6 || r.num("existing") != 0 {
		t.Fatalf("generate: %s", r.body)
	}
	first := r.arr("created")[0].(map[string]any)
	if first["sku"] != prefix+"-S-TAN" || first["size"] != "S" || first["colour"] != "Tan" || first["stock_on_hand"] != float64(0) ||
		first["low_stock_threshold"] != float64(5) || first["price"] != nil || first["stock_state"] != "none" {
		t.Errorf("first variant: %v", first)
	}
	p := r.json["product"].(map[string]any)
	if p["uses_size"] != true || p["uses_colour"] != true || p["version"] != float64(1) {
		t.Errorf("generating must set the options without a version bump: %v %v", p["uses_size"], p["version"])
	}
	opts := p["options"].(map[string]any)
	if len(opts["sizes"].([]any)) != 3 || opts["colours"].([]any)[0] != "Tan" {
		t.Errorf("options: %v", opts)
	}
	// The live price columns stay empty and the variant starts at zero stock.
	if n := c.sqlCount(`SELECT count(*) FROM catalog.variants WHERE product_id = $1::uuid AND price_paise IS NULL AND stock_on_hand = 0`, id); n != 6 {
		t.Errorf("%d of 6 variants have no live price and no stock", n)
	}
	// Calling it again creates nothing.
	r = c.owner.b.post("/v1/products/"+id+"/variants/generate", map[string]any{"sizes": []string{"S", "M", "L"}, "colours": []string{"tan", "BLACK"}})
	mustCode(t, "generate again", c.wrote("generate variants", "variant.generated", r), 200, "")
	if len(r.arr("created")) != 0 || r.num("existing") != 6 {
		t.Errorf("second call: %s", r.body)
	}
	// Double click: two at once give one result.
	two := c.newProduct("variant hat two", c.skuPrefix("TWO"))
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			rr := c.owner.b.post("/v1/products/"+two+"/variants/generate", map[string]any{"sizes": []string{"M", "L"}})
			codes[i] = rr.code
			if rr.code == 200 {
				c.wrote("generate variants", "variant.generated", rr)
			}
		}(i)
	}
	wg.Wait()
	if n := c.sqlCount(`SELECT count(*) FROM catalog.variants WHERE product_id = $1::uuid`, two); n != 2 {
		t.Errorf("a double click made %d variants (codes %v), want 2", n, codes)
	}

	// Refusals.
	mustCode(t, "no prefix", c.owner.b.post("/v1/products/"+c.newProduct("no prefix hat", "")+"/variants/generate", map[string]any{"sizes": []string{"M"}}), 422, "SKU_PREFIX_REQUIRED")
	noPrefix := c.newProduct("typed sku hat", "")
	r = c.owner.b.post("/v1/products/"+noPrefix+"/variants/generate", map[string]any{"sizes": []string{"M"}, "skus": map[string]string{"M|": prefix + "-S-TAN"}})
	mustCode(t, "sku taken by another product", r, 409, "SKU_TAKEN")
	if r.field("sku") != prefix+"-S-TAN" {
		t.Errorf("taken sku field: %s", r.body)
	}
	if n := c.sqlCount(`SELECT count(*) FROM catalog.variants WHERE product_id = $1::uuid`, noPrefix); n != 0 {
		t.Errorf("a taken SKU must create nothing, %d variants exist", n)
	}
	r = c.owner.b.post("/v1/products/"+noPrefix+"/variants/generate", map[string]any{"sizes": []string{"M"}, "skus": map[string]string{"M|": c.skuPrefix("OWN") + "-M"}})
	mustCode(t, "typed sku", c.wrote("generate variants", "variant.generated", r), 200, "")
	if r.arr("created")[0].(map[string]any)["sku"] != c.skuPrefix("OWN")+"-M" {
		t.Errorf("typed sku: %s", r.body)
	}
	mustCode(t, "bad sku", c.owner.b.post("/v1/products/"+noPrefix+"/variants/generate", map[string]any{"sizes": []string{"L"}, "skus": map[string]string{"L|": "bad sku!"}}), 400, "VALIDATION")
	mustCode(t, "size twice", c.owner.b.post("/v1/products/"+id+"/variants/generate", map[string]any{"sizes": []string{"XL", "xl"}}), 400, "VALIDATION")
	mustCode(t, "13 sizes", c.owner.b.post("/v1/products/"+id+"/variants/generate", map[string]any{"sizes": strings.Split("a b c d e f g h i j k l m", " ")}), 400, "VALIDATION")
	mustCode(t, "long value", c.owner.b.post("/v1/products/"+id+"/variants/generate", map[string]any{"colours": []string{strings.Repeat("a", 31)}}), 400, "VALIDATION")

	// Edit a variant.
	ids, skus := c.variantIDs(id)
	v := ids[0]
	r = c.editor.b.patch("/v1/variants/"+v, map[string]any{"low_stock_threshold": 8})
	mustCode(t, "threshold", c.wrote("edit variant", "variant.updated", r), 200, "")
	if r.num("low_stock_threshold") != 8 || r.str("sku") != skus[0] {
		t.Errorf("variant: %s", r.body)
	}
	mustCode(t, "threshold too high", c.editor.b.patch("/v1/variants/"+v, map[string]any{"low_stock_threshold": 10001}), 400, "VALIDATION")
	mustCode(t, "nothing to change", c.editor.b.patch("/v1/variants/"+v, map[string]any{}), 400, "VALIDATION")
	mustCode(t, "sku is not editable", c.editor.b.patch("/v1/variants/"+v, map[string]any{"sku": "NEW"}), 400, "BAD_JSON")
	// Archive, then add the same size again, then restore.
	r = c.editor.b.patch("/v1/variants/"+v, map[string]any{"status": "archived"})
	mustCode(t, "archive", c.wrote("edit variant", "variant.updated", r), 200, "")
	ids2, _ := c.variantIDs(id)
	if len(ids2) != 5 {
		t.Errorf("active variants after archive = %d", len(ids2))
	}
	r = c.owner.b.post("/v1/products/"+id+"/variants/generate", map[string]any{"sizes": []string{"S", "M", "L"}, "colours": []string{"Tan", "Black"}})
	mustCode(t, "generate restores the archived one", c.wrote("generate variants", "variant.generated", r), 200, "")
	if len(r.arr("created")) != 1 || r.arr("created")[0].(map[string]any)["id"] != v || r.arr("created")[0].(map[string]any)["sku"] != skus[0] {
		t.Errorf("an archived combination comes back with its SKU: %s", r.body)
	}
	// Archive again, hold stock in a cart, and archiving another is refused while held.
	mustCode(t, "archive again", c.editor.b.patch("/v1/variants/"+v, map[string]any{"status": "archived"}), 200, "")
	c.e.exec(`INSERT INTO catalog.variants (product_id, sku, size, colour, status) VALUES ($1::uuid, $2::text, 'S', 'Tan', 'active')`, id, prefix+"-S-TAN2")
	mustCode(t, "restore into a taken combination", c.editor.b.patch("/v1/variants/"+v, map[string]any{"status": "active"}), 409, "VARIANT_EXISTS")
	c.holdStock(ids2[1], 1)
	mustCode(t, "archive while held", c.editor.b.patch("/v1/variants/"+ids2[1], map[string]any{"status": "archived"}), 409, "HAS_RESERVATIONS")

	// Order.
	active, _ := c.variantIDs(id)
	rev := make([]string, len(active))
	for i, a := range active {
		rev[len(active)-1-i] = a
	}
	r = c.editor.b.put("/v1/products/"+id+"/variants/order", map[string]any{"ids": rev})
	mustCode(t, "order", c.wrote("variant order", "variant.order_updated", r), 200, "")
	got, _ := c.variantIDs(id)
	if got[0] != rev[0] || got[len(got)-1] != rev[len(rev)-1] {
		t.Errorf("order was not saved: %v", got)
	}
	mustCode(t, "order with a missing id", c.editor.b.put("/v1/products/"+id+"/variants/order", map[string]any{"ids": rev[1:]}), 409, "STALE_ORDER")
	mustCode(t, "order of nothing", c.editor.b.put("/v1/products/"+id+"/variants/order", map[string]any{"ids": []string{}}), 409, "STALE_ORDER")
	// A wallet has no options at all: one plain variant.
	wallet := c.newProduct("variant wallet", c.skuPrefix("WAL"))
	r = c.generate(wallet, nil, nil)
	if len(r.arr("created")) != 1 || r.arr("created")[0].(map[string]any)["sku"] != c.skuPrefix("WAL") {
		t.Errorf("plain variant: %s", r.body)
	}
	// 60 variants at most.
	big := c.newProduct("variant big", c.skuPrefix("BIG"))
	sizes := make([]string, 12)
	cols := make([]string, 6)
	for i := range sizes {
		sizes[i] = "S" + string(rune('a'+i))
	}
	for i := range cols {
		cols[i] = "C" + string(rune('a'+i))
	}
	mustCode(t, "72 variants", c.owner.b.post("/v1/products/"+big+"/variants/generate", map[string]any{"sizes": sizes, "colours": cols}), 400, "VALIDATION")
}
