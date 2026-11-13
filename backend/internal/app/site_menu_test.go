package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// TestSiteMenuHTTP covers the S6f menu: saved on its own without touching the rest of the site, refused on the
// right field, held back from publishing while a link that is on leads nowhere, and published with switched off
// links kept hidden.
func TestSiteMenuHTTP(t *testing.T) {
	e := newEnv(t)
	e.snapshotSite()
	owner, viewer := e.join(auth.RoleOwner), e.join(auth.RoleViewer)
	e.t.Cleanup(func() {
		e.exec(`DELETE FROM ops.outbox WHERE entity = 'site' AND created_by = $1::uuid`, owner.id)
	})

	before := owner.b.get("/v1/site")
	mustCode(t, "read", before, 200, "")
	menu := func(hatsOn bool) []any {
		return []any{
			map[string]any{"label": "Home", "href": "/", "on": true},
			map[string]any{"label": "Cowboy hats", "href": "/collections/cowboy-hats", "on": hatsOn},
		}
	}
	save := func(b *browser, nav any) *resp {
		rev := owner.b.get("/v1/site").json["draft_revision"]
		return b.put("/v1/site/draft", map[string]any{"revision": rev, "nav": nav})
	}

	t.Run("refused on its field", func(t *testing.T) {
		if r := save(owner.b, []any{map[string]any{"label": "Bad", "href": "javascript:alert(1)", "on": true}}); r.code != 400 || r.field("nav.0.href") == "" {
			t.Errorf("script link: %d %s", r.code, r.body)
		}
		if r := save(owner.b, []any{map[string]any{"label": "", "href": "/", "on": true}}); r.code != 400 || r.field("nav.0.label") == "" {
			t.Errorf("no text: %d %s", r.code, r.body)
		}
		if r := save(viewer.b, menu(false)); r.code != 403 {
			t.Errorf("viewer: %d", r.code)
		}
	})

	t.Run("a link that leads nowhere holds back publishing", func(t *testing.T) {
		r := save(owner.b, menu(true))
		mustCode(t, "save", r, 200, "")
		if !hasCode(readinessCodes(r), "NAV_LINK_MISSING") || !strings.Contains(string(r.body), "Cowboy hats") {
			t.Fatalf("readiness: %s", r.body)
		}
		if r.str("home", "headline") != before.str("home", "headline") || r.str("footer", "note") != before.str("footer", "note") {
			t.Errorf("home or footer changed: %s", r.body)
		}
		p := owner.b.post("/v1/site/publish", map[string]any{"revision": r.json["draft_revision"]})
		if p.code != 422 || p.errCode() != "NOT_READY" {
			t.Errorf("publish: %d %s", p.code, p.body)
		}
	})

	t.Run("switched off, it publishes hidden", func(t *testing.T) {
		r := save(owner.b, menu(false))
		mustCode(t, "save", r, 200, "")
		codes := readinessCodes(r)
		if hasCode(codes, "NAV_LINK_MISSING") {
			t.Fatalf("an off link still holds back: %s", r.body)
		}
		nav := r.json["nav"].([]any)
		if len(nav) != 2 || nav[1].(map[string]any)["on"] != false || nav[0].(map[string]any)["label"] != "Home" {
			t.Fatalf("nav: %s", r.body)
		}
		diff := owner.b.get("/v1/site/diff")
		mustCode(t, "diff", diff, 200, "")
		if !strings.Contains(string(diff.body), `"nav"`) {
			t.Errorf("diff misses the menu: %s", diff.body)
		}
		if hasCode(codes, "NO_HEADLINE") || hasCode(codes, "NO_BODY") {
			t.Skip("the development site has no home text yet, so it cannot be published")
		}
		p := owner.b.post("/v1/site/publish", map[string]any{"revision": r.json["draft_revision"]})
		mustCode(t, "publish", p, 200, "")
		var hidden, shown int
		if err := e.mig.QueryRow(context.Background(), `
			SELECT count(*) FILTER (WHERE (l->>'hidden')::boolean), count(*) FILTER (WHERE NOT (l->>'hidden')::boolean)
			  FROM content.site_versions v, jsonb_array_elements(v.payload->'nav') l
			 WHERE v.status = 'published'`).Scan(&hidden, &shown); err != nil {
			t.Fatal(err)
		}
		if hidden != 1 || shown != 1 {
			t.Errorf("published menu: %d hidden, %d shown", hidden, shown)
		}
	})
}
