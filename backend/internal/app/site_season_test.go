package app_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// TestSiteSeasonHTTP covers the season (W2): every role reads it, owners and admins turn it on, an editor changes only
// its words and never puts someone else's look live, the rest are refused, it goes live, the audit log and the news say
// who did it, and a restore never brings the look back.
func TestSiteSeasonHTTP(t *testing.T) {
	e := newEnv(t)
	e.snapshotSite()
	owner := e.join(auth.RoleOwner)
	e.t.Cleanup(func() {
		e.exec(`DELETE FROM ops.outbox WHERE entity = 'site' AND created_by = $1::uuid`, owner.id)
	})
	season := func(look, headline string) map[string]any {
		return map[string]any{
			"look": look, "strength": "full", "ledge": "", "evening": true,
			"christmas": map[string]any{"from": "2026-12-20T00:00:00+05:30", "to": "2026-12-31T23:59:00+05:30"},
			"new_year":  map[string]any{"from": "2027-01-01T00:00:00+05:30", "to": "2027-01-10T23:59:00+05:30"},
			"where":     map[string]any{"home": true, "rail": true, "product": true, "buttons": true, "header": true},
			"midnight":  map[string]any{"on": true, "product": ""},
			"words": map[string]any{"christmas": map[string]any{"headline": headline, "line": "", "button": ""},
				"new_year": map[string]any{"headline": "", "line": "", "button": ""}},
			"words_women": map[string]any{"christmas": map[string]any{"headline": headline}},
		}
	}
	save := func(b *browser, s map[string]any) *resp {
		return b.put("/v1/site/draft", map[string]any{"revision": owner.b.get("/v1/site").json["draft_revision"], "season": s})
	}
	publish := func(b *browser, saved *resp) *resp {
		return b.post("/v1/site/publish", map[string]any{"revision": saved.json["draft_revision"]})
	}

	saved := save(owner.b, season("off", ""))
	mustCode(t, "the dates are saved while it is off", saved, 200, "")
	if codes := readinessCodes(saved); hasCode(codes, "NO_HEADLINE") || hasCode(codes, "NO_BODY") {
		t.Skip("the test site has no home text yet, so it cannot be published")
	}
	mustCode(t, "publish it off", publish(owner.b, saved), 200, "")
	version := owner.b.get("/v1/site").json["published_version"]

	editor := e.join(auth.RoleEditor)
	for role, p := range map[string]*person{auth.RoleAdmin: e.join(auth.RoleAdmin), auth.RoleEditor: editor, auth.RoleOperations: e.join(auth.RoleOperations),
		auth.RoleFinance: e.join(auth.RoleFinance), auth.RoleViewer: e.join(auth.RoleViewer)} {
		if r := p.b.get("/v1/site"); r.code != 200 || r.str("season", "look") != "off" {
			t.Errorf("%s reads: %d %s", role, r.code, r.str("season", "look"))
		}
		look, words := save(p.b, season("christmas", "")), save(p.b, season("off", "Quiet lights"))
		wantLook, wantWords := 403, 403
		switch role {
		case auth.RoleAdmin:
			wantLook, wantWords = 200, 200
		case auth.RoleEditor:
			wantWords = 200
		}
		if look.code != wantLook || words.code != wantWords {
			t.Errorf("%s: look %d (want %d), words %d (want %d)", role, look.code, wantLook, words.code, wantWords)
		}
	}

	if r := save(owner.b, func() map[string]any { s := season("dates", ""); s["christmas"].(map[string]any)["to"] = ""; return s }()); r.code != 400 || r.field("season.christmas.to") == "" {
		t.Errorf("half filled dates: %d %s", r.code, r.body)
	}

	next := season("dates", "Quiet lights")
	next["ledge"] = "test-no-such-piece"
	on := save(owner.b, next)
	mustCode(t, "the owner turns it on", on, 200, "")
	if codes := readinessCodes(on); !hasCode(codes, "SEASON_LEDGE_GONE") {
		t.Errorf("a piece that is not on the store is not warned about: %v", codes)
	}
	if r := publish(editor.b, on); r.code != 403 {
		t.Errorf("an editor put the owner's look live: %d %s", r.code, r.body)
	}
	mustCode(t, "publish it on", publish(owner.b, on), 200, "")
	var look, was, now string
	if err := e.mig.QueryRow(context.Background(), `
		SELECT (SELECT payload->'season'->>'look' FROM content.site_versions WHERE status = 'published'), before->'season'->>'season_look', after->'season'->>'season_look'
		  FROM admin.audit_log WHERE action = 'site.published' AND actor_id = $1::uuid ORDER BY id DESC LIMIT 1`, owner.id).Scan(&look, &was, &now); err != nil {
		t.Fatal(err)
	}
	if look != "dates" || was != "Off" || now != "By dates" {
		t.Errorf("live %q, the audit log says %q to %q", look, was, now)
	}

	news := func(p *person) bool {
		for _, it := range p.b.get("/v1/news").arr("items") {
			if m, _ := it.(map[string]any); m["kind"] == "season_look" {
				return true
			}
		}
		return false
	}
	if !news(editor) || news(owner) {
		t.Errorf("the news: editor %v (want true), the owner who published it %v (want false)", news(editor), news(owner))
	}

	restored := owner.b.post(fmt.Sprintf("/v1/site/versions/%v/restore", version), map[string]any{})
	mustCode(t, "restore", restored, 200, "")
	if got := owner.b.get("/v1/site"); got.str("season", "look") != "dates" || got.str("season", "words", "christmas", "headline") != "" || got.str("season", "words_women", "christmas", "headline") != "" {
		t.Errorf("a restore left the season at %q with %q", got.str("season", "look"), got.str("season", "words", "christmas", "headline"))
	}
}

