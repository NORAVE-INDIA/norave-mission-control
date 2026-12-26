package app_test

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// TestSitePreviewLinkHTTP covers the S6f preview link: refused for a viewer, 409 with no draft, a link with a
// signed token once there is a draft, one audit row per person per draft revision, and the draft function that
// hands back only the draft matching both version and revision.
func TestSitePreviewLinkHTTP(t *testing.T) {
	e := newEnv(t)
	e.snapshotSite()
	owner, viewer := e.join(auth.RoleOwner), e.join(auth.RoleViewer)
	e.t.Cleanup(func() {
		e.exec(`DELETE FROM admin.audit_log WHERE action = 'site.preview_link_created' AND actor_id = $1::uuid`, owner.id)
	})

	if r := viewer.b.post("/v1/site/preview-link", map[string]any{}); r.code != 403 {
		t.Errorf("viewer: %d %s", r.code, r.body)
	}
	e.exec(`DELETE FROM content.site_versions WHERE status = 'draft'`)
	if r := owner.b.post("/v1/site/preview-link", map[string]any{}); r.code == 503 {
		t.Skip("INTERNAL_HMAC_KEYS is not set in this environment")
	} else if r.code != 409 || r.errCode() != "NOTHING_TO_PREVIEW" {
		t.Fatalf("no draft: %d %s", r.code, r.body)
	}
	// The season's buttons may look at the published site, with a link that names no draft.
	if e.queryInt(`SELECT count(*)::int FROM content.site_versions WHERE status = 'published'`) == 1 {
		r := owner.b.post("/v1/site/preview-link?published=1", map[string]any{})
		mustCode(t, "published", r, 200, "")
		seg := strings.Split(r.str("url"), ".")
		if raw, err := base64.RawURLEncoding.DecodeString(seg[len(seg)-2]); err != nil || !strings.Contains(string(raw), `"v":0,"r":0`) {
			t.Errorf("published link says %s (%v)", raw, err)
		}
		e.exec(`DELETE FROM admin.audit_log WHERE action = 'site.preview_link_created' AND actor_id = $1::uuid`, owner.id)
	}

	cur := owner.b.get("/v1/site")
	mustCode(t, "read", cur, 200, "")
	save := owner.b.put("/v1/site/draft", map[string]any{"revision": cur.json["draft_revision"], "announcement": map[string]any{"on": false, "text": ""}})
	if save.code != 200 {
		t.Skipf("could not make a draft to preview: %d %s", save.code, save.body)
	}
	var version, revision int
	if err := e.mig.QueryRow(context.Background(), `SELECT version, revision FROM content.site_versions WHERE status = 'draft'`).Scan(&version, &revision); err != nil {
		t.Fatalf("draft row: %v", err)
	}

	for i := 0; i < 2; i++ {
		r := owner.b.post("/v1/site/preview-link", map[string]any{})
		mustCode(t, "mint", r, 200, "")
		u := r.str("url")
		if !strings.Contains(u, "/preview?t=v1.") || strings.Count(u[strings.Index(u, "t=")+2:], ".") != 3 {
			t.Fatalf("link shape: %s", u)
		}
	}
	if n := e.queryInt(`SELECT count(*)::int FROM admin.audit_log WHERE action = 'site.preview_link_created' AND actor_id = $1::uuid`, owner.id); n != 1 {
		t.Errorf("audit rows after two links for one revision: %d, want 1", n)
	}

	count := func(v, rv int) int {
		var n int
		if err := e.pg.QueryRow(context.Background(), `SELECT count(*)::int FROM content_public.site_draft_v1($1, $2)`, v, rv).Scan(&n); err != nil {
			t.Fatalf("site_draft_v1: %v", err)
		}
		return n
	}
	if count(version, revision) != 1 || count(version, revision+1) != 0 || count(version+1, revision) != 0 {
		t.Errorf("draft function must match both version and revision")
	}
}
