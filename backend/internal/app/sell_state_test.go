package app_test

import (
	"testing"
)

// testSellState walks the selling state of a product through the draft, publish, the changes view, versions and
// restore, and checks the store's view and the call to the store follow it.
func (c *catEnv) testSellState(t *testing.T) {
	id, _ := c.readyProduct("sell")
	if got := c.product(id).str("sell_state"); got != "notify" {
		t.Fatalf("a new product starts as Notify me, got %q", got)
	}
	version := func() int { return int(c.product(id).num("version")) }
	shown := func() string {
		return c.e.queryStr(`SELECT sell_state FROM catalog_public.products_v1 WHERE id = $1::uuid`, id)
	}

	// A draft takes any of the three and refuses the rest.
	mustCode(t, "bad state", c.owner.b.patch("/v1/products/"+id, map[string]any{"version": version(), "sell_state": "sold"}), 400, "VALIDATION")
	r := c.owner.b.patch("/v1/products/"+id, map[string]any{"version": version(), "sell_state": "preorder"})
	mustCode(t, "pre-order on a draft", c.wrote("edit product", "product.updated", r), 200, "")
	if r.str("sell_state") != "preorder" {
		t.Errorf("draft: %s", r.body)
	}
	mustCode(t, "publish", c.wrote("publish product", "product.published", c.publishAs(c.owner.b, id, "First release")), 200, "")
	if got := shown(); got != "preorder" {
		t.Errorf("the store's view shows %q after the first publish", got)
	}

	// On a live product the change waits in the working copy, with its line in the changes view.
	r = c.owner.b.patch("/v1/products/"+id, map[string]any{"version": version(), "sell_state": "ready"})
	mustCode(t, "ready on a live product", c.wrote("edit product", "product.updated", r), 200, "")
	if r.str("sell_state") != "ready" || r.json["has_unpublished_changes"] != true {
		t.Errorf("working copy: %s", r.body)
	}
	if got := shown(); got != "preorder" {
		t.Errorf("the store must still show the old state before publishing, got %q", got)
	}
	d := c.owner.b.get("/v1/products/" + id + "/diff")
	mustCode(t, "diff", d, 200, "")
	if !contains(changedFields(d), "sell_state") {
		t.Errorf("the changes view must list the selling state: %s", d.body)
	}
	before := c.outboxRows(id, "")
	mustCode(t, "publish v2", c.publishAs(c.owner.b, id, "Ready to ship"), 200, "")
	if got := shown(); got != "ready" {
		t.Errorf("the store's view shows %q after publishing", got)
	}
	if c.outboxRows(id, "") != before+1 {
		t.Errorf("publishing must tell the store once: %d then %d", before, c.outboxRows(id, ""))
	}
	if n := c.e.queryInt(`SELECT count(*) FROM catalog.variants WHERE product_id = $1::uuid AND stock_on_hand <> 0`, id); n != 0 {
		t.Errorf("changing how it is sold never touches stock")
	}

	// A restore brings the first version's state back into the working copy.
	r = c.admin.b.post("/v1/products/"+id+"/versions/1/restore", map[string]any{"version": version()})
	mustCode(t, "restore", r, 200, "")
	if r.str("product", "sell_state") != "preorder" {
		t.Errorf("restore must bring the state back: %s", r.body)
	}
	mustCode(t, "publish the restore", c.publishAs(c.owner.b, id, "Back"), 200, "")
	if got := shown(); got != "preorder" {
		t.Errorf("after the restore is published the view shows %q", got)
	}
	// The products list shows it too.
	list := c.owner.b.get("/v1/products?q=" + c.product(id).str("slug"))
	mustCode(t, "list", list, 200, "")
	if items := list.arr("items"); len(items) != 1 || items[0].(map[string]any)["sell_state"] != "preorder" {
		t.Errorf("the list must show the selling state: %s", list.body)
	}
}
