package app_test

import (
	"net/http"
	"sync"
	"testing"
	"time"
)

func rfc(d time.Duration) string { return time.Now().Add(d).UTC().Format(time.RFC3339) }

func (c *catEnv) priceBody(ids []string, kind string, price, mrp int, start, end string) map[string]any {
	b := map[string]any{"variant_ids": ids, "kind": kind, "price_paise": price}
	if mrp > 0 {
		b["mrp_paise"] = mrp
	}
	if start != "" {
		b["starts_at"] = start
	}
	if end != "" {
		b["ends_at"] = end
	}
	return b
}

func (c *catEnv) testPrices(t *testing.T) {
	id := c.newProduct("price hat", c.skuPrefix("PRC"))
	c.generate(id, []string{"M", "L"}, nil)
	ids, skus := c.variantIDs(id)
	post := func(body map[string]any, mods ...func(*http.Request)) *resp {
		return c.owner.b.call("POST", "/v1/products/"+id+"/prices", body, mods...)
	}

	// Editors and viewers cannot set prices.
	mustCode(t, "editor", c.editor.b.post("/v1/products/"+id+"/prices", c.priceBody(ids, "regular", 149900, 179900, "", "")), 403, "FORBIDDEN")

	// A retry with the same key writes one row.
	key := "0192e5c3-1111-7000-8000-" + c.e.run + "0001"
	r := post(c.priceBody(ids, "regular", 149900, 179900, "", ""), idem(key))
	mustCode(t, "first price", c.wrote("set price", "price.set", r), 201, "")
	if len(r.arr("created")) != 2 {
		t.Fatalf("created: %s", r.body)
	}
	again := post(c.priceBody(ids, "regular", 149900, 179900, "", ""), idem(key))
	mustCode(t, "replay", again, 201, "")
	if len(again.arr("created")) != 2 || again.arr("created")[0].(map[string]any)["id"] != r.arr("created")[0].(map[string]any)["id"] {
		t.Errorf("a replay returns the first result: %s", again.body)
	}
	if n := c.sqlCount(`SELECT count(*) FROM catalog.variant_prices WHERE variant_id = ANY($1::uuid[])`, ids); n != 2 {
		t.Errorf("%d price rows after a replay, want 2", n)
	}
	// The first regular price also filled the live columns, once.
	if n := c.sqlCount(`SELECT count(*) FROM catalog.variants WHERE id = ANY($1::uuid[]) AND price_paise = 149900 AND mrp_paise = 179900`, ids); n != 2 {
		t.Errorf("live price columns set on %d of 2", n)
	}
	p := c.product(id)
	v0 := p.arr("variants")[0].(map[string]any)
	price := v0["price"].(map[string]any)
	if price["price_paise"] != float64(149900) || price["mrp_paise"] != float64(179900) || price["kind"] != "regular" || v0["next_change"] != nil {
		t.Errorf("effective price: %v", v0)
	}
	if codes := p.arr("readiness"); len(codes) == 0 {
		t.Error("readiness expected")
	}

	// Rules.
	cases := []struct {
		label string
		body  map[string]any
		code  string
	}{
		{"price above MRP", c.priceBody(ids, "regular", 179901, 179900, "", ""), "PRICE_ABOVE_MRP"},
		{"past start", c.priceBody(ids, "regular", 139900, 179900, rfc(-2*time.Minute), ""), "PRICE_IN_PAST"},
		{"too high", c.priceBody(ids, "regular", 100000001, 100000001, "", ""), "PRICE_TOO_HIGH"},
		{"sale at the regular price", c.priceBody(ids, "sale", 149900, 0, "", rfc(time.Hour)), "SALE_NOT_BELOW_PRICE"},
		{"sale above the regular price", c.priceBody(ids, "sale", 159900, 0, "", rfc(time.Hour)), "SALE_NOT_BELOW_PRICE"},
		{"sale ending in the past", c.priceBody(ids, "sale", 99900, 0, rfc(-30*time.Second), rfc(-10*time.Second)), "PRICE_IN_PAST"},
	}
	for _, tc := range cases {
		mustCode(t, tc.label, post(tc.body), 422, tc.code)
	}
	mustCode(t, "three decimals are not paise", post(map[string]any{"variant_ids": ids, "kind": "regular", "price_paise": 1499.5, "mrp_paise": 179900}), 400, "BAD_JSON")
	mustCode(t, "no variants", post(c.priceBody([]string{}, "regular", 1, 1, "", "")), 400, "VALIDATION")
	mustCode(t, "sale without an end", post(c.priceBody(ids, "sale", 99900, 0, "", "")), 400, "VALIDATION")
	mustCode(t, "foreign variant", post(c.priceBody([]string{"00000000-0000-7000-8000-000000000001"}, "regular", 1, 1, "", "")), 400, "VALIDATION")
	other := c.newProduct("price other", c.skuPrefix("OTH"))
	c.generate(other, []string{"M"}, nil)
	oids, _ := c.variantIDs(other)
	mustCode(t, "variant of another product", post(c.priceBody(oids, "regular", 1000, 2000, "", "")), 400, "VALIDATION")
	mustCode(t, "sale before any price", c.owner.b.post("/v1/products/"+other+"/prices", c.priceBody(oids, "sale", 100, 0, "", rfc(time.Hour))), 422, "NO_REGULAR_PRICE")

	// A sale, then another over it, then ending it.
	sale := post(c.priceBody(ids, "sale", 99900, 0, "", rfc(2*time.Hour)))
	mustCode(t, "sale", c.wrote("set price", "price.set", sale), 201, "")
	if sale.arr("created")[0].(map[string]any)["mrp_paise"] != float64(179900) {
		t.Errorf("a sale takes the regular MRP: %s", sale.body)
	}
	mustCode(t, "overlapping sale", post(c.priceBody(ids, "sale", 89900, 0, "", rfc(3*time.Hour))), 422, "SALE_OVERLAP")
	mustCode(t, "regular at the sale price", post(c.priceBody(ids, "regular", 99900, 179900, "", "")), 422, "SALE_NOT_BELOW_PRICE")
	v0 = c.product(id).arr("variants")[0].(map[string]any)
	if v0["price"].(map[string]any)["kind"] != "sale" || v0["price"].(map[string]any)["price_paise"] != float64(99900) {
		t.Errorf("the sale is in force: %v", v0["price"])
	}
	saleID := sale.arr("created")[0].(map[string]any)["id"].(string)
	r = c.owner.b.post("/v1/prices/"+saleID+"/end", nil)
	mustCode(t, "end sale", c.wrote("end sale", "price.sale_ended", r), 200, "")
	mustCode(t, "end it twice", c.owner.b.post("/v1/prices/"+saleID+"/end", nil), 422, "NOT_A_CURRENT_SALE")
	if v := c.product(id).arr("variants")[0].(map[string]any); v["price"].(map[string]any)["kind"] != "regular" {
		t.Errorf("after the sale ends: %v", v["price"])
	}

	// A scheduled change, an overlapping one, then cancel it and the earlier price is open again.
	sched := post(c.priceBody(ids[:1], "regular", 139900, 179900, rfc(48*time.Hour), ""))
	mustCode(t, "scheduled", c.wrote("set price", "price.set", sched), 201, "")
	schedID := sched.arr("created")[0].(map[string]any)["id"].(string)
	v0 = c.product(id).arr("variants")[0].(map[string]any)
	if nc, _ := v0["next_change"].(map[string]any); nc == nil || nc["price_paise"] != float64(139900) {
		t.Errorf("next change: %v", v0["next_change"])
	}
	mustCode(t, "overlap", post(c.priceBody(ids[:1], "regular", 129900, 179900, rfc(24*time.Hour), "")), 422, "PRICE_OVERLAP")
	if n := c.sqlCount(`SELECT count(*) FROM catalog.variant_prices WHERE variant_id = $1::uuid AND kind = 'regular' AND ends_at IS NOT NULL AND cancelled_at IS NULL`, ids[0]); n != 1 {
		t.Errorf("the open price was closed by the schedule, %d closed rows", n)
	}
	mustCode(t, "cancel", c.wrote("cancel price", "price.cancelled", c.owner.b.del("/v1/prices/"+schedID)), 204, "")
	if n := c.sqlCount(`SELECT count(*) FROM catalog.variant_prices WHERE variant_id = $1::uuid AND kind = 'regular' AND ends_at IS NULL AND cancelled_at IS NULL`, ids[0]); n != 1 {
		t.Errorf("cancelling must reopen the earlier price, %d open rows", n)
	}
	mustCode(t, "cancel twice", c.owner.b.del("/v1/prices/"+schedID), 404, "NOT_FOUND")
	var firstID string
	if err := c.e.mig.QueryRow(ctxBackground(), `SELECT id::text FROM catalog.variant_prices WHERE variant_id = $1::uuid AND kind = 'regular' ORDER BY starts_at LIMIT 1`, ids[0]).Scan(&firstID); err != nil {
		t.Fatal(err)
	}
	mustCode(t, "cancel a started price", c.owner.b.del("/v1/prices/"+firstID), 422, "PRICE_ALREADY_STARTED")
	if len(skus) != 2 {
		t.Errorf("skus %v", skus)
	}

	// History.
	h := c.viewer.b.get("/v1/variants/" + ids[0] + "/prices?size=10")
	mustCode(t, "history", h, 200, "")
	statuses := map[string]bool{}
	for _, it := range h.arr("items") {
		statuses[it.(map[string]any)["status"].(string)] = true
	}
	for _, s := range []string{"current", "ended", "cancelled"} {
		if !statuses[s] {
			t.Errorf("history lacks a %s row: %s", s, h.body)
		}
	}
	if h.num("total") != 3 || h.arr("items")[0].(map[string]any)["created_by_name"] != c.owner.name {
		t.Errorf("history: %s", h.body)
	}
	mustCode(t, "page size", c.viewer.b.get("/v1/variants/"+ids[0]+"/prices?size=7"), 400, "VALIDATION")
	// A second regular price leaves the live columns alone.
	c.setPrice(id, ids[:1], 129900, 179900)
	if n := c.sqlCount(`SELECT count(*) FROM catalog.variants WHERE id = $1::uuid AND price_paise = 149900`, ids[0]); n != 1 {
		t.Error("S5a must not rewrite the live price after the first one")
	}
}

