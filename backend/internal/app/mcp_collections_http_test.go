package app_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// Phase 18, F2b: an editor's app makes a collection, fills and reorders it, and publishes it only after a yes; then
// shares it by a private link and switches the link off the same way. A viewer's app reads but never changes.
func TestMCPCollectionsHTTP(t *testing.T) {
	c := newCatEnv(t)
	e := c.e
	ea := newMCPApp(e)
	ea.connect(c.editor, true)
	link := e.prefix + "MCP buyer"
	t.Cleanup(func() { // links are never deleted on screen; this run's go before the collections they share
		_, _ = e.mig.Exec(context.Background(), `DELETE FROM catalog.share_links WHERE name = $1`, link)
	})

	call := func(app *mcpApp, tool string, args map[string]any) string {
		t.Helper()
		out, isErr := app.call(app.access, tool, args)
		if isErr {
			t.Fatalf("%s: %s", tool, out)
		}
		return out
	}
	idOf := func(out string) string {
		t.Helper()
		var r struct {
			ID string `json:"id"`
		}
		if json.Unmarshal([]byte(out), &r) != nil || r.ID == "" {
			t.Fatalf("no id in %s", out)
		}
		return r.ID
	}
	yes := func(app *mcpApp, tool string, args map[string]any, want string) string {
		t.Helper()
		prev := call(app, tool, args)
		if !strings.Contains(prev, want) || !strings.Contains(prev, "confirm_key") {
			t.Fatalf("%s preview: %s", tool, prev)
		}
		args["confirm_key"] = between(prev, `"confirm_key":"`, `"`)
		return call(app, tool, args)
	}
	type collection struct {
		Collection struct {
			Version  int `json:"version"`
			Products []struct {
				ID string `json:"id"`
			} `json:"products"`
		} `json:"collection"`
	}
	read := func(id string) collection {
		t.Helper()
		var got collection
		raw := call(ea, "get_collection", map[string]any{"id": id, "include": []any{"changes"}})
		if json.Unmarshal([]byte(raw), &got) != nil {
			t.Fatalf("get_collection: %s", raw)
		}
		return got
	}

	hat := idOf(call(ea, "create_product", map[string]any{"name": e.prefix + "MCP hat", "sku_prefix": "TEST-" + strings.ToUpper(e.run) + "-MH"}))
	belt := idOf(call(ea, "create_product", map[string]any{"name": e.prefix + "MCP belt two", "sku_prefix": "TEST-" + strings.ToUpper(e.run) + "-MB"}))

	col := idOf(call(ea, "save_collection", map[string]any{"name": e.prefix + "MCP edit"}))
	saved := call(ea, "save_collection", map[string]any{"id": col, "version": 1, "changes": map[string]any{"description": "Pieces chosen for the season.", "cover_asset_id": c.image(71, "Hats on a shelf")}})
	if !strings.Contains(saved, "Pieces chosen for the season.") {
		t.Fatalf("save_collection change: %s", saved)
	}
	call(ea, "set_collection_products", map[string]any{"id": col, "product_ids": []any{hat, belt}})
	call(ea, "set_collection_products", map[string]any{"id": col, "product_ids": []any{belt, hat}}) // the reorder
	got := read(col)
	if len(got.Collection.Products) != 2 || got.Collection.Products[0].ID != belt {
		t.Fatalf("the collection's new order: %+v", got)
	}

	// Publish asks first and changes nothing until the yes.
	pub := map[string]any{"kind": "collection", "id": col, "version": got.Collection.Version, "note": "From the chat"}
	status := `SELECT status FROM catalog.collections WHERE id = $1`
	prev := call(ea, "publish", pub)
	if !strings.Contains(prev, "the collection, "+e.prefix+"MCP edit") || e.queryStr(status, col) != "draft" {
		t.Fatalf("publish preview: %s", prev)
	}
	pub["confirm_key"] = between(prev, `"confirm_key":"`, `"`)
	call(ea, "publish", pub)
	if e.queryStr(status, col) != "active" {
		t.Fatal("the collection is live after the yes")
	}

	// A private link for the collection, then switched off.
	share := idOf(yes(ea, "save_share_link", map[string]any{"name": link, "kind": "collection", "collection_id": col, "gate": true, "ends_at": "2027-01-15"},
		"visitors who give their email, 15 Jan 2027, 11:59 PM IST"))
	// A change of name alone keeps the email ask and the end date.
	yes(ea, "save_share_link", map[string]any{"id": share, "name": link}, "visitors who give their email, 15 Jan 2027, 11:59 PM IST")
	yes(ea, "set_share_link_active", map[string]any{"id": share, "active": false}, "stops working at once")
	if e.queryStr(`SELECT active::text FROM catalog.share_links WHERE id = $1`, share) != "false" {
		t.Fatal("the link is off")
	}

	// A viewer's app reads collections but sees no tool that changes them.
	va := newMCPApp(e)
	va.connect(c.viewer, false)
	list := string(va.rpc(va.access, "tools/list", "", nil).body)
	for _, name := range []string{"save_collection", "set_collection_products", "reorder", "save_share_link", "update_trending", "save_look"} {
		if strings.Contains(list, `"name":"`+name+`"`) {
			t.Errorf("a viewer's app sees %s", name)
		}
	}
	if out := call(va, "list_collections", map[string]any{"q": e.prefix + "MCP edit"}); !strings.Contains(out, col) {
		t.Fatalf("a viewer lists collections: %s", out)
	}

	// Off the store again, so cleanup can remove it.
	yes(ea, "unpublish", map[string]any{"kind": "collection", "id": col, "version": read(col).Collection.Version}, "shoppers stop seeing it")
}
