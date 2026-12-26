package app_test

import (
	"context"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// TestSiteAppHTTP covers the Home Screen app card: every role reads it, only the people who edit the site change it, a
// wrong word is refused on its field, saving it leaves the rest alone, and it goes live shown and then hidden with its
// words kept.
func TestSiteAppHTTP(t *testing.T) {
	e := newEnv(t)
	e.snapshotSite()
	owner := e.join(auth.RoleOwner)
	e.t.Cleanup(func() {
		e.exec(`DELETE FROM ops.outbox WHERE entity = 'site' AND created_by = $1::uuid`, owner.id)
	})
	before := owner.b.get("/v1/site")
	mustCode(t, "read", before, 200, "")
	save := func(b *browser, on bool, words map[string]any) *resp {
		rev := owner.b.get("/v1/site").json["draft_revision"]
		return b.put("/v1/site/draft", map[string]any{"revision": rev, "app": map[string]any{"on": on, "words": words}})
	}

	for role, may := range map[string]bool{auth.RoleAdmin: true, auth.RoleEditor: true, auth.RoleOperations: false, auth.RoleFinance: false, auth.RoleViewer: false} {
		p := e.join(role)
		if r := p.b.get("/v1/site"); r.code != 200 || r.json["app"] == nil {
			t.Errorf("%s reads: %d", role, r.code)
		}
		if r := save(p.b, true, map[string]any{"title": "Close by"}); (r.code == 200) != may || (!may && r.code != 403) {
			t.Errorf("%s saves: %d %s", role, r.code, r.body)
		}
	}

	if r := save(owner.b, true, map[string]any{"later": "Leave this for another day, please"}); r.code != 400 || r.field("app.later") == "" {
		t.Errorf("too long: %d %s", r.code, r.body)
	}
	if r := save(owner.b, true, map[string]any{"price": "x"}); r.code != 400 || r.field("app") == "" {
		t.Errorf("an unknown word: %d %s", r.code, r.body)
	}

	for _, on := range []bool{true, false} {
		r := save(owner.b, on, map[string]any{"title": "Close by"})
		mustCode(t, "save", r, 200, "")
		if r.str("home", "headline") != before.str("home", "headline") || r.str("frame", "dock_bag") != before.str("frame", "dock_bag") {
			t.Errorf("the rest of the site changed: %s", r.body)
		}
		if codes := readinessCodes(r); hasCode(codes, "NO_HEADLINE") || hasCode(codes, "NO_BODY") {
			t.Skip("the test site has no home text yet, so it cannot be published")
		}
		mustCode(t, "publish", owner.b.post("/v1/site/publish", map[string]any{"revision": r.json["draft_revision"]}), 200, "")
		var title string
		var shown bool
		if err := e.mig.QueryRow(context.Background(), `
			SELECT payload->'app'->'words'->>'title', (payload->'app'->>'on')::boolean
			  FROM content.site_versions WHERE status = 'published'`).Scan(&title, &shown); err != nil {
			t.Fatal(err)
		}
		if title != "Close by" || shown != on {
			t.Errorf("published card: %q shown=%v, want %v", title, shown, on)
		}
	}
}
