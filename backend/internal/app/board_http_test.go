package app_test

import (
	"context"
	"net/url"
	"testing"
)

// Phase 12e: the team board. An editor adds a card for operations, with a due day and a Mission Control link (another
// site is refused); operations gets a quiet dot and moves it; finance, neither maker nor holder, is refused; a move over
// an old version is refused; a viewer reads but adds nothing; the owner removes it; search finds it by a close spelling.
func TestBoardHTTP(t *testing.T) {
	c := newCatEnv(t)
	title := c.name("Call the tannery about belts")
	t.Cleanup(func() {
		if _, err := c.e.mig.Exec(context.Background(), `DELETE FROM admin.board_cards WHERE title LIKE $1`, c.e.prefix+"%"); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	card := func(b *resp, title string) map[string]any {
		for _, x := range b.arr("cards") {
			if m := x.(map[string]any); m["title"] == title {
				return m
			}
		}
		return nil
	}

	if r := c.editor.b.post("/v1/board/cards", map[string]any{"version": 0, "title": title, "for_id": c.ops.id, "link": "javascript:alert(1)"}); r.code != 422 || r.field("link") == "" {
		t.Errorf("a link that leaves Mission Control is refused: %d %s", r.code, r.body)
	}
	made := c.editor.b.post("/v1/board/cards", map[string]any{"version": 0, "title": title, "note": "Ask about the 34s", "for_id": c.ops.id,
		"due_on": c.day(-1), "link": "http://localhost:3200/purchase-orders?view=low"})
	mustCode(t, "an editor adds a card", made, 201, "")
	k := card(made, title)
	if k == nil || k["for_name"] == "" || k["lane"] != "todo" || k["late"] != true || k["link"] != "/purchase-orders?view=low" || k["can_change"] != true {
		t.Fatalf("the card: %v", k)
	}
	id := k["id"].(string)

	// The person it is for gets a quiet dot (they joined before it was given); the maker does not.
	c.e.exec(`UPDATE admin.staff_users SET created_at = now() - interval '10 days' WHERE id = ANY($1::uuid[])`, []string{c.ops.id, c.editor.id})
	dot := func(p *person) bool {
		for _, it := range p.b.get("/v1/news").arr("items") {
			if m := it.(map[string]any); m["kind"] == "task_assigned" && m["row"] == id {
				return true
			}
		}
		return false
	}
	if !dot(c.ops) || dot(c.editor) {
		t.Errorf("the dot: for operations %v, for the editor who made it %v", dot(c.ops), dot(c.editor))
	}

	// Finance did not make it and it is not for them.
	fin := c.finance.b.get("/v1/board")
	if f := card(fin, title); f == nil || f["can_change"] != false {
		t.Errorf("finance reads it and may not change it: %v", f)
	}
	mustCode(t, "finance may not move it", c.finance.b.post("/v1/board/cards/"+id+"/move", map[string]any{"version": 1, "lane": "doing"}), 403, "NOT_YOURS")

	moved := c.ops.b.post("/v1/board/cards/"+id+"/move", map[string]any{"version": 1, "lane": "doing"})
	mustCode(t, "operations move their card", moved, 200, "")
	if m := card(moved, title); m["lane"] != "doing" || m["version"] != 2.0 {
		t.Errorf("moved: %v", m)
	}
	mustCode(t, "an old version", c.editor.b.post("/v1/board/cards/"+id+"/move", map[string]any{"version": 1, "lane": "done"}), 409, "STALE_VERSION")

	// A viewer reads the board and adds nothing.
	v := c.viewer.b.get("/v1/board")
	if v.code != 200 || v.json["can_add"] != false || card(v, title) == nil {
		t.Errorf("a viewer reads the board: %d %v", v.code, v.json["can_add"])
	}
	mustCode(t, "a viewer adds nothing", c.viewer.b.post("/v1/board/cards", map[string]any{"version": 0, "title": c.name("viewer card")}), 403, "")

	// Search finds it by a close spelling, for everyone who reads the board.
	found := false
	for _, g := range c.viewer.b.get("/v1/search?q=" + url.QueryEscape("tanery about")).json["groups"].([]any) {
		if m := g.(map[string]any); m["kind"] == "board_cards" {
			for _, h := range m["hits"].([]any) {
				found = found || h.(map[string]any)["id"] == id
			}
		}
	}
	if !found {
		t.Errorf("search finds the card by a close spelling")
	}

	// The owner may remove anyone's card; the audit keeps it.
	mustCode(t, "the owner removes it", c.owner.b.post("/v1/board/cards/"+id+"/remove", map[string]any{"version": 2}), 200, "")
	if n := c.e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE entity_id = $1 AND action IN ('board_card.added', 'board_card.moved', 'board_card.removed')`, id); n != 3 {
		t.Errorf("three audit rows: %d", n)
	}
}
