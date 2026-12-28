package app_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// TestSiteWomenHTTP covers the women's side of the site (H2): every role reads it, owners and admins open it, an editor
// changes only its menu, words and front page, the rest are refused, it goes live, the audit log and the news say who
// opened it, a page opened before her side existed never wipes her front page, and a restore never opens or closes it.
func TestSiteWomenHTTP(t *testing.T) {
	e := newEnv(t)
	e.snapshotSite()
	owner := e.join(auth.RoleOwner)
	e.t.Cleanup(func() {
		e.exec(`DELETE FROM ops.outbox WHERE entity = 'site' AND created_by = $1::uuid`, owner.id)
	})
	side := func(state, title string) map[string]any {
		return map[string]any{"state": state, "wall": "moving", "title": title, "description": "",
			"nav": []map[string]any{{"label": "Shop", "href": "/women/shop", "on": true}}}
	}
	saveParts := func(b *browser, parts map[string]any) *resp {
		parts["revision"] = owner.b.get("/v1/site").json["draft_revision"]
		return b.put("/v1/site/draft", parts)
	}
	save := func(b *browser, w map[string]any) *resp { return saveParts(b, map[string]any{"women": w}) }
	publish := func(b *browser, saved *resp) *resp {
		return b.post("/v1/site/publish", map[string]any{"revision": saved.json["draft_revision"]})
	}

	saved := save(owner.b, side("off", "Old title"))
	mustCode(t, "save it closed", saved, 200, "")
	if codes := readinessCodes(saved); hasCode(codes, "NO_HEADLINE") || hasCode(codes, "NO_BODY") {
		t.Skip("the test site has no home text yet, so it cannot be published")
	}
	mustCode(t, "publish it closed", publish(owner.b, saved), 200, "")
	version := owner.b.get("/v1/site").json["published_version"]

	editor := e.join(auth.RoleEditor)
	for role, p := range map[string]*person{auth.RoleAdmin: e.join(auth.RoleAdmin), auth.RoleEditor: editor, auth.RoleOperations: e.join(auth.RoleOperations),
		auth.RoleFinance: e.join(auth.RoleFinance), auth.RoleViewer: e.join(auth.RoleViewer)} {
		if r := p.b.get("/v1/site"); r.code != 200 || r.str("women", "state") != "off" {
			t.Errorf("%s reads: %d %s", role, r.code, r.str("women", "state"))
		}
		open, words := save(p.b, side("team", "New title")), save(p.b, side("off", "New title"))
		wantOpen, wantWords := 403, 403
		switch role {
		case auth.RoleAdmin:
			wantOpen, wantWords = 200, 200
		case auth.RoleEditor:
			wantWords = 200
		}
		if open.code != wantOpen || words.code != wantWords {
			t.Errorf("%s: open %d (want %d), words %d (want %d)", role, open.code, wantOpen, words.code, wantWords)
		}
	}
	if r := save(owner.b, side("open", "")); r.code != 400 || r.field("women.state") == "" {
		t.Errorf("an unknown state: %d %s", r.code, r.body)
	}

	// Open for the team with no front page: publishing asks for one.
	empty := save(owner.b, side("team", "New title"))
	mustCode(t, "for the team", empty, 200, "")
	if codes := readinessCodes(empty); !hasCode(codes, "WOMEN_NO_HERO") {
		t.Errorf("an empty front page is not asked for: %v", codes)
	}
	if r := publish(owner.b, empty); r.code != 422 {
		t.Errorf("her side went out with no front page: %d", r.code)
	}

	pages := owner.b.get("/v1/site").json["pages"].(map[string]any)
	pages["women"] = map[string]any{"sections": []map[string]any{{"id": "her_hero", "type": "hero", "hidden": false, "headline": "The West in a New Light"}}}
	ready := saveParts(editor.b, map[string]any{"pages": pages})
	mustCode(t, "an editor writes her front page", ready, 200, "")
	delete(pages, "women")
	old := saveParts(editor.b, map[string]any{"pages": pages})
	mustCode(t, "a page opened before her side existed saves", old, 200, "")
	if got := owner.b.get("/v1/site").json["pages"].(map[string]any)["women"].(map[string]any)["sections"].([]any); len(got) != 1 {
		t.Errorf("her front page was wiped by an old page: %v", got)
	}
	if r := publish(editor.b, old); r.code != 403 {
		t.Errorf("an editor opened her side by publishing the owner's draft: %d %s", r.code, r.body)
	}
	mustCode(t, "publish it for the team", publish(owner.b, old), 200, "")

	var state, was, now string
	if err := e.mig.QueryRow(context.Background(), `
		SELECT (SELECT payload->'women'->>'state' FROM content.site_versions WHERE status = 'published'), before->'women'->>'state', after->'women'->>'state'
		  FROM admin.audit_log WHERE action = 'site.published' AND actor_id = $1::uuid ORDER BY id DESC LIMIT 1`, owner.id).Scan(&state, &was, &now); err != nil {
		t.Fatal(err)
	}
	if state != "team" || was != "Off" || now != "Team only" {
		t.Errorf("live %q, the audit log says %q to %q", state, was, now)
	}
	news := func(p *person) bool {
		for _, it := range p.b.get("/v1/news").arr("items") {
			if m, _ := it.(map[string]any); m["kind"] == "womens_side" {
				return true
			}
		}
		return false
	}
	if !news(editor) || news(owner) {
		t.Errorf("the news: editor %v (want true), the owner who published it %v (want false)", news(editor), news(owner))
	}

	mustCode(t, "restore", owner.b.post(fmt.Sprintf("/v1/site/versions/%v/restore", version), map[string]any{}), 200, "")
	if got := owner.b.get("/v1/site"); got.str("women", "state") != "team" || got.str("women", "title") != "Old title" {
		t.Errorf("a restore left her side %q with the title %q", got.str("women", "state"), got.str("women", "title"))
	}
}
