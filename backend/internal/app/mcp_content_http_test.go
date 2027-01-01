package app_test

import (
	"strings"
	"testing"
)

// Phase 18, F1b: an editor's app saves a page into the draft and publishes it only after the person said yes, by the
// preview's one time key or by their app's own confirm box; a key works once, for the same inputs, and a repeated
// confirm answers the first result. A Look only app never sees a change tool.
func TestMCPStoreContentHTTP(t *testing.T) {
	e := newEnv(t)
	e.snapshotSite()
	editor, viewer := e.join("editor"), e.join("viewer")
	a := newMCPApp(e)
	a.connect(editor, true)

	slug := "mcp-test-" + e.run
	saved, isErr := a.call(a.access, "save_page", map[string]any{"slug": slug, "title": "MCP test page", "seo_description": "A page written from a connected app.",
		"sections": []any{map[string]any{"type": "text", "heading": "Made by an app", "body": "Words saved through the connection."}}})
	if isErr || !strings.Contains(saved, "draft_revision") {
		t.Fatalf("save_page: %s", saved)
	}
	page, _ := a.call(a.access, "get_site", map[string]any{"part": "page", "slug": slug})
	if !strings.Contains(page, "MCP test page") || !strings.Contains(page, `"id":"p_`) {
		t.Fatalf("the page is in the draft: %s", page)
	}

	// The first call only previews, with a key; nothing is published.
	before := e.queryInt(`SELECT count(*) FROM content.site_versions WHERE status = 'published'`)
	prev, _ := a.call(a.access, "publish_site", map[string]any{"note": "MCP test"})
	if !strings.Contains(prev, "confirm_key") || !strings.Contains(prev, "Publish the site") || !strings.Contains(prev, "Development") {
		t.Fatalf("preview: %s", prev)
	}
	key := between(prev, `"confirm_key":"`, `"`)
	if e.queryInt(`SELECT count(*) FROM content.site_versions WHERE status = 'published'`) != before {
		t.Fatal("a preview changes nothing")
	}
	// Other inputs with the same key are refused; the right ones publish once.
	if out, isErr := a.call(a.access, "publish_site", map[string]any{"note": "other", "confirm_key": key}); !isErr || !strings.Contains(out, "not valid") {
		t.Fatalf("the key is bound to its inputs: %s", out)
	}
	done, isErr := a.call(a.access, "publish_site", map[string]any{"note": "MCP test", "confirm_key": key})
	if isErr {
		t.Fatalf("publish: %s", done)
	}
	again, isErr := a.call(a.access, "publish_site", map[string]any{"note": "MCP test", "confirm_key": key})
	if isErr || again != done {
		t.Fatalf("a repeated confirm answers the first result: %s / %s", again, done)
	}
	// A change refused before anything changed gives its key back: once there is something to publish, the same yes
	// runs, without a new preview.
	nothing, _ := a.call(a.access, "publish_site", map[string]any{"note": "Second"})
	key2 := between(nothing, `"confirm_key":"`, `"`)
	if out, isErr := a.call(a.access, "publish_site", map[string]any{"note": "Second", "confirm_key": key2}); !isErr || !strings.Contains(out, "no draft to publish") {
		t.Fatalf("publishing with nothing to publish: %v %s", isErr, out)
	}
	if out, isErr := a.call(a.access, "save_page", map[string]any{"slug": slug, "title": "MCP test page, again"}); isErr {
		t.Fatalf("save_page again: %s", out)
	}
	if out, isErr := a.call(a.access, "publish_site", map[string]any{"note": "Second", "confirm_key": key2}); isErr || !strings.Contains(out, "live_version") {
		t.Fatalf("the refused key did not come back: %v %s", isErr, out)
	}

	if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE via = 'Claude Test' AND actor_id = $1 AND action <> 'mcp.tool_used'`, editor.id); n < 2 {
		t.Fatalf("the route's own audit rows say which app: %d", n)
	}

	// An app with a confirm box gets an "input required" answer, and only an accept runs the change.
	box := a.rpcCaps(a.access, "discard_site_draft", nil)
	result, _ := box.json["result"].(map[string]any)
	state, _ := result["requestState"].(string)
	if result["resultType"] != "input_required" || state == "" || !strings.Contains(string(box.body), "Throw away the site") {
		t.Fatalf("confirm box: %s", box.body)
	}
	declined := a.rpcCaps(a.access, "discard_site_draft", map[string]any{"requestState": state,
		"inputResponses": map[string]any{"confirm": map[string]any{"action": "decline"}}})
	if !strings.Contains(string(declined.body), "confirm_key") || !strings.Contains(string(declined.body), "Nothing changed yet") {
		t.Fatalf("a decline changes nothing and asks in the conversation: %s", declined.body)
	}

	// Look only: no change tool is listed, and the viewer has no change tools at all.
	va := newMCPApp(e)
	va.connect(viewer, false)
	list := va.rpc(va.access, "tools/list", "", nil)
	for _, name := range []string{"save_page", "publish_site", "update_site", "discard_site_draft"} {
		if strings.Contains(string(list.body), `"name":"`+name+`"`) {
			t.Errorf("a Look only app sees %s", name)
		}
	}
}

func between(s, start, end string) string {
	i := strings.Index(s, start)
	if i < 0 {
		return ""
	}
	s = s[i+len(start):]
	if j := strings.Index(s, end); j >= 0 {
		return s[:j]
	}
	return s
}

// An owner turns asking off for their own app, with a fresh code: everyday changes then run on the first call, a
// change outside them still asks, and nobody else can turn it off.
func TestMCPAskFirstHTTP(t *testing.T) {
	e := newEnv(t)
	e.snapshotSite()
	owner, editor := e.join("owner"), e.join("editor")
	a, b := newMCPApp(e), newMCPApp(e)
	a.connect(owner, true)
	b.connect(editor, true)
	idOf := func(p *person) string {
		return p.b.get("/v1/mcp/connections").json["items"].([]any)[0].(map[string]any)["id"].(string)
	}
	path := "/v1/mcp/connections/" + idOf(owner) + "/ask-first"
	off := map[string]any{"ask_first": false}

	mustCode(t, "without a fresh code", e.signIn(owner).put(path, off), 403, "STEP_UP_REQUIRED")
	e.stepUp(editor, editor.b)
	mustCode(t, "an editor", editor.b.put("/v1/mcp/connections/"+idOf(editor)+"/ask-first", off), 403, "FORBIDDEN")
	e.stepUp(owner, owner.b)
	mustCode(t, "an owner for someone else's app", owner.b.put("/v1/mcp/connections/"+idOf(editor)+"/ask-first", off), 404, "NOT_FOUND")
	mustCode(t, "no answer", owner.b.put(path, map[string]any{}), 400, "BAD_REQUEST")
	mustCode(t, "an owner", owner.b.put(path, off), 200, "")

	save := func() {
		if out, isErr := a.call(a.access, "save_page", map[string]any{"slug": "ask-" + e.run, "title": "Ask first page", "seo_description": "A page written from a connected app.",
			"sections": []any{map[string]any{"type": "text", "heading": "Made by an app", "body": "Words saved through the connection."}}}); isErr {
			t.Fatalf("save_page: %s", out)
		}
	}
	save()
	if out, isErr := a.call(a.access, "publish_site", map[string]any{"note": "At once"}); isErr || strings.Contains(out, "confirm_key") || !strings.Contains(out, "live_version") {
		t.Fatalf("an everyday change runs at once: %v %s", isErr, out)
	}
	if out, _ := a.call(a.access, "set_store_mode", map[string]any{"state": "maintenance", "title": "Back soon", "body": "We are closed for a short while."}); !strings.Contains(out, "confirm_key") {
		t.Fatalf("closing the store always asks: %s", out)
	}
	mustCode(t, "back on", owner.b.put(path, map[string]any{"ask_first": true}), 200, "")
	if out, _ := a.call(a.access, "publish_site", map[string]any{"note": "Asks"}); !strings.Contains(out, "confirm_key") {
		t.Fatalf("asking again: %s", out)
	}
}
