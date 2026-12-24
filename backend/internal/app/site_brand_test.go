package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// TestSiteBrandHTTP covers the S6f brand and contact details: saved on their own without touching the rest of the
// site, refused on the right field, the contact page counted as on the store once it has details (so a menu link
// to it can publish in the same draft), and published to the payload the store reads.
func TestSiteBrandHTTP(t *testing.T) {
	e := newEnv(t)
	e.snapshotSite()
	owner, viewer := e.join(auth.RoleOwner), e.join(auth.RoleViewer)
	e.t.Cleanup(func() {
		e.exec(`DELETE FROM ops.outbox WHERE entity = 'site' AND created_by = $1::uuid`, owner.id)
	})

	before := owner.b.get("/v1/site")
	mustCode(t, "read", before, 200, "")
	put := func(b *browser, body map[string]any) *resp {
		body["revision"] = owner.b.get("/v1/site").json["draft_revision"]
		return b.put("/v1/site/draft", body)
	}
	officer := map[string]any{"name": "Asha Rao", "designation": "Proprietor", "email": "grievance@example.com", "phone": ""}
	contact := map[string]any{"email": "care@example.com", "phone": "+91 98765 43210", "hours": "Monday to Saturday, 10 AM to 6 PM IST", "grievance": officer}

	t.Run("refused on its field", func(t *testing.T) {
		if r := put(owner.b, map[string]any{"brand": map[string]any{"name": " ", "tagline": ""}}); r.code != 400 || r.field("brand.name") == "" {
			t.Errorf("no name: %d %s", r.code, r.body)
		}
		if r := put(owner.b, map[string]any{"contact": map[string]any{"email": "nope", "grievance": map[string]any{"name": "Asha Rao"}}}); r.code != 400 ||
			r.field("contact.email") == "" || r.field("contact.grievance.designation") == "" || r.field("contact.grievance.email") == "" {
			t.Errorf("bad contact: %d %s", r.code, r.body)
		}
		if r := put(viewer.b, map[string]any{"brand": map[string]any{"name": "NORAVE"}}); r.code != 403 {
			t.Errorf("viewer: %d", r.code)
		}
	})

	t.Run("a link to the contact page waits for its details", func(t *testing.T) {
		empty := map[string]any{"email": "", "phone": "", "hours": "", "grievance": map[string]any{}}
		r := put(owner.b, map[string]any{"contact": empty, "nav": []any{map[string]any{"label": "Contact", "href": "/contact", "on": true}}})
		mustCode(t, "save", r, 200, "")
		codes := readinessCodes(r)
		if !hasCode(codes, "NAV_LINK_MISSING") || !hasCode(codes, "NO_CARE_EMAIL") || !hasCode(codes, "NO_GRIEVANCE_OFFICER") {
			t.Fatalf("readiness: %s", r.body)
		}
		r = put(owner.b, map[string]any{"contact": contact})
		mustCode(t, "save", r, 200, "")
		codes = readinessCodes(r)
		if hasCode(codes, "NAV_LINK_MISSING") || hasCode(codes, "NO_CARE_EMAIL") || hasCode(codes, "NO_GRIEVANCE_OFFICER") {
			t.Fatalf("still held back: %s", r.body)
		}
	})

	t.Run("saved alone and published", func(t *testing.T) {
		r := put(owner.b, map[string]any{"brand": map[string]any{"name": "NORAVE", "tagline": "ESTD 2026 test"}})
		mustCode(t, "save", r, 200, "")
		if r.str("brand", "tagline") != "ESTD 2026 test" || r.str("contact", "email") != "care@example.com" || r.str("home", "headline") != before.str("home", "headline") {
			t.Fatalf("view: %s", r.body)
		}
		diff := owner.b.get("/v1/site/diff")
		mustCode(t, "diff", diff, 200, "")
		for _, k := range []string{`"brand_tagline"`, `"contact_email"`, `"grievance"`} {
			if !strings.Contains(string(diff.body), k) {
				t.Errorf("diff misses %s: %s", k, diff.body)
			}
		}
		codes := readinessCodes(r)
		if hasCode(codes, "NO_HEADLINE") || hasCode(codes, "NO_BODY") {
			t.Skip("the development site has no home text yet, so it cannot be published")
		}
		p := owner.b.post("/v1/site/publish", map[string]any{"revision": r.json["draft_revision"]})
		mustCode(t, "publish", p, 200, "")
		var tagline, care, officerName string
		if err := e.mig.QueryRow(context.Background(), `
			SELECT payload->'brand'->>'tagline', payload->'contact'->>'email', payload->'contact'->'grievance'->>'name'
			  FROM content.site_versions WHERE status = 'published'`).Scan(&tagline, &care, &officerName); err != nil {
			t.Fatal(err)
		}
		if tagline != "ESTD 2026 test" || care != "care@example.com" || officerName != "Asha Rao" {
			t.Errorf("published: %q %q %q", tagline, care, officerName)
		}
	})
}
