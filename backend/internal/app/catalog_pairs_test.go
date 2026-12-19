package app_test

import "testing"

// Wear it with (U4): an editor saves picks on a product, they read back in order, and a pick of the product itself
// is refused on the field.
func (c *catEnv) testPairs(t *testing.T) {
	a := c.newProduct("pairs belt", "")
	b := c.newProduct("pairs boot", "")
	h := c.newProduct("pairs hat", "")
	r := c.editor.b.patch("/v1/products/"+a, map[string]any{"version": c.product(a).num("version"), "pairs": []string{h, b}})
	mustCode(t, "save picks", c.wrote("edit product", "product.updated", r), 200, "")
	got := c.product(a).arr("pairs")
	if len(got) != 2 || got[0].(map[string]any)["product_id"] != h || got[1].(map[string]any)["product_id"] != b {
		t.Fatalf("picks read back: %v", got)
	}
	self := c.editor.b.patch("/v1/products/"+a, map[string]any{"version": c.product(a).num("version"), "pairs": []string{a}})
	mustCode(t, "pick itself", self, 400, "VALIDATION")
}
