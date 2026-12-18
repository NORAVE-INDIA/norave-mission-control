package app_test

import (
	"testing"
)

// testNoCategoryNews: a live product no published category holds says so in its Readiness and is news for the people
// who can put it in one (E3c); a published category holding it ends both. Nothing is published to the store: the
// states are set through the migrator.
func (c *catEnv) testNoCategoryNews(t *testing.T) {
	id := c.newProduct("homeless", c.skuPrefix("HML"))
	c.generate(id, []string{"M"}, nil)
	vs, _ := c.variantIDs(id)
	c.setPrice(id, vs, 149900, 179900) // a live product needs a priced size
	notes := func() map[string]bool {
		out := map[string]bool{}
		for _, it := range c.product(id).arr("readiness") {
			m := it.(map[string]any)
			out[m["code"].(string)] = m["level"] == "warning"
		}
		return out
	}
	if !notes()["NO_CATEGORY"] {
		t.Errorf("a product in no category should carry the NO_CATEGORY warning")
	}
	has := func(who *person) bool {
		r := who.b.get("/v1/news")
		mustCode(t, "news", r, 200, "")
		for _, it := range r.arr("items") {
			m := it.(map[string]any)
			if m["kind"] == "live_no_category" && m["row"] == id {
				return true
			}
		}
		return false
	}
	if has(c.owner) {
		t.Errorf("a draft is not news")
	}
	c.setStatus(id, "active")
	defer c.setStatus(id, "draft")
	if !has(c.owner) || !has(c.editor) {
		t.Errorf("a live product in no category is news for owners and editors")
	}
	if has(c.viewer) || has(c.ops) {
		t.Errorf("viewers and operations cannot change categories, so it is not their news")
	}

	// A draft category holding it is not on the store, so it is still news; once that category is live it is not.
	col := c.owner.b.post("/v1/collections", map[string]string{"name": c.name("homeless home")})
	mustCode(t, "collection", c.wrote("create collection", "collection.created", col), 201, "")
	mustCode(t, "add", c.wrote("collection products", "collection.products_updated", c.owner.b.put("/v1/collections/"+col.str("id")+"/products", map[string]any{"product_ids": []string{id}})), 200, "")
	if !has(c.owner) {
		t.Errorf("a draft category does not put it on the store")
	}
	c.e.exec(`UPDATE catalog.collections SET status = 'active' WHERE id = $1::uuid`, col.str("id"))
	if has(c.owner) || has(c.editor) {
		t.Errorf("a live category holds it now, so it is no longer news")
	}
	if notes()["NO_CATEGORY"] {
		t.Errorf("the warning should go once a published category holds it")
	}
}
