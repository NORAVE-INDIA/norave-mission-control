package app_test

import (
	"context"
	"crypto/sha256"
	"strings"
	"testing"
	"time"
)

// Phase 17a: share links. Every role that sees the catalogue lists them; only owners, admins and editors make them.
// A link needs a name, the lookbook or a real collection, and an end still to come; its key is 32 address safe letters,
// kept out of the audit log; the store's view holds only the key's hash and only while the link is on and not ended;
// saving over an old version is refused.
func TestShareLinksHTTP(t *testing.T) {
	c := newCatEnv(t)
	ctx := context.Background()
	t.Cleanup(func() { c.e.exec(`DELETE FROM catalog.share_links WHERE name LIKE $1`, c.e.prefix+"%") })
	coll := c.editor.b.post("/v1/collections", map[string]string{"name": c.name("Share Hats")})
	mustCode(t, "collection", coll, 201, "")
	inView := func(key string) bool {
		h := sha256.Sum256([]byte(key))
		var n int
		if err := c.e.mig.QueryRow(ctx, `SELECT count(*) FROM catalog_public.share_links_v1 WHERE key_hash = $1`, h[:]).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n == 1
	}

	for _, p := range []*person{c.ops, c.finance, c.viewer} {
		mustCode(t, p.role+" lists", p.b.get("/v1/share-links"), 200, "")
		mustCode(t, p.role+" makes", p.b.post("/v1/share-links", map[string]any{"name": c.name("No"), "kind": "lookbook"}), 403, "FORBIDDEN")
	}
	bad := c.editor.b.post("/v1/share-links", map[string]any{"name": " ", "kind": "collection", "collection_id": "00000000-0000-4000-8000-000000000000",
		"ends_at": time.Now().Add(-time.Hour)})
	mustCode(t, "bad link", bad, 400, "VALIDATION")
	for _, f := range []string{"name", "collection_id", "ends_at"} {
		if !strings.Contains(string(bad.body), `"`+f+`"`) {
			t.Errorf("the refusal names %s: %s", f, bad.body)
		}
	}

	draft := c.editor.b.post("/v1/share-links", map[string]any{"name": c.name("Draft"), "kind": "collection", "collection_id": coll.str("id")})
	mustCode(t, "a draft collection is not shared", draft, 400, "VALIDATION")
	if !strings.Contains(string(draft.body), "live on the store") {
		t.Errorf("says why: %s", draft.body)
	}
	c.e.exec(`UPDATE catalog.collections SET status = 'active' WHERE id = $1`, coll.str("id"))

	ends := time.Now().Add(7 * 24 * time.Hour).UTC().Truncate(time.Second)
	made := c.editor.b.post("/v1/share-links", map[string]any{"name": "  " + c.name("Buyer   Asha") + " ", "kind": "collection",
		"collection_id": coll.str("id"), "gate": true, "ends_at": ends})
	mustCode(t, "editor makes", c.wrote("make link", "share_link.created", made), 201, "")
	key, id := made.str("key"), made.str("id")
	if len(key) != 32 || made.str("name") != c.name("Buyer Asha") || made.str("collection_name") != c.name("Share Hats") || made.json["live"] != true {
		t.Fatalf("made: %s", made.body)
	}
	if !inView(key) {
		t.Fatal("a live link is in the store's view")
	}
	var payload string
	if err := c.e.mig.QueryRow(ctx, `SELECT coalesce(before::text, '') || coalesce(after::text, '') FROM admin.audit_log WHERE entity = 'share_link' AND entity_id = $1`, id).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(payload, key) {
		t.Error("the audit log must never hold the key")
	}

	v := int(made.num("version"))
	saved := c.editor.b.put("/v1/share-links/"+id, map[string]any{"name": c.name("Buyer Asha, spring"), "gate": false, "ends_at": ends, "version": v,
		"kind": "lookbook"})
	mustCode(t, "save", c.wrote("save link", "share_link.saved", saved), 200, "")
	if saved.str("kind") != "collection" || saved.str("key") != key || saved.json["gate"] != false {
		t.Errorf("what it shares and its key never change: %s", saved.body)
	}
	mustCode(t, "over an old version", c.editor.b.put("/v1/share-links/"+id, map[string]any{"name": c.name("Late"), "version": v}), 409, "STALE_VERSION")

	off := c.editor.b.post("/v1/share-links/"+id+"/active", map[string]any{"active": false})
	mustCode(t, "switch off", c.wrote("switch link", "share_link.switched", off), 200, "")
	if inView(key) || off.json["live"] != false {
		t.Error("a link switched off leaves the store's view at once")
	}
	mustCode(t, "switch on", c.editor.b.post("/v1/share-links/"+id+"/active", map[string]any{"active": true}), 200, "")
	if !inView(key) {
		t.Error("switched on again, it is back")
	}

	c.e.exec(`UPDATE catalog.share_links SET ends_at = now() - interval '1 minute' WHERE id = $1`, id)
	if inView(key) {
		t.Error("an ended link is not in the store's view")
	}
	list := c.viewer.b.get("/v1/share-links")
	for _, x := range list.arr("items") {
		if l := x.(map[string]any); l["id"] == id && l["live"] != false {
			t.Errorf("an ended link reads as not live: %v", l)
		}
	}
	mustCode(t, "a link that is not here", c.editor.b.post("/v1/share-links/00000000-0000-4000-8000-000000000000/active", map[string]any{"active": false}), 404, "NOT_FOUND")
	c.checkAudit(t)
}

