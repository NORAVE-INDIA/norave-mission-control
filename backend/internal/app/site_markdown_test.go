package app_test

import (
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// TestSiteMarkdownHTTP covers Markdown in the site texts (S6f): formatting saves as written, what the store
// cannot show is refused on the right field, the limit counts the letters a shopper reads, and a link in the
// text to a page that is not on the store holds back publishing.
func TestSiteMarkdownHTTP(t *testing.T) {
	e := newEnv(t)
	e.snapshotSite()
	owner := e.join(auth.RoleOwner)

	revision := func() any { return owner.b.get("/v1/site").json["draft_revision"] }
	home := func(eyebrow, headline, body string) map[string]any {
		return map[string]any{"revision": revision(), "home": map[string]any{"eyebrow": eyebrow, "headline": headline, "body": body}}
	}
	note := func(n string) map[string]any {
		return map[string]any{"revision": revision(), "footer": map[string]any{"note": n, "social": []any{}, "columns": []any{}}}
	}

	t.Run("formatting saves as written", func(t *testing.T) {
		body := "Made with **care**.\n\n- Cowboy hats\n- Leather belts"
		r := owner.b.put("/v1/site/draft", home("Estd 2026", "The House of *Western* Couture", body))
		mustCode(t, "save", r, 200, "")
		if r.str("home", "body") != body || r.str("home", "headline") != "The House of *Western* Couture" {
			t.Errorf("saved: %s", r.body)
		}
	})

	t.Run("what the store cannot show is refused on its field", func(t *testing.T) {
		cases := []struct {
			name  string
			body  map[string]any
			field string
			says  string
		}{
			{"link that runs code", note("Write [here](javascript:alert(1))"), "footer.note", "cannot link to"},
			{"heading in the body", home("", "Headline", "# Big\n\nWords"), "home.body", "heading"},
			{"link in the headline", home("", "New [season](/)", "Words"), "home.headline", "bold and italic only"},
		}
		for _, c := range cases {
			r := owner.b.put("/v1/site/draft", c.body)
			if r.code != 400 || !strings.Contains(r.field(c.field), c.says) {
				t.Errorf("%s: %d %s", c.name, r.code, r.body)
			}
		}
	})

	t.Run("the limit counts the letters a shopper reads", func(t *testing.T) {
		// 40 letters in bold: 44 characters typed, 40 read, so it fits the eyebrow.
		r := owner.b.put("/v1/site/draft", home("**"+strings.Repeat("a", 40)+"**", "Headline", "Words"))
		mustCode(t, "save", r, 200, "")
		r = owner.b.put("/v1/site/draft", home(strings.Repeat("a", 41), "Headline", "Words"))
		if r.code != 400 || !strings.Contains(r.field("home.eyebrow"), "This is 41") {
			t.Errorf("41 letters: %d %s", r.code, r.body)
		}
	})

	t.Run("a link to a page that is not on the store holds back publishing", func(t *testing.T) {
		r := owner.b.put("/v1/site/draft", home("", "Headline", "See our [hats](/collections/cowboy-hats)."))
		mustCode(t, "save", r, 200, "")
		if !hasCode(readinessCodes(r), "TEXT_LINK_MISSING") || !strings.Contains(string(r.body), "hats") {
			t.Fatalf("readiness: %s", r.body)
		}
		p := owner.b.post("/v1/site/publish", map[string]any{"revision": r.json["draft_revision"]})
		if p.code != 422 || p.errCode() != "NOT_READY" {
			t.Errorf("publish: %d %s", p.code, p.body)
		}
		r = owner.b.put("/v1/site/draft", note("Write to <norave.india@gmail.com> or see [the home page](/)."))
		mustCode(t, "save note", r, 200, "")
		for _, it := range r.json["readiness"].([]any) {
			if m := it.(map[string]any); m["code"] == "TEXT_LINK_MISSING" && strings.Contains(m["message"].(string), "footer note") {
				t.Errorf("a live link held back: %v", m)
			}
		}
	})
}
