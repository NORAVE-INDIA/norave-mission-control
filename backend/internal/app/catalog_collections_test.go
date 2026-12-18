package app_test

import (
	"strings"
	"testing"
)

func (c *catEnv) testCollections(t *testing.T) {
	r := c.editor.b.post("/v1/collections", map[string]string{"name": c.name("Hats")})
	mustCode(t, "create", c.wrote("create collection", "collection.created", r), 201, "")
	hats := r.str("id")
	if r.str("slug") != c.name("hats") || r.str("status") != "draft" || r.num("version") != 1 || len(r.arr("products")) != 0 || r.json["cover"] != nil {
		t.Fatalf("new collection: %s", r.body)
	}
	r = c.editor.b.post("/v1/collections", map[string]string{"name": c.name("Hats")})
	mustCode(t, "same name", c.wrote("create collection", "collection.created", r), 201, "")
	if r.str("slug") != c.name("hats-2") {
		t.Errorf("slug = %s", r.str("slug"))
	}
	hats2 := r.str("id")
	belts := c.editor.b.post("/v1/collections", map[string]string{"name": c.name("Belts")})
	mustCode(t, "belts", c.wrote("create collection", "collection.created", belts), 201, "")
	mustCode(t, "empty name", c.editor.b.post("/v1/collections", map[string]string{"name": " "}), 400, "VALIDATION")

	// Edit: version, slug taken, cover through the media library with its label.
	img := c.image(40, "A cover picture")
	body := map[string]any{"version": 1, "description": "All our hats.", "seo_title": "Hats", "seo_description": "Felt and straw hats.", "cover_asset_id": img}
	r = c.editor.b.patch("/v1/collections/"+hats, body)
	mustCode(t, "edit", c.wrote("edit collection", "collection.updated", r), 200, "")
	if r.num("version") != 2 || r.str("description") != "All our hats." || r.str("cover", "asset_id") != img || r.str("cover", "alt_text") != "A cover picture" {
		t.Fatalf("edited: %s", r.body)
	}
	var label string
	if err := c.e.mig.QueryRow(ctxBackground(), `SELECT label FROM catalog.media_usages WHERE asset_id = $1::uuid AND entity = 'collection' AND field = 'cover_image'`, img).Scan(&label); err != nil || label != "Collection: "+c.name("Hats")+", cover image" {
		t.Errorf("cover usage: %q %v", label, err)
	}
	stale := c.editor.b.patch("/v1/collections/"+hats, body)
	mustCode(t, "stale", stale, 409, "STALE_VERSION")
	if stale.field("current_version") != "2" {
		t.Errorf("current_version: %s", stale.body)
	}
	mustCode(t, "slug taken", c.editor.b.patch("/v1/collections/"+hats2, map[string]any{"version": 1, "slug": c.name("hats")}), 409, "SLUG_TAKEN")
	mustCode(t, "bad slug", c.editor.b.patch("/v1/collections/"+hats2, map[string]any{"version": 1, "slug": "Hats Two"}), 400, "VALIDATION")
	mustCode(t, "seo title of 71", c.editor.b.patch("/v1/collections/"+hats2, map[string]any{"version": 1, "seo_title": strings.Repeat("a", 71)}), 400, "VALIDATION")
	mustCode(t, "unknown cover", c.editor.b.patch("/v1/collections/"+hats2, map[string]any{"version": 1, "cover_asset_id": "00000000-0000-7000-8000-000000000001"}), 422, "MEDIA_UNUSABLE")
	r = c.editor.b.patch("/v1/collections/"+hats, map[string]any{"version": 2, "cover_asset_id": nil})
	mustCode(t, "clear cover", c.wrote("edit collection", "collection.updated", r), 200, "")
	if r.json["cover"] != nil {
		t.Errorf("cover not cleared: %s", r.body)
	}
	var n int
	if err := c.e.mig.QueryRow(ctxBackground(), `SELECT count(*) FROM catalog.media_usages WHERE asset_id = $1::uuid`, img).Scan(&n); err != nil || n != 0 {
		t.Errorf("cover usage left: %d %v", n, err)
	}

	// Products inside: four in order, reorder, unusable ones.
	var ps []string
	for _, nm := range []string{"c one", "c two", "c three", "c four"} {
		ps = append(ps, c.newProduct(nm, ""))
	}
	r = c.editor.b.put("/v1/collections/"+hats+"/products", map[string]any{"product_ids": ps})
	mustCode(t, "add products", c.wrote("collection products", "collection.products_updated", r), 200, "")
	if len(r.arr("products")) != 4 || r.num("version") != 3 {
		t.Errorf("products: %s", r.body)
	}
	rev := []string{ps[3], ps[2], ps[1], ps[0]}
	r = c.editor.b.put("/v1/collections/"+hats+"/products", map[string]any{"product_ids": rev})
	mustCode(t, "reorder products", c.wrote("collection products", "collection.products_updated", r), 200, "")
	got := c.editor.b.get("/v1/collections/" + hats)
	first := got.arr("products")[0].(map[string]any)
	if first["id"] != ps[3] || first["position"] != float64(0) || first["stock_state"] != "no_variants" {
		t.Errorf("order after reload: %s", got.body)
	}
	mustCode(t, "twice", c.editor.b.put("/v1/collections/"+hats+"/products", map[string]any{"product_ids": []string{ps[0], ps[0]}}), 400, "VALIDATION")
	mustCode(t, "unknown product", c.editor.b.put("/v1/collections/"+hats+"/products", map[string]any{"product_ids": []string{"00000000-0000-7000-8000-000000000001"}}), 422, "PRODUCT_UNUSABLE")
	mustCode(t, "delete a member product", c.wrote("delete product", "product.deleted", c.editor.b.del("/v1/products/"+ps[3])), 204, "")
	mustCode(t, "deleted product", c.editor.b.put("/v1/collections/"+hats+"/products", map[string]any{"product_ids": []string{ps[3]}}), 422, "PRODUCT_UNUSABLE")
	if n := len(c.editor.b.get("/v1/collections/" + hats).arr("products")); n != 3 {
		t.Errorf("a deleted product leaves the list, %d products", n)
	}
	if pr := c.product(ps[0]); len(pr.arr("collections")) != 1 || pr.arr("collections")[0].(map[string]any)["id"] != hats {
		t.Errorf("collections on the product: %s", pr.body)
	}

	// Order of the collections.
	live := c.editor.b.get("/v1/collections?q=" + c.e.prefix)
	var order []string
	for _, it := range live.arr("items") {
		order = append(order, it.(map[string]any)["id"].(string))
	}
	at := func(id string) int {
		for i, o := range order {
			if o == id {
				return i
			}
		}
		return -1
	}
	if at(hats) < 0 || at(hats) > at(hats2) || at(hats2) > at(belts.str("id")) {
		t.Fatalf("collections are listed in the order they were made: %s", live.body)
	}
	if m := live.arr("items")[at(hats)].(map[string]any); m["product_count"] != float64(3) || m["live_count"] != float64(0) {
		// Three members, none of them published, so none a shopper can open (E3b).
		t.Errorf("product_count and live_count: %s", live.body)
	}
	all := c.editor.b.get("/v1/collections")
	var ids []string
	for _, it := range all.arr("items") {
		ids = append(ids, it.(map[string]any)["id"].(string))
	}
	// Move belts to the front of the whole list.
	var moved []string
	moved = append(moved, belts.str("id"))
	for _, id := range ids {
		if id != belts.str("id") {
			moved = append(moved, id)
		}
	}
	mustCode(t, "reorder", c.wrote("reorder collections", "collection.reordered", c.editor.b.put("/v1/collections/order", map[string]any{"ids": moved})), 204, "")
	after := c.editor.b.get("/v1/collections")
	if after.arr("items")[0].(map[string]any)["id"] != belts.str("id") {
		t.Errorf("order not saved: %s", after.body)
	}
	mustCode(t, "stale order", c.editor.b.put("/v1/collections/order", map[string]any{"ids": moved[1:]}), 409, "STALE_ORDER")

	// Delete and restore.
	mustCode(t, "delete", c.wrote("delete collection", "collection.deleted", c.editor.b.del("/v1/collections/"+hats2)), 204, "")
	trash := c.editor.b.get("/v1/collections?view=trash&q=" + c.e.prefix)
	if len(trash.arr("items")) != 1 {
		t.Errorf("trash: %s", trash.body)
	}
	mustCode(t, "slug taken by a new one", c.editor.b.patch("/v1/collections/"+belts.str("id"), map[string]any{"version": 1, "slug": c.name("hats-2")}), 200, "")
	mustCode(t, "restore conflict", c.editor.b.post("/v1/collections/"+hats2+"/restore", nil), 409, "SLUG_TAKEN")
	r = c.editor.b.post("/v1/collections/"+hats2+"/restore", map[string]any{"slug": c.name("hats-three")})
	mustCode(t, "restore", c.wrote("restore collection", "collection.restored", r), 200, "")
	if r.str("slug") != c.name("hats-three") || r.json["deleted_at"] != nil {
		t.Errorf("restored: %s", r.body)
	}
	mustCode(t, "restore live", c.editor.b.post("/v1/collections/"+hats2+"/restore", nil), 404, "NOT_FOUND")
	mustCode(t, "unknown", c.editor.b.get("/v1/collections/00000000-0000-7000-8000-000000000001"), 404, "NOT_FOUND")
	mustCode(t, "bad view", c.editor.b.get("/v1/collections?view=all"), 400, "VALIDATION")
}
