package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// TestSiteAnnouncementHTTP covers the S6f announcement bar: saved on its own without touching the home or the
// footer, refused on the right field, held back from publishing while a bar that is on links to a missing page,
// and published switched off with its words kept for later.
func TestSiteAnnouncementHTTP(t *testing.T) {
	e := newEnv(t)
	e.snapshotSite()
	owner, viewer := e.join(auth.RoleOwner), e.join(auth.RoleViewer)
	e.t.Cleanup(func() {
		e.exec(`DELETE FROM ops.outbox WHERE entity = 'site' AND created_by = $1::uuid`, owner.id)
	})

	before := owner.b.get("/v1/site")
	mustCode(t, "read", before, 200, "")
	save := func(b *browser, text, href string, on bool) *resp {
		rev := owner.b.get("/v1/site").json["draft_revision"]
		return b.put("/v1/site/draft", map[string]any{"revision": rev, "announcement": map[string]any{"text": text, "href": href, "on": on}})
	}

	t.Run("refused on its field", func(t *testing.T) {
		cases := []struct{ name, text, href, field string }{
			{"on with no words", "", "", "announcement.text"},
			{"a link in the words", "See [hats](/)", "", "announcement.text"},
			{"a link that runs code", "Hello", "javascript:alert(1)", "announcement.href"},
		}
		for _, c := range cases {
			if r := save(owner.b, c.text, c.href, true); r.code != 400 || r.field(c.field) == "" {
				t.Errorf("%s: %d %s", c.name, r.code, r.body)
			}
		}
		if r := save(viewer.b, "Hello", "", true); r.code != 403 {
			t.Errorf("viewer: %d", r.code)
		}
	})

	t.Run("a bar that leads nowhere holds back publishing", func(t *testing.T) {
		r := save(owner.b, "New *season* hats", "/collections/cowboy-hats", true)
		mustCode(t, "save", r, 200, "")
		if !hasCode(readinessCodes(r), "ANNOUNCEMENT_LINK_MISSING") {
			t.Fatalf("readiness: %s", r.body)
		}
		// Saving only the bar keeps the home and the footer exactly as they were.
		if r.str("home", "headline") != before.str("home", "headline") || r.str("footer", "note") != before.str("footer", "note") {
			t.Errorf("home or footer changed: %s", r.body)
		}
		p := owner.b.post("/v1/site/publish", map[string]any{"revision": r.json["draft_revision"]})
		if p.code != 422 || p.errCode() != "NOT_READY" {
			t.Errorf("publish: %d %s", p.code, p.body)
		}
	})

	t.Run("switched off, it publishes hidden with its words kept", func(t *testing.T) {
		r := save(owner.b, "New *season* hats", "/collections/cowboy-hats", false)
		mustCode(t, "save", r, 200, "")
		codes := readinessCodes(r)
		if hasCode(codes, "ANNOUNCEMENT_LINK_MISSING") {
			t.Fatalf("an off bar still holds back: %s", r.body)
		}
		if r.str("announcement", "text") != "New *season* hats" || r.json["announcement"].(map[string]any)["on"] != false {
			t.Fatalf("announcement: %s", r.body)
		}
		diff := owner.b.get("/v1/site/diff")
		mustCode(t, "diff", diff, 200, "")
		if !strings.Contains(string(diff.body), "announcement_text") {
			t.Errorf("diff misses the announcement: %s", diff.body)
		}
		if hasCode(codes, "NO_HEADLINE") || hasCode(codes, "NO_BODY") {
			t.Skip("the development site has no home text yet, so it cannot be published")
		}
		p := owner.b.post("/v1/site/publish", map[string]any{"revision": r.json["draft_revision"]})
		mustCode(t, "publish", p, 200, "")
		var text string
		var hidden bool
		if err := e.mig.QueryRow(context.Background(), `
			SELECT payload->'announcement'->>'text', (payload->'announcement'->>'hidden')::boolean
			  FROM content.site_versions WHERE status = 'published'`).Scan(&text, &hidden); err != nil {
			t.Fatal(err)
		}
		if text != "New *season* hats" || !hidden {
			t.Errorf("published bar: %q hidden=%v", text, hidden)
		}
	})
}