// TestSeasonPiece reads what the season's warnings know of a piece, step by step from nothing to a batch taking
// reservations. All of it is rolled back, so no row and no batch is ever seen by a worker.
func TestSeasonPiece(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	tx, err := e.mig.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // nothing to keep
	slug := "test-" + e.run + "-season-hat"
	want := func(step string, onStore, canBuy, seeThrough bool) {
		t.Helper()
		got, err := dbq.New(tx).SeasonPiece(ctx, slug)
		if err != nil || got != (dbq.SeasonPieceRow{OnStore: onStore, CanBuy: canBuy, SeeThrough: seeThrough}) {
			t.Errorf("%s: %+v, err %v", step, got, err)
		}
	}
	do := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	const piece = `(SELECT id FROM catalog.products WHERE slug = $1::text)`

	want("no such piece", false, false, false)
	do(`INSERT INTO catalog.products (slug, name, status, sell_state) VALUES ($1::text, $1::text, 'active', 'ready')`, slug)
	do(`INSERT INTO catalog.variants (product_id, sku, size, price_paise) VALUES (`+piece+`, upper($1::text), 'M', 100000)`, slug)
	want("sold out", true, false, false)
	do(`UPDATE catalog.variants SET stock_on_hand = 1 WHERE product_id = `+piece, slug)
	want("in stock", true, true, false)
	do(`WITH a AS (INSERT INTO catalog.media_assets (status, original_filename, alt_text, declared_type, declared_bytes, has_alpha, clear_corners)
	                VALUES ('ready', $1::text, 'A test hat', 'image/png', 1, true, false) RETURNING id)
	    INSERT INTO catalog.product_images (product_id, asset_id, position) SELECT `+piece+`, id, 0 FROM a`, slug)
	want("a photo with a solid corner", true, true, false)
	do(`UPDATE catalog.media_assets SET clear_corners = true WHERE original_filename = $1::text`, slug)
	want("a cut-out photo", true, true, true)
	do(`UPDATE catalog.products SET sell_state = 'preorder' WHERE slug = $1::text`, slug)
	want("reserve only, no batch", true, false, true)
	do(`INSERT INTO catalog.batches (product_id, number, pieces, go_ahead, opens_at, closes_at, dispatch_by, state)
	    VALUES (`+piece+`, 1, 5, 1, now() - interval '1 day', now() + interval '1 day', current_date + 30, 'open')`, slug)
	want("its batch takes reservations", true, true, true)
	do(`WITH a AS (INSERT INTO catalog.media_assets (status, original_filename, alt_text, declared_type, declared_bytes, has_alpha, width, height)
	                VALUES ('ready', $1::text || '-front', 'A test front', 'image/png', 1, true, 7, 5) RETURNING id)
	    INSERT INTO catalog.clothing_rail (product_id, position, front_asset_id, added_by_name, updated_by_name) SELECT `+piece+`, 11, id, 'Test', 'Test' FROM a`, slug)
	var width *int32
	if err := tx.QueryRow(ctx, `SELECT width FROM catalog_public.product_cutouts_v1 WHERE product_id = `+piece, slug).Scan(&width); err != nil || width == nil || *width != 7 {
		t.Errorf("the window's picture: width %v, err %v (want the rail's front cut-out, once)", width, err)
	}
	do(`UPDATE catalog.products SET status = 'archived' WHERE slug = $1::text`, slug)
	want("off the store", false, false, false)
}
