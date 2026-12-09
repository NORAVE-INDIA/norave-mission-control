package app_test

import (
	"strings"
	"testing"
)

// Opening and closing the store from a connected app (owner, 9 Dec 2026): owners only, closing needs the person's
// headline and message, nothing else waiting in the draft goes live with it, and no other tool opens or closes it.
func TestMCPStoreModeHTTP(t *testing.T) {
	e := newEnv(t)
	e.snapshotSite()
	owner, admin, editor := e.join("owner"), e.join("admin"), e.join("editor")
	latest := func() int {
		return e.queryInt(`SELECT coalesce(max(version), 0) FROM content.site_versions WHERE status <> 'draft'`)
	}

	// Admins and editors never see the tool, a call is refused, and update_site refuses the mode part.
	for _, p := range []*person{admin, editor} {
		pa := newMCPApp(e)
		pa.connect(p, true)
		if list := pa.rpc(pa.access, "tools/list", "", nil); strings.Contains(string(list.body), `"name":"set_store_mode"`) {
			t.Errorf("%s sees set_store_mode", p.role)
		}
		if out := string(pa.rpc(pa.access, "tools/call", "set_store_mode", map[string]any{"name": "set_store_mode", "arguments": map[string]any{"state": "open"}}).body); !strings.Contains(out, "unknown tool") {
			t.Errorf("%s may call set_store_mode: %s", p.role, out)
		}
		if out, isErr := pa.call(pa.access, "update_site", map[string]any{"part": "mode", "value": map[string]any{"state": "maintenance", "title": "Closed", "body": "Soon."}}); !isErr || !strings.Contains(out, "only owners can use") {
			t.Errorf("update_site part mode for %s: %s", p.role, out)
		}
	}

	a := newMCPApp(e)
	a.connect(owner, true)
	// Closing without the person's words asks for them, before any preview.
	if out, isErr := a.call(a.access, "set_store_mode", map[string]any{"state": "maintenance", "title": "Back soon"}); !isErr || !strings.Contains(out, "ask which headline and message") {
		t.Fatalf("closing without a message: %s", out)
	}

	// Another change waiting in the draft refuses, so it never goes live by surprise.
	ea := newMCPApp(e)
	ea.connect(editor, true)
	if out, isErr := ea.call(ea.access, "save_page", map[string]any{"slug": "mcp-mode-" + e.run, "title": "Waiting page"}); isErr {
		t.Fatalf("save_page: %s", out)
	}
	closeArgs := map[string]any{"state": "maintenance", "title": "The house is being refined.", "body": "The doors open again shortly."}
	if out, isErr := a.call(a.access, "set_store_mode", closeArgs); !isErr || !strings.Contains(out, "other unpublished changes") {
		t.Fatalf("a waiting draft change: %s", out)
	}
	if r := owner.b.del("/v1/site/draft"); r.code >= 300 {
		t.Fatalf("discard the draft: %d %s", r.code, r.body)
	}

	// The owner previews, then confirms: the store closes and is published once, with no draft left.
	before := latest()
	prev, isErr := a.call(a.access, "set_store_mode", closeArgs)
	if isErr || !strings.Contains(prev, "back shortly page") || !strings.Contains(prev, "The house is being refined.") || !strings.Contains(prev, "Development") {
		t.Fatalf("preview: %s", prev)
	}
	if latest() != before {
		t.Fatal("a preview changes nothing")
	}
	closeArgs["confirm_key"] = between(prev, `"confirm_key":"`, `"`)
	if out, isErr := a.call(a.access, "set_store_mode", closeArgs); isErr || !strings.Contains(out, `"store":"closed"`) {
		t.Fatalf("close: %s", out)
	}
	if latest() <= before {
		t.Fatal("closing publishes a new version")
	}
	site := owner.b.get("/v1/site")
	mode, _ := site.json["mode"].(map[string]any)
	if mode["state"] != "maintenance" || mode["body"] != "The doors open again shortly." || site.json["draft_revision"] != nil {
		t.Fatalf("closed with the words and no draft left: %v %v", mode, site.json["draft_revision"])
	}
	delete(closeArgs, "confirm_key")
	if out, isErr := a.call(a.access, "set_store_mode", closeArgs); !isErr || !strings.Contains(out, "already") {
		t.Fatalf("closing a closed store: %s", out)
	}

	// An editor's publish that would open the store is refused (the screen still saves the draft).
	if r := editor.b.put("/v1/site/draft", map[string]any{"revision": nil, "mode": map[string]any{"state": "open", "title": mode["title"], "body": mode["body"]}}); r.code >= 300 {
		t.Fatalf("editor saves the mode draft: %d %s", r.code, r.body)
	}
	if out, isErr := ea.call(ea.access, "publish_site", map[string]any{"note": "Open it"}); !isErr || !strings.Contains(out, "owners only") {
		t.Fatalf("an editor publishing a mode change: %s", out)
	}

	// The owner opens it again, over that draft; the closed page's words are kept for next time.
	open, isErr := a.call(a.access, "set_store_mode", map[string]any{"state": "open"})
	if isErr || !strings.Contains(open, "whole store again") {
		t.Fatalf("open preview: %s", open)
	}
	if out, isErr := a.call(a.access, "set_store_mode", map[string]any{"state": "open", "confirm_key": between(open, `"confirm_key":"`, `"`)}); isErr || !strings.Contains(out, `"store":"open"`) {
		t.Fatalf("open: %s", out)
	}
	if mode, _ = owner.b.get("/v1/site").json["mode"].(map[string]any); mode["state"] != "open" || mode["title"] != "The house is being refined." {
		t.Fatalf("open, words kept: %v", mode)
	}

	// A confirm box that came back without a yes (declined, maybe by an app that cannot show it, or closed) asks in
	// the conversation instead, and nothing changes until the key comes back.
	soon := map[string]any{"state": "coming_soon", "title": "Soon.", "body": "Soon."}
	box := a.rpcCaps(a.access, "set_store_mode", map[string]any{"arguments": soon})
	result, _ := box.json["result"].(map[string]any)
	state, _ := result["requestState"].(string)
	if state == "" {
		t.Fatalf("confirm box: %s", box.body)
	}
	answer := func(action string) string {
		return string(a.rpcCaps(a.access, "set_store_mode", map[string]any{"arguments": soon, "requestState": state,
			"inputResponses": map[string]any{"confirm": map[string]any{"action": action}}}).body)
	}
	if out := answer("decline"); !strings.Contains(out, "confirm_key") || !strings.Contains(out, "opening soon page") {
		t.Fatalf("a declined box asks in the conversation: %s", out)
	}
	if out := answer("cancel"); !strings.Contains(out, "confirm_key") || !strings.Contains(out, "opening soon page") {
		t.Fatalf("a closed box asks in the conversation: %s", out)
	}
	if mode, _ = owner.b.get("/v1/site").json["mode"].(map[string]any); mode["state"] != "open" {
		t.Fatalf("nothing changed without a yes: %v", mode)
	}
}
