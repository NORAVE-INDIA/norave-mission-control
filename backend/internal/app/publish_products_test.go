package app_test

import (
	"strings"
	"sync"
	"testing"
	"time"
)

// testPublishFlow walks one product from draft to live, through edits, versions, restore and the status moves.
func (c *catEnv) testPublishFlow(t *testing.T) {
	id, _ := c.readyProduct("flow")

	// A product with missing items is refused with the list, and nothing changes.
	bare := c.newProduct("bare hat", "")
	r := c.publishAs(c.owner.b, bare, "")
	mustCode(t, "publish bare", r, 422, "NOT_READY")
	if !hasItem(r, "NO_DESCRIPTION") || !hasItem(r, "NO_IMAGE") || !hasItem(r, "NO_VARIANT") {
		t.Errorf("blockers: %s", r.body)
	}
	if st := c.product(bare).str("status"); st != "draft" || c.outboxRows(bare, "") != 0 || c.inView("products_v1", "id", bare) != 0 {
		t.Errorf("a refused publish must change nothing: %s", st)
	}

	// First publish: version 1, in the public views with the live price, one signed call to the store.
	key := newKey()
	v := int(c.product(id).num("version"))
	r = c.owner.b.call("POST", "/v1/products/"+id+"/publish", map[string]any{"version": v, "note": "First release"}, idem(key))
	mustCode(t, "publish", c.wrote("publish product", "product.published", r), 200, "")
	if r.str("status") != "active" || r.num("published_version") != 1 || r.json["has_unpublished_changes"] != false {
		t.Fatalf("after publish: %s", r.body)
	}
	if c.inView("products_v1", "id", id) != 1 || c.inView("variants_v1", "product_id", id) != 2 {
		t.Errorf("views: product %d, variants %d", c.inView("products_v1", "id", id), c.inView("variants_v1", "product_id", id))
	}
	if n := c.e.queryInt(`SELECT count(*) FROM catalog_public.variants_v1 WHERE product_id = $1::uuid AND price_paise = 149900 AND mrp_paise = 179900`, id); n != 2 {
		t.Errorf("live prices in the view: %d", n)
	}
	if n := c.e.queryInt(`SELECT count(*) FROM catalog.publish_versions WHERE entity_id = $1::uuid AND version = 1 AND note = 'First release'`, id); n != 1 {
		t.Errorf("version row: %d", n)
	}
	eventually(t, "the store to be told", func() bool { return len(c.e.fake.told(id)) == 1 })
	if call := c.e.fake.told(id)[0]; call.Event != "product.published" || !contains(call.Tags, "product:"+id) || !contains(call.Tags, "products") {
		t.Errorf("call: %+v", call)
	}
	if c.outboxRows(id, "sent") != 1 || c.outboxRows(id, "") != 1 {
		t.Errorf("outbox: sent %d of %d", c.outboxRows(id, "sent"), c.outboxRows(id, ""))
	}
	// The same call again (a double click, a retry) writes nothing.
	again := c.owner.b.call("POST", "/v1/products/"+id+"/publish", map[string]any{"version": v, "note": "First release"}, idem(key))
	mustCode(t, "publish repeat", again, 200, "")
	if again.num("published_version") != 1 || c.outboxRows(id, "") != 1 {
		t.Errorf("a repeat with the same key must write nothing: %s", again.body)
	}
	// Nothing changed since, so another publish has nothing to do.
	mustCode(t, "nothing to publish", c.publishAs(c.owner.b, id, ""), 409, "NOTHING_TO_PUBLISH")
	// A stale version is refused.
	stale := c.owner.b.call("POST", "/v1/products/"+id+"/publish", map[string]any{"version": 1}, idem(newKey()))
	mustCode(t, "stale", stale, 409, "STALE_VERSION")

	// Editing a live product goes to the working copy: the store still shows the old text.
	cur := int(c.product(id).num("version"))
	r = c.owner.b.patch("/v1/products/"+id, map[string]any{"version": cur, "description": "A felt hat, second description."})
	mustCode(t, "edit live", c.wrote("edit product", "product.updated", r), 200, "")
	if r.str("description") != "A felt hat, second description." || r.json["has_unpublished_changes"] != true || r.str("status") != "active" {
		t.Errorf("merged read: %s", r.body)
	}
	if got := c.e.queryStr(`SELECT description FROM catalog_public.products_v1 WHERE id = $1::uuid`, id); got != "A felt hat, first description." {
		t.Errorf("the store must still show the old text, got %q", got)
	}
	if r.num("version") != float64(cur+1) {
		t.Errorf("a working copy change bumps the version: %v", r.num("version"))
	}
	// Two people with the same page: the second save is refused.
	mustCode(t, "stale edit", c.owner.b.patch("/v1/products/"+id, map[string]any{"version": cur, "name": c.name("flow hat 2")}), 409, "STALE_VERSION")
	// The picture swap goes to the working copy too, and the diff shows both.
	second := c.image(500+int(imageSeed.Add(1)), "A second felt hat picture")
	first := c.product(id).arr("images")[0].(map[string]any)["asset_id"].(string)
	mustCode(t, "swap picture", c.wrote("images", "product.images_updated", c.owner.b.put("/v1/products/"+id+"/images", map[string]any{"asset_ids": []string{second, first}})), 200, "")
	d := c.owner.b.get("/v1/products/" + id + "/diff")
	mustCode(t, "diff live and draft", d, 200, "")
	fields := changedFields(d)
	if !contains(fields, "description") || !contains(fields, "image_asset_ids") || d.str("from_label") != "Live" {
		t.Errorf("diff: %s", d.body)
	}
	if first := c.e.queryInt(`SELECT count(*) FROM catalog.product_images WHERE product_id = $1::uuid AND asset_id = $2::uuid AND position = 0`, id, first); first != 1 {
		t.Errorf("the live picture must not move before publishing")
	}
	if got := c.usages(second); got["draft_image"] == "" {
		t.Errorf("the working copy picture is in use: %v", got)
	}

	// Discard throws the working copy away.
	r = c.owner.b.post("/v1/products/"+id+"/discard-changes", nil)
	mustCode(t, "discard", c.wrote("discard", "product.changes_discarded", r), 200, "")
	if r.str("description") != "A felt hat, first description." || r.json["has_unpublished_changes"] != false {
		t.Errorf("after discard: %s", r.body)
	}
	if c.e.queryInt(`SELECT count(*) FROM catalog.entity_drafts WHERE entity_id = $1::uuid`, id) != 0 || len(c.usages(second)) != 0 {
		t.Errorf("discard must remove the working copy and its usage rows")
	}
	mustCode(t, "discard again", c.owner.b.post("/v1/products/"+id+"/discard-changes", nil), 409, "NOTHING_TO_PUBLISH")

	// Edit again and publish: version 2, the store shows the new text.
	cur = int(c.product(id).num("version"))
	mustCode(t, "edit again", c.owner.b.patch("/v1/products/"+id, map[string]any{"version": cur, "description": "A felt hat, second description."}), 200, "")
	mustCode(t, "images again", c.owner.b.put("/v1/products/"+id+"/images", map[string]any{"asset_ids": []string{second, first}}), 200, "")
	r = c.publishAs(c.owner.b, id, "Second text and picture")
	mustCode(t, "publish v2", c.wrote("publish product", "product.published", r), 200, "")
	if r.num("published_version") != 2 {
		t.Fatalf("v2: %s", r.body)
	}
	if got := c.e.queryStr(`SELECT description FROM catalog_public.products_v1 WHERE id = $1::uuid`, id); got != "A felt hat, second description." {
		t.Errorf("the store shows the new text after publishing, got %q", got)
	}
	if n := c.e.queryInt(`SELECT count(*) FROM catalog.product_images WHERE product_id = $1::uuid AND asset_id = $2::uuid AND position = 0`, id, second); n != 1 {
		t.Errorf("the new main picture is live")
	}
	if len(c.usages(second)) != 1 || c.usages(second)["main_image"] == "" {
		t.Errorf("usage after publish: %v", c.usages(second))
	}
	d = c.owner.b.get("/v1/products/" + id + "/diff?from=1&to=2")
	mustCode(t, "diff 1 to 2", d, 200, "")
	if f := changedFields(d); !contains(f, "description") || !contains(f, "image_asset_ids") {
		t.Errorf("diff 1..2: %s", d.body)
	}
	if same := c.owner.b.get("/v1/products/" + id + "/diff?from=2&to=2"); len(same.arr("changes")) != 0 {
		t.Errorf("the same side twice has no changes: %s", same.body)
	}
	mustCode(t, "unknown version", c.owner.b.get("/v1/products/"+id+"/diff?from=9&to=2"), 404, "VERSION_NOT_FOUND")
	vs := c.owner.b.get("/v1/products/" + id + "/versions")
	if vs.num("total") != 2 || vs.arr("items")[0].(map[string]any)["version"] != float64(2) || vs.arr("items")[0].(map[string]any)["is_live"] != true {
		t.Errorf("versions: %s", vs.body)
	}
	one := c.owner.b.get("/v1/products/" + id + "/versions/1")
	if one.code != 200 || one.str("snapshot", "description") != "A felt hat, first description." {
		t.Errorf("version 1: %s", one.body)
	}
	mustCode(t, "no such version", c.owner.b.get("/v1/products/"+id+"/versions/7"), 404, "VERSION_NOT_FOUND")

	// Restore: only admin and owner. The editor and the others are refused. A restore fills the working copy,
	// and publishing it writes a new version marked as a restore.
	cur = int(c.product(id).num("version"))
	for who, p := range map[string]*person{"editor": c.editor, "operations": c.ops, "finance": c.finance, "viewer": c.viewer} {
		mustCode(t, who+" restore", p.b.post("/v1/products/"+id+"/versions/1/restore", map[string]any{"version": cur}), 403, "FORBIDDEN")
	}
	r = c.admin.b.post("/v1/products/"+id+"/versions/1/restore", map[string]any{"version": cur})
	mustCode(t, "restore", c.wrote("restore", "product.restored", r), 200, "")
	if r.str("product", "description") != "A felt hat, first description." || r.json["product"].(map[string]any)["has_unpublished_changes"] != true || len(r.arr("skipped")) != 0 {
		t.Errorf("restore: %s", r.body)
	}
	if c.e.queryInt(`SELECT count(*) FROM catalog.publish_versions WHERE entity_id = $1::uuid`, id) != 2 {
		t.Errorf("a restore never edits history")
	}
	r = c.publishAs(c.editor.b, id, "Back to the first text")
	mustCode(t, "publish restore", c.wrote("publish product", "product.published", r), 200, "")
	if r.num("published_version") != 3 {
		t.Fatalf("v3: %s", r.body)
	}
	if n := c.e.queryInt(`SELECT count(*) FROM catalog.publish_versions WHERE entity_id = $1::uuid AND version = 3 AND action = 'restore_publish' AND restored_from = 1`, id); n != 1 {
		t.Errorf("version 3 must be marked as restored from 1")
	}
	// Roles that cannot publish.
	for who, p := range map[string]*person{"operations": c.ops, "finance": c.finance, "viewer": c.viewer} {
		mustCode(t, who+" publish", p.b.post("/v1/products/"+id+"/publish", map[string]any{"version": 1}), 403, "FORBIDDEN")
		mustCode(t, who+" unpublish", p.b.post("/v1/products/"+id+"/unpublish", nil), 403, "FORBIDDEN")
	}
	mustCode(t, "signed out", c.e.newBrowser().post("/v1/products/"+id+"/publish", map[string]any{"version": 1}), 401, "")

	// A live product cannot be deleted. Unpublish hides it at once and tells the store.
	mustCode(t, "delete live", c.owner.b.del("/v1/products/"+id), 409, "NOT_DRAFT")
	r = c.owner.b.post("/v1/products/"+id+"/unpublish", nil)
	mustCode(t, "unpublish", c.wrote("unpublish", "product.unpublished", r), 200, "")
	if r.str("status") != "draft" || c.inView("products_v1", "id", id) != 0 || c.inView("variants_v1", "product_id", id) != 0 {
		t.Errorf("unpublish hides it at once: %s", r.body)
	}
	mustCode(t, "unpublish twice", c.owner.b.post("/v1/products/"+id+"/unpublish", nil), 409, "BAD_TRANSITION")
	eventually(t, "the unpublish call", func() bool { return contains(c.eventsOf(id), "product.unpublished") })

	archivedVids, _ := c.variantIDs(id)
	r = c.owner.b.post("/v1/products/"+id+"/archive", nil)
	mustCode(t, "archive", c.wrote("archive", "product.archived", r), 200, "")
	if r.str("status") != "archived" || r.json["can_edit"] != false {
		t.Errorf("archive: %s", r.body)
	}
	mustCode(t, "edit archived", c.owner.b.patch("/v1/products/"+id, map[string]any{"version": int(r.num("version")), "name": c.name("nope")}), 409, "ARCHIVED")
	mustCode(t, "price archived", c.owner.b.post("/v1/products/"+id+"/prices", map[string]any{"variant_ids": archivedVids, "kind": "regular", "price_paise": 1000, "mrp_paise": 1000}), 409, "ARCHIVED")
	mustCode(t, "publish archived", c.publishAs(c.owner.b, id, ""), 409, "BAD_TRANSITION")
	r = c.owner.b.post("/v1/products/"+id+"/unarchive", nil)
	mustCode(t, "unarchive", c.wrote("unarchive", "product.unarchived", r), 200, "")
	if r.str("status") != "draft" || c.inView("products_v1", "id", id) != 0 {
		t.Errorf("unarchive gives a hidden draft: %s", r.body)
	}
	if n := c.e.queryInt(`SELECT count(*) FROM catalog.variants WHERE product_id = $1::uuid AND status = 'active'`, id); n != 2 {
		t.Errorf("the SKUs stay: %d", n)
	}
	// Publish again (version 4), then the delete rules: an unpublished product with versions can go to the trash
	// and the store hears about it.
	r = c.publishAs(c.owner.b, id, "Back on sale")
	mustCode(t, "publish again", r, 200, "")
	if r.num("published_version") != 4 {
		t.Errorf("v4: %s", r.body)
	}
	mustCode(t, "unpublish for delete", c.owner.b.post("/v1/products/"+id+"/unpublish", nil), 200, "")
	mustCode(t, "delete", c.wrote("delete", "product.deleted", c.owner.b.del("/v1/products/"+id)), 204, "")
	eventually(t, "the delete call", func() bool { return contains(c.eventsOf(id), "product.deleted") })
	if bad := c.e.fake.badSignatures(); bad != 0 {
		t.Errorf("the fake store rejected %d calls", bad)
	}
}