// Phase 17c: who opened a link. Owners, admins and editors read the openings newest first, with the checked email or
// none; other roles are refused, as the emails are people's. The openings are a quiet Blinking Dot for the same people,
// one per link per day with the count.
func TestShareLinkOpeningsHTTP(t *testing.T) {
	c := newCatEnv(t)
	store := storeDB(t)
	if store == nil {
		t.Skip("the store's .env is needed to note openings")
	}
	ctx := context.Background()
	t.Cleanup(func() { c.e.exec(`DELETE FROM catalog.share_links WHERE name LIKE $1`, c.e.prefix+"%") })
	made := c.editor.b.post("/v1/share-links", map[string]any{"name": c.name("Press, openings"), "kind": "lookbook", "gate": true})
	mustCode(t, "make", made, 201, "")
	id := made.str("id")
	t.Cleanup(func() {
		_, _ = store.Exec(context.Background(), `DELETE FROM commerce.share_views WHERE link_id = $1::uuid`, id)
	})
	for i, email := range []any{nil, "asha@example.invalid"} {
		if _, err := store.Exec(ctx, `INSERT INTO commerce.share_views (link_id, token_hash, email, opened_at, seconds, looks)
		  VALUES ($1::uuid, decode($2, 'hex'), $3, now() - make_interval(mins => $4), 90, '{lookbook}')`, id, randHex(32), email, 10-i); err != nil {
			t.Fatal(err)
		}
	}

	for _, p := range []*person{c.owner, c.admin, c.editor} {
		r := p.b.get("/v1/share-links/" + id + "/openings")
		mustCode(t, p.role+" reads openings", r, 200, "")
		items := r.arr("items")
		if len(items) != 2 || items[0].(map[string]any)["email"] != "asha@example.invalid" || items[1].(map[string]any)["email"] != "" ||
			items[0].(map[string]any)["seconds"] != float64(90) {
			t.Fatalf("%s: newest first, with the email or none: %s", p.role, r.body)
		}
	}
	for _, p := range []*person{c.ops, c.finance, c.viewer} {
		mustCode(t, p.role+" reads openings", p.b.get("/v1/share-links/"+id+"/openings"), 403, "FORBIDDEN")
	}
	mustCode(t, "a link that is not here", c.owner.b.get("/v1/share-links/00000000-0000-4000-8000-000000000000/openings"), 404, "NOT_FOUND")

	// News starts from the day a person joined; these test people joined after the openings above.
	for _, p := range []*person{c.editor, c.viewer} {
		c.e.exec(`UPDATE admin.staff_users SET created_at = now() - interval '1 day' WHERE id = $1::uuid`, p.id)
	}
	news := func(p *person) string {
		r := p.b.get("/v1/news")
		mustCode(t, "news", r, 200, "")
		for _, it := range r.arr("items") {
			if m := it.(map[string]any); m["kind"] == "share_opened" && m["row"] == id {
				return m["line"].(string)
			}
		}
		return ""
	}
	if got, want := news(c.editor), "A shared link was opened 2 times: "+c.name("Press, openings"); got != want {
		t.Errorf("editor's share_opened news: %q, want %q", got, want)
	}
	if got := news(c.viewer); got != "" {
		t.Errorf("a viewer, who does not make links, got %q", got)
	}
}
