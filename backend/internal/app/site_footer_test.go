package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// snapshotSite keeps every row of the one site document and puts them back after the test, so a test can
// save, publish and restore without leaving its words on the development store.
func (e *env) snapshotSite() {
	e.t.Helper()
	var rows string
	if err := e.mig.QueryRow(context.Background(), `SELECT coalesce(json_agg(t), '[]')::text FROM content.site_versions t`).Scan(&rows); err != nil {
		e.t.Fatalf("snapshot site: %v", err)
	}
	e.t.Cleanup(func() {
		e.exec(`DELETE FROM content.site_versions`)
		e.exec(`INSERT INTO content.site_versions SELECT * FROM json_populate_recordset(null::content.site_versions, $1::json)`, rows)
	})
}

func readinessCodes(r *resp) []string {
	var out []string
	items, _ := r.json["readiness"].([]any)
	for _, it := range items {
		out = append(out, it.(map[string]any)["code"].(string))
	}
	return out
}

func hasCode(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// TestSiteFooterHTTP covers the S6f footer: saved on its own without touching the home, refused when a social
// link points elsewhere, held back from publishing while a link that is on leads nowhere, published with
// switched off links kept hidden, and shown in the history.
func TestSiteFooterHTTP(t *testing.T) {
	e := newEnv(t)
	e.snapshotSite()
	owner, viewer := e.join(auth.RoleOwner), e.join(auth.RoleViewer)
	e.t.Cleanup(func() {
		e.exec(`DELETE FROM ops.outbox WHERE entity = 'site' AND created_by = $1::uuid`, owner.id)
	})

	before := owner.b.get("/v1/site")
	mustCode(t, "read", before, 200, "")
	revision := func() any {
		return owner.b.get("/v1/site").json["draft_revision"]
	}
	footer := func(href string, on bool, instagram string) map[string]any {
		return map[string]any{
			"note":   "The House of Western Couture. Made with care.",
			"social": []any{map[string]any{"network": "instagram", "href": instagram}},
			"columns": []any{map[string]any{"title": "Shop", "links": []any{
				map[string]any{"label": "Home", "href": "/", "on": true},
				map[string]any{"label": "Cowboy hats", "href": href, "on": on},
			}}},
		}
	}
	save := func(b *browser, f map[string]any) *resp {
		return b.put("/v1/site/draft", map[string]any{"revision": revision(), "footer": f})
	}
	const insta = "https://www.instagram.com/norave.india"

	t.Run("refused", func(t *testing.T) {
		if r := save(owner.b, footer("/", true, "https://evil.test/instagram.com")); r.code != 400 || !strings.Contains(string(r.body), "footer.social.0") {
			t.Errorf("instagram link to another site: %d %s", r.code, r.body)
		}
		if r := save(owner.b, footer("javascript:alert(1)", false, insta)); r.code != 400 {
			t.Errorf("script link: %d %s", r.code, r.body)
		}
		if r := save(viewer.b, footer("/", true, insta)); r.code != 403 {
			t.Errorf("viewer: %d", r.code)
		}
		if r := owner.b.put("/v1/site/draft", map[string]any{"revision": revision()}); r.code != 400 {
			t.Errorf("nothing to save: %d %s", r.code, r.body)
		}
	})

	t.Run("a link that leads nowhere holds back publishing", func(t *testing.T) {
		r := save(owner.b, footer("/collections/cowboy-hats", true, insta))
		mustCode(t, "save", r, 200, "")
		if !hasCode(readinessCodes(r), "FOOTER_LINK_MISSING") {
			t.Fatalf("readiness: %s", r.body)
		}
		// Saving only the footer keeps the home exactly as it was.
		if r.str("home", "headline") != before.str("home", "headline") || r.str("home", "body") != before.str("home", "body") {
			t.Errorf("home changed: %s", r.body)
		}
		p := owner.b.post("/v1/site/publish", map[string]any{"revision": r.json["draft_revision"]})
		if p.code != 422 || p.errCode() != "NOT_READY" || !strings.Contains(string(p.body), "Cowboy hats") {
			t.Errorf("publish with a missing page: %d %s", p.code, p.body)
		}
	})

	t.Run("switched off, it publishes and the store gets it hidden", func(t *testing.T) {
		r := save(owner.b, footer("/collections/cowboy-hats", false, insta))
		mustCode(t, "save", r, 200, "")
		codes := readinessCodes(r)
		if hasCode(codes, "FOOTER_LINK_MISSING") {
			t.Fatalf("an off link still holds back: %s", r.body)
		}
		links := r.json["footer"].(map[string]any)["columns"].([]any)[0].(map[string]any)["links"].([]any)
		if links[1].(map[string]any)["on"] != false || links[0].(map[string]any)["on"] != true {
			t.Fatalf("on flags: %s", r.body)
		}
		diff := owner.b.get("/v1/site/diff")
		mustCode(t, "diff", diff, 200, "")
		if !strings.Contains(string(diff.body), "footer_columns") {
			t.Errorf("diff misses the footer: %s", diff.body)
		}
		if hasCode(codes, "NO_HEADLINE") || hasCode(codes, "NO_BODY") {
			t.Skip("the development site has no home text yet, so it cannot be published")
		}
		p := owner.b.post("/v1/site/publish", map[string]any{"revision": r.json["draft_revision"]})
		mustCode(t, "publish", p, 200, "")
		var hidden, shown int
		if err := e.mig.QueryRow(context.Background(), `
			SELECT count(*) FILTER (WHERE (l->>'hidden')::boolean), count(*) FILTER (WHERE NOT (l->>'hidden')::boolean)
			  FROM content.site_versions v, jsonb_array_elements(v.payload->'footer'->'columns') c, jsonb_array_elements(c->'links') l
			 WHERE v.status = 'published'`).Scan(&hidden, &shown); err != nil {
			t.Fatal(err)
		}
		if hidden != 1 || shown != 1 {
			t.Errorf("published links: %d hidden, %d shown", hidden, shown)
		}
	})
}
