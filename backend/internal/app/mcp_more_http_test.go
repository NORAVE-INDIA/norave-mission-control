package app_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// Phase 18, F2a and F2b: every remaining tool through an owner's app on the development database, each change made
// for real and checked: products and sizes, prices, codes, sub-brands, Amazon, the status moves and versions, the
// home page rails, the lookbook, store order, collections from publish to the bin, and share link openings.
func TestMCPEveryCatalogToolHTTP(t *testing.T) {
	c := newCatEnv(t)
	e := c.e
	oa := newMCPApp(e)
	oa.connect(c.owner, true)
	like := e.prefix + "%"
	code := "MCPX" + strings.ToUpper(e.run)
	t.Cleanup(func() { // rows the general catalog cleanup does not know, removed before it runs
		ctx := context.Background()
		for _, q := range []string{
			`DELETE FROM catalog.looks WHERE title LIKE $1`,
			`DELETE FROM catalog.share_links WHERE name LIKE $1`,
			`DELETE FROM catalog.trending WHERE product_id IN (SELECT id FROM catalog.products WHERE name LIKE $1)`,
			`DELETE FROM catalog.clothing_rail WHERE product_id IN (SELECT id FROM catalog.products WHERE name LIKE $1)`,
		} {
			_, _ = e.mig.Exec(ctx, q, like)
		}
		_, _ = e.mig.Exec(ctx, `DELETE FROM catalog.discount_codes WHERE code = $1`, code)
	})

	call := func(tool string, args map[string]any) string {
		t.Helper()
		out, isErr := oa.call(oa.access, tool, args)
		if isErr {
			t.Fatalf("%s: %s", tool, out)
		}
		return out
	}
	yes := func(tool string, args map[string]any, want string) string {
		t.Helper()
		prev := call(tool, args)
		if !strings.Contains(prev, want) || !strings.Contains(prev, "confirm_key") {
			t.Fatalf("%s preview, want %q: %s", tool, want, prev)
		}
		args["confirm_key"] = between(prev, `"confirm_key":"`, `"`)
		return call(tool, args)
	}
	field := func(out string, path ...string) any {
		t.Helper()
		var v any
		if err := json.Unmarshal([]byte(out), &v); err != nil {
			t.Fatalf("not JSON: %s", out)
		}
		for _, k := range path {
			m, _ := v.(map[string]any)
			v = m[k]
		}
		return v
	}
	num := func(out string, path ...string) int { f, _ := field(out, path...).(float64); return int(f) }
	ids := func(out, list, key string) []any { // the ids of a list in the order it came
		var got []any
		items, _ := field(out, list).([]any)
		for _, it := range items {
			got = append(got, it.(map[string]any)[key])
		}
		return got
	}
	productVersion := func(id string) int { return num(call("get_product", map[string]any{"id": id}), "product", "version") }
	productText := func(id, key string) string {
		s, _ := field(call("get_product", map[string]any{"id": id}), "product", key).(string)
		return s
	}

	// Products and sizes.
	p, vids := c.readyProduct("mcpx")
	if out := call("list_products", map[string]any{"q": e.prefix + "mcpx", "size": 10}); !strings.Contains(out, p) {
		t.Fatalf("list_products: %s", out)
	}
	if out := call("duplicate_product", map[string]any{"id": p}); !strings.Contains(out, `"id"`) {
		t.Fatalf("duplicate_product: %s", out)
	}
	call("update_sizes", map[string]any{"id": p, "action": "order", "ids": []any{vids[1], vids[0]}})
	call("update_sizes", map[string]any{"id": p, "action": "set", "size_id": vids[0], "low_stock_threshold": 3})
	if n := e.queryInt(`SELECT low_stock_threshold FROM catalog.variants WHERE id = $1`, vids[0]); n != 3 {
		t.Fatalf("low stock line: %d", n)
	}
	// Selling a size asks first, and a size already sold is said plainly.
	yes("set_size_selling", map[string]any{"id": p, "size_id": vids[1], "sell": false}, "Stop selling")
	if st := e.queryStr(`SELECT status FROM catalog.variants WHERE id = $1`, vids[1]); st != "archived" {
		t.Fatalf("the size is still sold: %s", st)
	}
	yes("set_size_selling", map[string]any{"id": p, "size_id": vids[1], "sell": true}, "Sell")
	if out, isErr := oa.call(oa.access, "set_size_selling", map[string]any{"id": p, "size_id": vids[1], "sell": true}); !isErr || !strings.Contains(out, "already is sold") {
		t.Fatalf("selling a size already sold: %s", out)
	}

	// A sale, then ended at once.
	yes("schedule_price", map[string]any{"product_id": p, "size_ids": []any{vids[0]}, "kind": "sale", "price_rupees": 999, "ends_at": "2027-01-15"}, "₹999")
	saleID := ""
	prices, _ := field(call("get_product", map[string]any{"id": p, "include": []any{"prices"}}), "prices", vids[0], "items").([]any)
	for _, it := range prices {
		if m := it.(map[string]any); m["kind"] == "sale" {
			saleID, _ = m["id"].(string)
		}
	}
	if saleID == "" {
		t.Fatal("the sale is in the price history")
	}
	yes("end_price", map[string]any{"product_id": p, "size_id": vids[0], "price_id": saleID, "how": "end_sale_now"}, "at ₹999 now")

	// Status moves and versions on a product.
	yes("publish", map[string]any{"kind": "product", "id": p, "version": productVersion(p), "note": "From the chat"}, "go live")
	// A restore previewed before someone saves never overwrites that save.
	stale := map[string]any{"kind": "product", "id": p, "version": 1, "current_version": productVersion(p)}
	stale["confirm_key"] = between(call("restore_version", stale), `"confirm_key":"`, `"`)
	call("update_product", map[string]any{"id": p, "version": productVersion(p), "changes": map[string]any{"fit_note": "Runs a little small."}})
	if out, isErr := oa.call(oa.access, "restore_version", stale); !isErr || productText(p, "fit_note") != "Runs a little small." {
		t.Fatalf("a restore previewed before a save overwrote it: %s", out)
	}
	yes("discard_changes", map[string]any{"kind": "product", "id": p}, "lost")
	if productText(p, "fit_note") == "Runs a little small." {
		t.Fatal("discard_changes threw away the draft")
	}
	if out, isErr := oa.call(oa.access, "restore_version", map[string]any{"kind": "product", "id": p, "version": 1, "current_version": productVersion(p) - 1}); !isErr || !strings.Contains(out, "changed since it was read") {
		t.Fatalf("restoring over a version read before a change: %s", out)
	}
	yes("restore_version", map[string]any{"kind": "product", "id": p, "version": 1, "current_version": productVersion(p)}, "version 1")
	yes("discard_changes", map[string]any{"kind": "product", "id": p}, "lost")
	yes("unpublish", map[string]any{"kind": "product", "id": p, "version": productVersion(p)}, "stop seeing")
	yes("archive", map[string]any{"kind": "product", "id": p, "version": productVersion(p)}, "everyday lists")
	yes("unarchive", map[string]any{"kind": "product", "id": p, "version": productVersion(p)}, "draft")
	if s := e.queryStr(`SELECT status FROM catalog.products WHERE id = $1`, p); s != "draft" {
		t.Fatalf("after unarchive the product is %s", s)
	}

	// Codes, charts, sub-brands.
	disc := map[string]any{"discount": map[string]any{"code": code, "kind": "percent", "value": 5, "applies_to": "all", "max_per_person": 1}}
	codeID, _ := field(yes("save_discount", disc, code), "id").(string)
	if out := call("get_discounts", map[string]any{}); !strings.Contains(out, code) {
		t.Fatalf("get_discounts: %s", out)
	}
	yes("set_discount_active", map[string]any{"id": codeID, "active": false}, "stops working")
	if on := e.queryStr(`SELECT active::text FROM catalog.discount_codes WHERE id = $1`, codeID); on != "false" {
		t.Fatal("the code is off")
	}
	call("get_size_charts", map[string]any{})
	brand, _ := field(yes("save_sub_brand", map[string]any{"name": e.prefix + "MCP line"}, "Make the sub-brand"), "id").(string)
	if out := call("get_sub_brands", map[string]any{}); !strings.Contains(out, brand) {
		t.Fatalf("get_sub_brands: %s", out)
	}
	yes("delete", map[string]any{"kind": "sub_brand", "id": brand}, "cannot be picked again")

	// Amazon: read, link a size, and a check run (refused in plain words when there is no listings report).
	call("amazon_check", map[string]any{"part": "summary"})
	call("set_amazon_sku", map[string]any{"size_id": vids[0], "amazon_sku": "TEST-AMZ-" + strings.ToUpper(e.run)})
	call("set_amazon_sku", map[string]any{"size_id": vids[0], "amazon_sku": ""})
	if out, isErr := oa.call(oa.access, "run_amazon_check", map[string]any{}); isErr && strings.Contains(out, "on our side") {
		t.Fatalf("run_amazon_check: %s", out)
	}

	// The trending rail: a draft product added, the list put back in its own order, settings saved as they are,
	// then the product taken off. Shoppers never see a draft on the rail.
	rail, _ := field(call("get_rails", map[string]any{}), "rail").(map[string]any)
	yes("update_trending", map[string]any{"action": "add", "product_ids": []any{p}}, "mcpx hat")
	yes("reorder", map[string]any{"kind": "trending", "ids": ids(call("get_rails", map[string]any{}), "items", "product_id")}, "the trending rail")
	yes("update_trending", map[string]any{"action": "rail", "enabled": rail["enabled"], "eyebrow": rail["eyebrow"], "heading": rail["heading"]}, "trending rail")
	yes("update_trending", map[string]any{"action": "style", "style": rail["style"]}, "rail")
	yes("update_trending", map[string]any{"action": "remove", "product_id": p}, "off the trending rail")
	if e.queryInt(`SELECT count(*) FROM catalog.trending WHERE product_id = $1`, p) != 0 {
		t.Fatal("the product left the trending rail")
	}

	// The clothing rail, the same way, with a picture and what it shows.
	front := e.addImage(c.editor.b, "mcp-front-"+e.run+".png", "image/png", cutoutPNG(t, 81, c.runWidth()+700, 1300), "A felt hat cut out from the front").str("id")
	yes("update_clothing_rail", map[string]any{"action": "add", "product_ids": []any{p}}, "clothing rail")
	yes("update_clothing_rail", map[string]any{"action": "pictures", "product_id": p, "hang": "hanger", "front": front}, "pictures")
	if e.queryStr(`SELECT front_asset_id::text FROM catalog.clothing_rail WHERE product_id = $1`, p) != front {
		t.Fatal("the front picture is saved")
	}
	yes("update_clothing_rail", map[string]any{"action": "show", "product_id": p, "show": "pictures"}, "its pictures")
	yes("reorder", map[string]any{"kind": "clothing_rail", "ids": ids(call("get_rails", map[string]any{}), "clothing", "product_id")}, "the clothing rail")
	yes("update_clothing_rail", map[string]any{"action": "remove", "product_id": p}, "off the clothing rail")

	// The lookbook: a look from a photo, a product tagged on it, hidden, kept in order, then deleted.
	look, _ := field(yes("save_look", map[string]any{"asset_id": c.lookPhoto(82, "A rider in a felt hat"), "title": e.prefix + "MCP look"}, "Add a look"), "id").(string)
	yes("set_look_pins", map[string]any{"id": look, "pins": []any{map[string]any{"product_id": p, "x": 0.5, "y": 0.4}}}, "mcpx hat")
	if pins, _ := field(call("get_looks", map[string]any{"id": look}), "pins").([]any); len(pins) != 1 {
		t.Fatalf("pins on the look: %d", len(pins))
	}
	yes("save_look", map[string]any{"id": look, "visible": false}, "hidden from shoppers")
	yes("reorder", map[string]any{"kind": "looks", "ids": ids(call("get_looks", map[string]any{}), "looks", "id")}, "the looks")
	yes("delete", map[string]any{"kind": "look", "id": look}, "leaves the lookbook")
	if e.queryInt(`SELECT count(*) FROM catalog.looks WHERE id = $1 AND deleted_at IS NOT NULL`, look) != 1 {
		t.Fatal("the look is deleted")
	}

	// A whole scene for the women's side, its line and one closer photo, then deleted.
	wide := func(seed int, name string) string {
		return e.addImage(c.editor.b, name+"-"+e.run+".png", "image/png", pngBytes(t, seed, 1000+c.runWidth(), 1300), "A walk at dusk").str("id")
	}
	scene, _ := field(yes("save_look", map[string]any{"asset_id": wide(84, "mcp-scene"), "kind": "scene", "side": "women", "title": e.prefix + "MCP scene"}, "Add a look"), "id").(string)
	yes("save_look", map[string]any{"id": scene, "line": "Ten minutes of light.", "focus_x": 60}, "Ten minutes of light")
	yes("set_look_photos", map[string]any{"id": scene, "photos": []any{map[string]any{"asset_id": wide(85, "mcp-shot"), "focus_y": 30}}}, "one closer photo")
	if shots, _ := field(call("get_looks", map[string]any{"id": scene}), "shots").([]any); len(shots) != 1 {
		t.Fatalf("closer photos on the scene: %d", len(shots))
	}
	yes("delete", map[string]any{"kind": "look", "id": scene}, "leaves the lookbook")

	// A collection published twice, an old version brought back and thrown away, store order kept, then to the bin
	// and back.
	col, _ := field(call("save_collection", map[string]any{"name": e.prefix + "MCP more"}), "id").(string)
	call("save_collection", map[string]any{"id": col, "version": 1, "changes": map[string]any{"description": "First words.", "cover_asset_id": c.image(83, "Belts on a table")}})
	call("set_collection_products", map[string]any{"id": col, "product_ids": []any{p}})
	colVersion := func() int { return num(call("get_collection", map[string]any{"id": col}), "collection", "version") }
	yes("publish", map[string]any{"kind": "collection", "id": col, "version": colVersion(), "note": "First"}, "go live")
	call("save_collection", map[string]any{"id": col, "version": colVersion(), "changes": map[string]any{"description": "Second words."}})
	yes("publish", map[string]any{"kind": "collection", "id": col, "version": colVersion(), "note": "Second"}, "go live")
	if out := call("get_collection", map[string]any{"id": col, "include": []any{"versions"}}); !strings.Contains(out, "Second") {
		t.Fatalf("collection versions: %s", out)
	}
	yes("restore_version", map[string]any{"kind": "collection", "id": col, "version": 1, "current_version": colVersion()}, "version 1 of "+e.prefix+"MCP more")
	if out := call("get_collection", map[string]any{"id": col}); !strings.Contains(out, "First words.") {
		t.Fatalf("version 1 is the draft: %s", out)
	}
	yes("discard_changes", map[string]any{"kind": "collection", "id": col}, "lost")
	yes("reorder", map[string]any{"kind": "collections", "ids": ids(call("list_collections", map[string]any{"size": 100}), "items", "id")}, "the collections")
	yes("archive", map[string]any{"kind": "collection", "id": col, "version": colVersion()}, "everyday lists")
	yes("unarchive", map[string]any{"kind": "collection", "id": col, "version": colVersion()}, "draft")
	yes("delete", map[string]any{"kind": "collection", "id": col}, "bin")
	if out := call("list_collections", map[string]any{"trash": true, "q": e.prefix + "MCP more"}); !strings.Contains(out, col) {
		t.Fatalf("the collection is in the bin: %s", out)
	}
	yes("restore_deleted", map[string]any{"kind": "collection", "id": col}, "comes back")

	// Share links: a lookbook link, its openings (none yet), read back.
	link, _ := field(yes("save_share_link", map[string]any{"name": e.prefix + "MCP press", "kind": "lookbook"}, "the lookbook"), "id").(string)
	if out := call("get_share_links", map[string]any{}); !strings.Contains(out, link) {
		t.Fatalf("get_share_links: %s", out)
	}
	if out := call("get_share_links", map[string]any{"id": link, "openings": true}); !strings.Contains(out, `"items":[]`) {
		t.Fatalf("openings of a new link: %s", out)
	}
}