func changedFields(r *resp) []string {
	var out []string
	for _, c := range r.arr("changes") {
		out = append(out, c.(map[string]any)["field"].(string))
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// testPublishGuards covers a price that is only in the future, a live product's sizes, and two people
// publishing at once.
func (c *catEnv) testPublishGuards(t *testing.T) {
	// A price that starts tomorrow is not in force, so publishing says so.
	id := c.newProduct("future hat", c.skuPrefix("FUT"))
	c.generate(id, []string{"M"}, nil)
	vids, _ := c.variantIDs(id)
	tomorrow := c.e.clk.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339)
	r := c.owner.b.post("/v1/products/"+id+"/prices", map[string]any{"variant_ids": vids, "kind": "regular", "price_paise": 99900, "mrp_paise": 99900, "starts_at": tomorrow})
	mustCode(t, "future price", c.wrote("set price", "price.set", r), 201, "")
	mustCode(t, "fill", c.owner.b.patch("/v1/products/"+id, readyFields(int(c.product(id).num("version")), "Future hat.")), 200, "")
	mustCode(t, "picture", c.owner.b.put("/v1/products/"+id+"/images", map[string]any{"asset_ids": []string{c.image(500+int(imageSeed.Add(1)), "Future hat")}}), 200, "")
	mustCode(t, "for sale", c.owner.b.patch("/v1/products/"+id, map[string]any{"version": int(c.product(id).num("version")), "sell_state": "ready"}), 200, "")
	r = c.publishAs(c.owner.b, id, "")
	mustCode(t, "publish future price", r, 422, "NOT_READY")
	if msg := itemMessage(r, "NO_PRICE"); msg != "Set a price that is already in force for every variant." {
		t.Errorf("message: %q", msg)
	}
	// The safety trigger still refuses a raw status change with no price.
	if _, err := c.e.mig.Exec(ctxBackground(), `UPDATE catalog.products SET status = 'active' WHERE id = $1::uuid`, id); err == nil {
		t.Error("products_active_guard must refuse a raw update with no live price")
		c.e.exec(`UPDATE catalog.products SET status = 'draft' WHERE id = $1::uuid`, id)
	}
	// On Notify me it may go live without a price, and then nothing can put it on sale until it has one.
	mustCode(t, "coming soon", c.owner.b.patch("/v1/products/"+id, map[string]any{"version": int(c.product(id).num("version")), "sell_state": "notify"}), 200, "")
	mustCode(t, "publish coming soon", c.publishAs(c.owner.b, id, ""), 200, "")
	for _, state := range []string{"ready", "preorder"} {
		if _, err := c.e.mig.Exec(ctxBackground(), `UPDATE catalog.products SET sell_state = $2 WHERE id = $1::uuid`, id, state); err == nil {
			t.Errorf("products_active_guard must refuse %s with no live price", state)
			c.e.exec(`UPDATE catalog.products SET sell_state = 'notify' WHERE id = $1::uuid`, id)
		}
	}

	// Two people press Publish at once: one wins, the other is told. Versions never repeat.
	pid, _ := c.readyProduct("race")
	v := int(c.product(pid).num("version"))
	var wg sync.WaitGroup
	results := make([]*resp, 2)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = c.owner.b.call("POST", "/v1/products/"+pid+"/publish", map[string]any{"version": v}, idem(newKey()))
		}(i)
	}
	wg.Wait()
	ok, refused := 0, 0
	for _, res := range results {
		switch {
		case res.code == 200:
			ok++
		case res.errCode() == "STALE_VERSION" || res.errCode() == "NOTHING_TO_PUBLISH":
			refused++
		default:
			t.Errorf("unexpected: %d %s", res.code, res.body)
		}
	}
	if ok != 1 || refused != 1 || c.e.queryInt(`SELECT count(*) FROM catalog.publish_versions WHERE entity_id = $1::uuid`, pid) != 1 {
		t.Errorf("one publish must win: ok %d refused %d", ok, refused)
	}

	// A live product's sizes: a new size needs its price, takes effect at once, and tells the store.
	body := map[string]any{"sizes": []string{"M", "L", "XL"}}
	mustCode(t, "generate without price", c.owner.b.post("/v1/products/"+pid+"/variants/generate", body), 422, "PRICE_REQUIRED")
	body["price_paise"], body["mrp_paise"] = 149900, 179900
	// An editor cannot change prices, so cannot give a new size of a live product its first price.
	mustCode(t, "editor generates on live", c.editor.b.post("/v1/products/"+pid+"/variants/generate", body), 403, "FORBIDDEN")
	if c.inView("variants_v1", "product_id", pid) != 2 {
		t.Errorf("a refused size must not go live")
	}
	mustCode(t, "generate with price", c.wrote("generate", "variant.generated", c.owner.b.post("/v1/products/"+pid+"/variants/generate", body)), 200, "")
	if c.inView("variants_v1", "product_id", pid) != 3 {
		t.Errorf("the new size is live at once: %d", c.inView("variants_v1", "product_id", pid))
	}
	if n := c.e.queryInt(`SELECT count(*) FROM catalog_public.variants_v1 WHERE product_id = $1::uuid AND price_paise IS NULL`, pid); n != 0 {
		t.Errorf("a live size always has a price")
	}
	eventually(t, "the size change call", func() bool { return contains(c.eventsOf(pid), "product.changed") })
	ids, _ := c.variantIDs(pid)
	arch := "archived"
	mustCode(t, "archive a size", c.owner.b.patch("/v1/variants/"+ids[0], map[string]any{"status": arch}), 200, "")
	if c.inView("variants_v1", "product_id", pid) != 2 {
		t.Errorf("an archived size leaves the store at once")
	}
	mustCode(t, "archive another", c.owner.b.patch("/v1/variants/"+ids[1], map[string]any{"status": arch}), 200, "")
	mustCode(t, "archive the last", c.owner.b.patch("/v1/variants/"+ids[2], map[string]any{"status": arch}), 422, "LAST_VARIANT")
}

