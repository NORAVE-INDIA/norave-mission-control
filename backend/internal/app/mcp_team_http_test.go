package app_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// Phase 18, F6c: the team board, the QR maker, the AI settings, system health, the store update queue, integrations
// and the audit log from the chat. A viewer reads and changes nothing; an editor works the board on cards they made
// or that are for them, each change at the version read; owners change AI bots and see the queue's list; keys and
// what changed in detail never leave their screens.
func TestMCPTeamHTTP(t *testing.T) {
	c := newCatEnv(t)
	e := c.e
	t.Cleanup(func() {
		if _, err := e.mig.Exec(context.Background(), `DELETE FROM admin.board_cards WHERE title LIKE $1`, e.prefix+"%"); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	oa, ea, va := newMCPApp(e), newMCPApp(e), newMCPApp(e)
	oa.connect(c.owner, true)
	ea.connect(c.editor, true)
	va.connect(c.viewer, true)
	if l := string(va.rpc(va.access, "tools/list", "", nil).body); !strings.Contains(l, `"name":"get_board"`) || strings.Contains(l, `"name":"save_board_card"`) ||
		strings.Contains(l, `"name":"set_ai_bot"`) || strings.Contains(l, `"name":"outbox_action"`) || strings.Contains(l, `"name":"get_audit"`) {
		t.Fatal("a viewer reads the board, changes nothing and does not read the audit log")
	}
	call := func(a *mcpApp, tool string, args map[string]any) string {
		t.Helper()
		out, isErr := a.call(a.access, tool, args)
		if isErr {
			t.Fatalf("%s: %s", tool, out)
		}
		return out
	}
	refused := func(a *mcpApp, tool string, args map[string]any, want string) {
		t.Helper()
		if out, isErr := a.call(a.access, tool, args); !isErr || !strings.Contains(out, want) {
			t.Fatalf("%s should be refused with %q: %v %s", tool, want, isErr, out)
		}
	}
	preview := func(a *mcpApp, tool string, args map[string]any, want string) string {
		t.Helper()
		prev := call(a, tool, args)
		if !strings.Contains(prev, want) || !strings.Contains(prev, "confirm_key") {
			t.Fatalf("%s preview, want %q: %s", tool, want, prev)
		}
		return between(prev, `"confirm_key":"`, `"`)
	}

	// The board: an editor adds a card, changes it at the version read, moves it and takes it off.
	title := c.name("MCP card")
	call(ea, "save_board_card", map[string]any{"fields": map[string]any{"title": title, "lane": "todo", "for_id": c.editor.id}})
	id := e.queryStr(`SELECT id::text FROM admin.board_cards WHERE title = $1`, title)
	ver := func() int { return e.queryInt(`SELECT version FROM admin.board_cards WHERE id = $1::uuid`, id) }
	refused(ea, "save_board_card", map[string]any{"id": id, "version": ver() + 1, "fields": map[string]any{"note": "x"}}, "Someone saved this since")
	refused(ea, "save_board_card", map[string]any{"id": id, "version": ver(), "fields": map[string]any{"lane": "done"}}, "move_board_card")
	call(ea, "save_board_card", map[string]any{"id": id, "version": ver(), "fields": map[string]any{"note": "Ask the maker"}})
	if e.queryStr(`SELECT title FROM admin.board_cards WHERE id = $1::uuid`, id) != title {
		t.Fatal("a change keeps what was not sent")
	}
	call(ea, "move_board_card", map[string]any{"id": id, "version": ver(), "lane": "doing"})
	if e.queryStr(`SELECT lane FROM admin.board_cards WHERE id = $1::uuid`, id) != "doing" {
		t.Fatal("the card did not move")
	}
	key := preview(ea, "remove_board_card", map[string]any{"id": id, "version": ver()}, "Take the card \\\""+title+"\\\" off the board")
	if out, isErr := ea.call(ea.access, "remove_board_card", map[string]any{"id": id, "version": ver(), "confirm_key": key}); isErr {
		t.Fatalf("remove_board_card: %s", out)
	}
	if !strings.Contains(call(va, "get_board", nil), `"cards"`) || strings.Contains(call(va, "get_board", nil), title) {
		t.Fatal("the removed card still shows on the board")
	}

	// QR: a link the person opens signed in; a page that is not the store's is refused.
	if l := call(va, "qr_link", map[string]any{"address": "/collections/hats"}); !strings.Contains(l, "/v1/tools/qr?address=%2Fcollections%2Fhats\\u0026format=png") {
		t.Fatalf("qr link: %s", l)
	}
	refused(va, "qr_link", map[string]any{"address": "javascript:alert(1)"}, "store path")

	// AI: everyone reads the bots; an owner switches one to how it already is, so nothing changes for the team.
	var bots struct {
		Items []struct {
			Key     string `json:"key"`
			Enabled bool   `json:"enabled"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(call(va, "get_ai_settings", map[string]any{"view": "bots"})), &bots); err != nil || len(bots.Items) == 0 {
		t.Fatalf("ai bots: %v %d", err, len(bots.Items))
	}
	b := bots.Items[0]
	refused(oa, "set_ai_bot", map[string]any{"key": b.Key}, "nothing to save")
	on := map[bool]string{true: "switch it on", false: "switch it off"}[b.Enabled]
	args := map[string]any{"key": b.Key, "enabled": b.Enabled}
	args["confirm_key"] = preview(oa, "set_ai_bot", args, "For the AI bot "+b.Key+": "+on)
	call(oa, "set_ai_bot", args)
	refused(oa, "set_ai_model", map[string]any{"purpose": "seo", "model": "x", "reset": true}, "not both")
	preview(oa, "set_ai_model", map[string]any{"purpose": "seo", "reset": true}, "back to the model chosen for it")

	// System, the queue and integrations.
	if s := call(va, "get_system", map[string]any{"view": "status"}); !strings.Contains(s, `"database"`) {
		t.Fatalf("system status: %s", s)
	}
	call(ea, "get_outbox", nil)
	refused(ea, "get_outbox", map[string]any{"page": 2}, "page and size go with a status")
	refused(ea, "get_outbox", map[string]any{"status": "dead"}, "")
	call(oa, "get_outbox", map[string]any{"status": "dead", "size": 10})
	preview(oa, "outbox_action", map[string]any{"action": "retry"}, "every failed store update")
	in := call(oa, "get_integrations", nil)
	if !strings.Contains(in, `"settings_saved"`) || !strings.Contains(in, `"payments"`) || strings.Contains(in, `"hint"`) || strings.Contains(in, `"value"`) {
		t.Fatalf("integrations show status only: %s", in)
	}

	// The audit log names the app a change came through and leaves what changed on its screen.
	log := call(oa, "get_audit", map[string]any{"entity": "board_card", "actor": c.editor.id, "size": 10})
	if !strings.Contains(log, `"via"`) || strings.Contains(log, `"before"`) || strings.Contains(log, `"after"`) || strings.Contains(log, `"ip"`) {
		t.Fatalf("audit: %s", log)
	}
}