func (c *catEnv) testParallelPrices(t *testing.T) {
	id := c.newProduct("parallel hat", c.skuPrefix("PAR"))
	c.generate(id, []string{"M"}, nil)
	ids, _ := c.variantIDs(id)
	c.setPrice(id, ids, 149900, 179900)
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r := c.owner.b.post("/v1/products/"+id+"/prices", c.priceBody(ids, "regular", 100000+i*100, 179900, "", ""))
			if r.code != 201 && r.code != 422 {
				t.Errorf("parallel write: %d %s", r.code, r.body)
			}
		}(i)
	}
	wg.Wait()
	if n := c.sqlCount(`SELECT count(*) FROM catalog.variant_prices WHERE variant_id = $1::uuid AND kind = 'regular' AND ends_at IS NULL AND cancelled_at IS NULL`, ids[0]); n != 1 {
		t.Errorf("%d regular rows are open, want exactly 1", n)
	}
	if n := c.sqlCount(`SELECT count(*) FROM catalog.variant_prices a JOIN catalog.variant_prices b ON a.variant_id = b.variant_id AND a.id < b.id
		AND a.kind = 'regular' AND b.kind = 'regular' AND a.cancelled_at IS NULL AND b.cancelled_at IS NULL
		AND tstzrange(a.starts_at, a.ends_at) && tstzrange(b.starts_at, b.ends_at) WHERE a.variant_id = $1::uuid`, ids[0]); n != 0 {
		t.Errorf("%d pairs of regular rows overlap", n)
	}
}