// testPriceSwitch checks a scheduled price and the end of a sale on a live product.
func (c *catEnv) testPriceSwitch(t *testing.T) {
	id, vids := c.readyProduct("sale")
	mustCode(t, "publish", c.publishAs(c.owner.b, id, ""), 200, "")
	live := func() int {
		return c.e.queryInt(`SELECT min(price_paise) FROM catalog.variants WHERE product_id = $1::uuid AND status = 'active'`, id)
	}
	if live() != 149900 {
		t.Fatalf("live price %d", live())
	}
	svc := c.catalogServiceAt(0)

	// A price that starts now is applied in the same request.
	r := c.owner.b.post("/v1/products/"+id+"/prices", map[string]any{"variant_ids": vids, "kind": "regular", "price_paise": 139900, "mrp_paise": 179900})
	mustCode(t, "price now", c.wrote("price", "price.set", r), 201, "")
	if live() != 139900 {
		t.Errorf("a price starting now is live at once: %d", live())
	}
	if c.e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'price.applied' AND entity_id = $1::text`, id) < 1 {
		t.Errorf("price.applied audit row missing")
	}

	// A sale that starts tomorrow waits for the tick.
	start := c.e.clk.Now().Add(24 * time.Hour).UTC()
	end := start.Add(48 * time.Hour)
	r = c.owner.b.post("/v1/products/"+id+"/prices", map[string]any{
		"variant_ids": vids, "kind": "sale", "price_paise": 99900, "starts_at": start.Format(time.RFC3339), "ends_at": end.Format(time.RFC3339),
	})
	mustCode(t, "sale", c.wrote("sale", "price.set", r), 201, "")
	if live() != 139900 {
		t.Errorf("a future sale must not change the live price: %d", live())
	}
	// The shared development database may hold other live products, so only this product is checked.
	if _, err := svc.SwitchPrices(ctxBackground()); err != nil {
		t.Errorf("the tick before the sale starts: %v", err)
	}
	if live() != 139900 {
		t.Errorf("a tick before the sale starts changes nothing: %d", live())
	}
	before := c.e.queryInt(`SELECT count(*) FROM ops.outbox WHERE entity_id = $1::text AND event = 'price.changed'`, id)
	svc = c.catalogServiceAt(30 * time.Hour)
	if n, err := svc.SwitchPrices(ctxBackground()); err != nil || n < 1 {
		t.Fatalf("the tick after the sale starts: %d %v", n, err)
	}
	if live() != 99900 {
		t.Errorf("the sale is live after the tick: %d", live())
	}
	after := c.e.queryInt(`SELECT count(*) FROM ops.outbox WHERE entity_id = $1::text AND event = 'price.changed'`, id)
	if after != before+1 {
		t.Errorf("one outbox row for the switch: %d -> %d", before, after)
	}
	// Running it again queues nothing more.
	if _, err := svc.SwitchPrices(ctxBackground()); err != nil {
		t.Fatal(err)
	}
	if again := c.e.queryInt(`SELECT count(*) FROM ops.outbox WHERE entity_id = $1::text AND event = 'price.changed'`, id); again != after {
		t.Errorf("a rerun must not double queue: %d -> %d", after, again)
	}
	eventually(t, "the price call", func() bool { return contains(c.eventsOf(id), "price.changed") })
	// The sale ends, the regular price comes back.
	svc = c.catalogServiceAt(100 * time.Hour)
	if _, err := svc.SwitchPrices(ctxBackground()); err != nil {
		t.Fatal(err)
	}
	if live() != 139900 {
		t.Errorf("after the sale: %d", live())
	}
	// A draft product is never touched by the tick.
	dr := c.newProduct("draft sale hat", c.skuPrefix("DS"))
	c.generate(dr, []string{"M"}, nil)
	dv, _ := c.variantIDs(dr)
	c.setPrice(dr, dv, 50000, 60000)
	if _, err := svc.SwitchPrices(ctxBackground()); err != nil {
		t.Fatal(err)
	}
	if n := c.e.queryInt(`SELECT count(*) FROM ops.outbox WHERE entity_id = $1::text`, dr); n != 0 {
		t.Errorf("a draft is skipped by the tick: %d", n)
	}
	_ = strings.TrimSpace
}
