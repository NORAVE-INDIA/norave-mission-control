package app_test

import (
	"strings"
	"testing"
)

// looksOutbox counts the store calls about the looks that name the given tag.
func (c *catEnv) looksOutbox(tag string) int {
	return c.e.queryInt(`SELECT count(*) FROM ops.outbox WHERE entity = 'trending' AND entity_id = 'looks' AND $1::text = ANY(tags)`, tag)
}

// lookUsage is how the media library names a photo's use as a look, or "" when it is not used by one.
func (c *catEnv) lookUsage(asset string) string {
	c.e.t.Helper()
	var label string
	_ = c.e.mig.QueryRow(ctxBackground(), `SELECT label FROM catalog.media_usages WHERE asset_id = $1::uuid AND entity = 'look' AND field = 'look_photo'`, asset).Scan(&label)
	return label
}

func (c *catEnv) testLooks(t *testing.T) {
	// Looks are shared rows: take away only the ones this run made, before the photos and products go.
	mine := `SELECT id FROM catalog.media_assets WHERE original_filename LIKE '%' || $1::text || '%'`
	c.e.t.Cleanup(func() {
		c.e.exec(`DELETE FROM catalog.look_pieces WHERE look_id IN (SELECT id FROM catalog.looks WHERE asset_id IN (`+mine+`))`, c.e.run)
		c.e.exec(`DELETE FROM catalog.looks WHERE asset_id IN (`+mine+`)`, c.e.run)
		c.e.exec(`DELETE FROM catalog.media_usages WHERE entity = 'look' AND asset_id IN (`+mine+`)`, c.e.run)
	})
	live, _ := c.readyProduct("lkv")
	mustCode(t, "publish", c.publishAs(c.owner.b, live, ""), 200, "")
	draft := c.newProduct("look draft hat", c.skuPrefix("LKD"))
	photo := c.lookPhoto(61, "A model in a hat and a belt")
	// Treat it as a photo from before the check (its pixels never read): adding the look reads it once.
	c.e.exec(`UPDATE catalog.media_assets SET clear_corners = NULL, subject_box = NULL WHERE id = $1::uuid`, photo)

	// Who may do what: everyone with catalog view reads, only content.edit writes.
	mustCode(t, "viewer reads", c.viewer.b.get("/v1/looks"), 200, "")
	mustCode(t, "viewer cannot add", c.viewer.b.post("/v1/looks", map[string]any{"asset_id": photo}), 403, "")
	mustCode(t, "operations cannot add", c.ops.b.post("/v1/looks", map[string]any{"asset_id": photo}), 403, "")
	mustCode(t, "no photo", c.editor.b.post("/v1/looks", map[string]any{"asset_id": "0193b6e0-0000-7000-8000-00000000dead"}), 422, "LOOK_PHOTO_MISSING")
	mustCode(t, "not an id", c.editor.b.post("/v1/looks", map[string]any{"asset_id": "nope"}), 400, "")
	// The photo must be the model cut out on the look canvas: see-through, 2:3, full length in the middle.
	mustCode(t, "solid background", c.editor.b.post("/v1/looks", map[string]any{"asset_id": c.image(62, "A photo on a wall")}), 422, "LOOK_PHOTO_NOT_CUT_OUT")
	wide := c.e.addImage(c.editor.b, "lookwide-"+c.e.run+".png", "image/png", cutoutPNG(t, 63, 1300+c.runWidth(), 1300), "A wide cut-out").str("id")
	mustCode(t, "not 2:3", c.editor.b.post("/v1/looks", map[string]any{"asset_id": wide}), 422, "LOOK_PHOTO_SHAPE")

	// A new look is hidden, has no pins and cannot be shown yet.
	r := c.editor.b.post("/v1/looks", map[string]any{"asset_id": photo, "title": "Summer ride"})
	mustCode(t, "add look", c.wrote("add look", "look.created", r), 201, "")
	if c.e.queryInt(`SELECT count(*) FROM catalog.media_assets WHERE id = $1::uuid AND clear_corners AND subject_box IS NOT NULL`, photo) != 1 {
		t.Error("the older photo was not read when it became a look")
	}
	id := r.str("id")
	if boolAt(r, "visible") || r.str("title") != "Summer ride" || r.num("piece_count") != 0 || boolAt(r, "can_show") {
		t.Fatalf("new look: %s", r.body)
	}
	if got := c.lookUsage(photo); got != "Look: Summer ride" {
		t.Errorf("photo usage: %q", got)
	}
	r = c.editor.b.call("PATCH", "/v1/looks/"+id, map[string]any{"visible": true})
	mustCode(t, "show without pins", r, 422, "LOOK_NOT_READY")
	mustCode(t, "title too long", c.editor.b.call("PATCH", "/v1/looks/"+id, map[string]any{"title": strings.Repeat("a", 81)}), 400, "")

	// Pins: bounds, repeats, unknown products and the limit are refused.
	pin := func(p string, x, y float64) map[string]any { return map[string]any{"product_id": p, "x": x, "y": y} }
	put := func(pins ...map[string]any) *resp {
		if pins == nil {
			pins = []map[string]any{} // an empty list, as the screen sends it, never null
		}
		return c.editor.b.put("/v1/looks/"+id+"/pins", map[string]any{"pins": pins})
	}
	mustCode(t, "off the photo", put(pin(live, 1.2, 0.5)), 400, "")
	mustCode(t, "repeat", put(pin(live, 0.5, 0.5), pin(live, 0.6, 0.6)), 400, "")
	mustCode(t, "unknown product", put(pin("0193b6e0-0000-7000-8000-00000000dead", 0.5, 0.5)), 422, "PIECE_NOT_FOUND")
	var nine []map[string]any
	for range 9 {
		nine = append(nine, pin(live, 0.5, 0.5))
	}
	mustCode(t, "too many", put(nine...), 422, "TOO_MANY_PINS")

	// The dev database is shared, so the store calls are counted from here on, not from zero.
	hiddenBefore := c.looksOutbox("looks")
	r = put(pin(live, 0.5, 0.4), pin(draft, 0.85, 0.2))
	mustCode(t, "tag two", c.wrote("pins", "look.pins_updated", r), 200, "")
	pins := r.arr("pins")
	if len(pins) != 2 || pins[0].(map[string]any)["product_id"] != live || pins[0].(map[string]any)["x"] != 0.5 || pins[0].(map[string]any)["price_paise"] == nil {
		t.Fatalf("pins: %s", r.body)
	}
	if first := pins[0].(map[string]any); first["name"] != c.name("lkv hat") {
		t.Errorf("pin shows the product name: %v", first["name"])
	}
	if c.looksOutbox("looks") != hiddenBefore {
		t.Errorf("a hidden look must not call the store")
	}

	// Show it: the store view has it, and the store is told with the looks tag and the product page tags.
	before := c.looksOutbox("looks")
	r = c.editor.b.call("PATCH", "/v1/looks/"+id, map[string]any{"visible": true})
	mustCode(t, "show", c.wrote("show look", "look.updated", r), 200, "")
	if !boolAt(r, "on_store") || c.inView("looks_v1", "id", id) != 1 {
		t.Fatalf("shown look: %s", r.body)
	}
	if c.looksOutbox("looks") != before+1 || c.looksOutbox("products") < 1 || c.looksOutbox("product:"+live) < 1 {
		t.Errorf("store call tags missing")
	}
	// The draft product is not live, so only the live pin reaches the store.
	if n := c.e.queryInt(`SELECT jsonb_array_length(pieces) FROM catalog_public.looks_v1 WHERE id = $1::uuid`, id); n != 1 {
		t.Errorf("store pins: %d, want 1", n)
	}
	mustCode(t, "last pin of a shown look", put(), 422, "LOOK_NEEDS_PIECE")

	// The product editor lists its looks.
	r = c.editor.b.get("/v1/products/" + live + "/looks")
	if ls := r.arr("looks"); len(ls) != 1 || ls[0].(map[string]any)["id"] != id {
		t.Fatalf("looks of product: %s", r.body)
	}

	// Order: the list must hold exactly the live looks.
	list := c.viewer.b.get("/v1/looks")
	var order []string
	for _, l := range list.arr("looks") {
		order = append(order, l.(map[string]any)["id"].(string))
	}
	for i, j := 0, len(order)-1; i < j; i, j = i+1, j-1 {
		order[i], order[j] = order[j], order[i]
	}
	mustCode(t, "stale order", c.editor.b.put("/v1/looks/order", map[string]any{"ids": order[1:]}), 409, "STALE_ORDER")
	mustCode(t, "reorder", c.wrote("reorder looks", "look.reordered", c.editor.b.put("/v1/looks/order", map[string]any{"ids": order})), 204, "")

	// Hide it and the store view empties; delete it and the photo is free again.
	r = c.editor.b.call("PATCH", "/v1/looks/"+id, map[string]any{"visible": false})
	mustCode(t, "hide", c.wrote("hide look", "look.updated", r), 200, "")
	if c.inView("looks_v1", "id", id) != 0 {
		t.Fatalf("hidden look still in the store view")
	}
	mustCode(t, "viewer cannot delete", c.viewer.b.del("/v1/looks/"+id), 403, "")
	mustCode(t, "delete", c.wrote("delete look", "look.deleted", c.editor.b.del("/v1/looks/"+id)), 204, "")
	mustCode(t, "gone", c.viewer.b.get("/v1/looks/"+id), 404, "")
	if got := c.usages(photo); len(got) != 0 {
		t.Errorf("a deleted look keeps no photo usage: %v", got)
	}
}
