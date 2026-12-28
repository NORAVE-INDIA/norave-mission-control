package app_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// The trending rail through the real router and database. The rail is one shared table, so the test takes a
// snapshot of the real rows and rail words first, empties the rail to work in, and puts everything back at the
// end. Products it stars are named with the run prefix and removed by the catalog cleanup.

type trendSnapshot struct {
	rows  []trendRow
	rails []trendRailRow // one per side
}

type trendRow struct {
	side, productID, byName string
	position                int
	by                      *string
	at                      time.Time
}

type trendRailRow struct {
	side             string
	enabled          bool
	eyebrow, heading string
	style            string
	updatedByName    *string
	updatedAt        time.Time
}

// snapshotTrending copies the rail the way it is now and restores it when the test ends.
func (e *env) snapshotTrending() {
	e.t.Helper()
	ctx := context.Background()
	var snap trendSnapshot
	rows, err := e.mig.Query(ctx, `SELECT side, product_id::text, position, starred_by::text, starred_by_name, starred_at FROM catalog.trending ORDER BY side, position`)
	if err != nil {
		e.t.Fatalf("snapshot trending: %v", err)
	}
	for rows.Next() {
		var r trendRow
		if err := rows.Scan(&r.side, &r.productID, &r.position, &r.by, &r.byName, &r.at); err != nil {
			rows.Close()
			e.t.Fatalf("snapshot trending: %v", err)
		}
		snap.rows = append(snap.rows, r)
	}
	rows.Close()
	for _, side := range []string{"men", "women"} {
		r := trendRailRow{side: side}
		if err := e.mig.QueryRow(ctx, `SELECT enabled, eyebrow, heading, style, updated_by_name, updated_at FROM catalog.trending_rail WHERE side = $1`, side).
			Scan(&r.enabled, &r.eyebrow, &r.heading, &r.style, &r.updatedByName, &r.updatedAt); err != nil {
			e.t.Fatalf("snapshot rail: %v", err)
		}
		snap.rails = append(snap.rails, r)
	}
	e.t.Cleanup(func() {
		e.exec(`DELETE FROM catalog.trending`)
		for _, row := range snap.rows {
			e.exec(`INSERT INTO catalog.trending (side, product_id, position, starred_by, starred_by_name, starred_at) VALUES ($1::text, $2::uuid, $3::int, $4::uuid, $5::text, $6)`,
				row.side, row.productID, row.position, row.by, row.byName, row.at)
		}
		for _, r := range snap.rails {
			e.exec(`UPDATE catalog.trending_rail SET enabled = $1, eyebrow = $2, heading = $3, style = $4, updated_by_name = $5, updated_at = $6 WHERE side = $7::text`,
				r.enabled, r.eyebrow, r.heading, r.style, r.updatedByName, r.updatedAt, r.side)
		}
	})
	e.exec(`DELETE FROM catalog.trending`) // an empty rail to work in
}

// trendOrder is the starred product ids of the men's rail in order, read straight from the table.
func (e *env) trendOrder() []string { return e.sideOrder("men") }

func (e *env) sideOrder(side string) []string {
	e.t.Helper()
	rows, err := e.mig.Query(context.Background(), `SELECT product_id::text FROM catalog.trending WHERE side = $1 ORDER BY position`, side)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, id)
	}
	return out
}

func sameIDs(a, b []string) bool { return strings.Join(a, ",") == strings.Join(b, ",") }

func TestTrendingHTTP(t *testing.T) {
	e := newEnv(t)
	e.snapshotTrending()
	owner, viewer := e.join(auth.RoleOwner), e.join(auth.RoleViewer)
	e.t.Cleanup(func() {
		e.exec(`DELETE FROM ops.outbox WHERE entity = 'trending' AND created_by = $1::uuid`, owner.id)
	})

	outboxCount := func() int {
		return e.queryInt(`SELECT count(*) FROM ops.outbox WHERE event = 'trending.changed' AND entity = 'trending' AND created_by = $1::uuid`, owner.id)
	}
	auditCount := func(r *resp, action string) int {
		return e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE request_id = $1::text AND action = $2::text`, r.header.Get("X-Request-ID"), action)
	}
	// expectChange runs a write that must change the rail: it answers as wanted, queues one outbox event and one audit row.
	expectChange := func(label string, status int, action string, do func() *resp) *resp {
		t.Helper()
		before := outboxCount()
		r := do()
		mustCode(t, label, r, status, "")
		if n := outboxCount(); n != before+1 {
			t.Errorf("%s: outbox rows went %d to %d, want one trending.changed more", label, before, n)
		}
		if n := auditCount(r, action); n != 1 {
			t.Errorf("%s: %d %s audit rows, want 1", label, n, action)
		}
		return r
	}
	// expectNoChange runs a write that is harmless and must leave no event and no audit row.
	expectNoChange := func(label string, status int, action string, do func() *resp) {
		t.Helper()
		before := outboxCount()
		r := do()
		mustCode(t, label, r, status, "")
		if n := outboxCount(); n != before {
			t.Errorf("%s: outbox rows went %d to %d, want no change", label, before, n)
		}
		if n := auditCount(r, action); n != 0 {
			t.Errorf("%s: %d %s audit rows, want none", label, n, action)
		}
	}
	star := func(id string) *resp { return owner.b.call("PUT", "/v1/trending/products/"+id, nil) }
	unstar := func(id string) *resp { return owner.b.del("/v1/trending/products/" + id) }
	reorder := func(ids []string) *resp { return owner.b.put("/v1/trending/order", map[string]any{"ids": ids}) }
	starMany := func(ids []string) *resp { return owner.b.put("/v1/trending/products", map[string]any{"ids": ids}) }

	products := make([]string, 13)
	for i := range products {
		r := owner.b.post("/v1/products", map[string]any{"name": fmt.Sprintf("%strend hat %02d", e.prefix, i+1)})
		mustCode(t, "create product", r, 201, "")
		products[i] = r.str("id")
	}
	p := products

	t.Run("star adds to the end of the rail", func(t *testing.T) {
		for i := 0; i < 3; i++ {
			expectChange(fmt.Sprintf("star %d", i+1), 204, "trending.starred", func() *resp { return star(p[i]) })
		}
		if got := e.trendOrder(); !sameIDs(got, p[:3]) {
			t.Fatalf("rail order %v, want %v", got, p[:3])
		}
		page := viewer.b.get("/v1/trending")
		mustCode(t, "read as viewer", page, 200, "")
		items := page.arr("items")
		if len(items) != 3 || page.num("max") != 12 {
			t.Fatalf("page: %s", page.body)
		}
		first := items[0].(map[string]any)
		if first["product_id"] != p[0] || first["starred_by_name"] != owner.name || first["on_store"] != false {
			t.Errorf("first item: %v", first)
		}
	})

	t.Run("starring a starred product is harmless", func(t *testing.T) {
		expectNoChange("star again", 204, "trending.starred", func() *resp { return star(p[1]) })
		if got := e.trendOrder(); !sameIDs(got, p[:3]) {
			t.Fatalf("rail order %v, want %v", got, p[:3])
		}
		expectNoChange("star unknown product", 404, "trending.starred", func() *resp { return star("00000000-0000-7000-8000-000000000000") })
	})

	t.Run("star many adds the new ones at the end and skips the starred", func(t *testing.T) {
		expectChange("star many", 204, "trending.starred", func() *resp { return starMany([]string{p[1], p[3]}) })
		if got := e.trendOrder(); !sameIDs(got, p[:4]) {
			t.Fatalf("rail order %v, want %v", got, p[:4])
		}
		expectNoChange("star many, all starred", 204, "trending.starred", func() *resp { return starMany([]string{p[0], p[3]}) })
		mustCode(t, "unstar to put it back", unstar(p[3]), 204, "")
		if got := e.trendOrder(); !sameIDs(got, p[:3]) {
			t.Fatalf("rail order %v, want %v", got, p[:3])
		}
	})

	t.Run("reorder with the right list works", func(t *testing.T) {
		want := []string{p[2], p[0], p[1]}
		expectChange("reorder", 204, "trending.reordered", func() *resp { return reorder(want) })
		if got := e.trendOrder(); !sameIDs(got, want) {
			t.Fatalf("rail order %v, want %v", got, want)
		}
	})

	t.Run("reorder with a stale list is refused", func(t *testing.T) {
		before := e.trendOrder()
		for name, ids := range map[string][]string{
			"one missing":     {p[2], p[0]},
			"one not starred": {p[2], p[0], p[3]},
			"one unknown":     {p[2], p[0], "00000000-0000-7000-8000-000000000000"},
			"one too many":    {p[2], p[0], p[1], p[3]},
			"empty":           {},
		} {
			expectNoChange(name, 409, "trending.reordered", func() *resp {
				r := reorder(ids)
				if r.code == 409 && r.errCode() != "STALE_ORDER" {
					t.Errorf("%s: code %s, want STALE_ORDER", name, r.errCode())
				}
				return r
			})
		}
		if got := e.trendOrder(); !sameIDs(got, before) {
			t.Fatalf("a refused reorder changed the rail: %v, was %v", got, before)
		}
	})

	t.Run("unstar removes it and closes the gap", func(t *testing.T) {
		// The rail is p2, p0, p1. Taking off the first leaves p0, p1 at positions 0 and 1.
		expectChange("unstar", 204, "trending.unstarred", func() *resp { return unstar(p[2]) })
		if got := e.trendOrder(); !sameIDs(got, []string{p[0], p[1]}) {
			t.Fatalf("rail order %v", got)
		}
		if n := e.queryInt(`SELECT count(*) FROM catalog.trending WHERE position IN (0, 1)`); n != 2 {
			t.Errorf("%d rows at positions 0 and 1, want 2", n)
		}
		expectNoChange("unstar again", 204, "trending.unstarred", func() *resp { return unstar(p[2]) })
	})

	t.Run("a 13th star is refused", func(t *testing.T) {
		// p0, p1 are on the rail. Add p2 and p3..p11 to reach 12.
		for _, id := range p[2:12] {
			mustCode(t, "star", star(id), 204, "")
		}
		if n := len(e.trendOrder()); n != 12 {
			t.Fatalf("%d on the rail, want 12", n)
		}
		before := outboxCount()
		r := star(p[12])
		mustCode(t, "13th star", r, 409, "TRENDING_FULL")
		if n := len(e.trendOrder()); n != 12 {
			t.Errorf("%d on the rail after the refusal, want 12", n)
		}
		if n := outboxCount(); n != before {
			t.Errorf("a refused star queued an event")
		}
		// A product already on the full rail can still be starred (nothing changes), and room opens when one goes.
		mustCode(t, "star one already there", star(p[0]), 204, "")
		mustCode(t, "make room", unstar(p[0]), 204, "")
		mustCode(t, "star the 13th", star(p[12]), 204, "")
		if got := e.trendOrder(); len(got) != 12 || got[11] != p[12] {
			t.Errorf("rail after making room: %v", got)
		}
	})

	t.Run("saving the rail words and switch", func(t *testing.T) {
		save := func(enabled bool, eyebrow, heading string) *resp {
			return owner.b.put("/v1/trending/rail", map[string]any{"enabled": enabled, "eyebrow": eyebrow, "heading": heading})
		}
		eyebrow, heading := "Test eyebrow "+e.run, "Test heading "+e.run
		r := expectChange("save rail", 200, "trending.rail_saved", func() *resp { return save(true, eyebrow, heading) })
		if r.json["enabled"] != true || r.str("eyebrow") != eyebrow || r.str("heading") != heading || r.str("updated_by_name") != owner.name {
			t.Errorf("saved rail: %s", r.body)
		}
		page := viewer.b.get("/v1/trending")
		if page.json["rail"].(map[string]any)["heading"] != heading {
			t.Errorf("the page does not show the saved heading: %s", page.body)
		}
		expectNoChange("same words again", 200, "trending.rail_saved", func() *resp { return save(true, eyebrow, heading) })
		expectChange("switch off", 200, "trending.rail_saved", func() *resp { return save(false, eyebrow, heading) })
		if on := e.queryInt(`SELECT count(*) FROM catalog.trending_rail WHERE enabled AND side = 'men'`); on != 0 {
			t.Errorf("the rail is still on")
		}
		bad := save(true, eyebrow, "   ")
		mustCode(t, "empty heading", bad, 400, "VALIDATION")
		if bad.field("heading") == "" {
			t.Errorf("no heading message: %s", bad.body)
		}
		long := save(true, strings.Repeat("e", 41), heading)
		mustCode(t, "long eyebrow", long, 400, "VALIDATION")
		if long.field("eyebrow") == "" {
			t.Errorf("no eyebrow message: %s", long.body)
		}
	})

	t.Run("each side has its own rail", func(t *testing.T) {
		men := e.trendOrder()
		hers, everyone := p[0], p[1]
		e.exec(`UPDATE catalog.products SET made_for = 'women' WHERE id = $1::uuid`, hers)
		e.exec(`UPDATE catalog.products SET made_for = 'everyone' WHERE id = $1::uuid`, everyone)
		women := func(ids ...string) *resp {
			return owner.b.put("/v1/trending/products?side=women", map[string]any{"ids": ids})
		}
		expectChange("star on her rail", 204, "trending.starred", func() *resp { return women(hers) })
		mustCode(t, "a piece for everyone", women(everyone), 204, "")
		if got := e.sideOrder("women"); !sameIDs(got, []string{hers, everyone}) {
			t.Fatalf("her rail %v", got)
		}
		if got := e.trendOrder(); !sameIDs(got, men) {
			t.Fatalf("her stars moved his rail: %v, was %v", got, men)
		}
		// A piece hangs only where it is made for, and the answer names it.
		r := women(p[2])
		mustCode(t, "his piece on her rail", r, 409, "WRONG_SIDE")
		if !strings.Contains(string(r.body), "trend hat 03") {
			t.Errorf("the refusal does not name the piece: %s", r.body)
		}
		mustCode(t, "her piece on his rail", star(hers), 409, "WRONG_SIDE")
		mustCode(t, "an unknown side", owner.b.get("/v1/trending?side=kids"), 400, "VALIDATION")

		expectChange("reorder hers", 204, "trending.reordered", func() *resp {
			return owner.b.put("/v1/trending/order?side=women", map[string]any{"ids": []string{everyone, hers}})
		})
		expectChange("her words", 200, "trending.rail_saved", func() *resp {
			return owner.b.put("/v1/trending/rail?side=women", map[string]any{"enabled": true, "eyebrow": "For her", "heading": "Her rail " + e.run})
		})
		page := viewer.b.get("/v1/trending?side=women")
		if page.str("side") != "women" || page.json["rail"].(map[string]any)["heading"] != "Her rail "+e.run || len(page.arr("items")) != 2 {
			t.Errorf("her page: %s", page.body)
		}
		if his := viewer.b.get("/v1/trending"); strings.Contains(string(his.body), "Her rail") || his.str("side") != "men" {
			t.Errorf("his page shows her rail: %s", his.body)
		}
		// The views the store reads today still answer his rail only, one row.
		for _, view := range []string{"trending_rail_v1", "trending_rail_v2"} {
			if n := e.queryInt(`SELECT count(*) FROM content_public.` + view); n != 1 {
				t.Errorf("%s has %d rows, want 1", view, n)
			}
		}
		expectChange("unstar hers", 204, "trending.unstarred", func() *resp { return owner.b.del("/v1/trending/products/" + everyone + "?side=women") })
		if got := e.sideOrder("women"); !sameIDs(got, []string{hers}) {
			t.Errorf("her rail after taking one off: %v", got)
		}
		mustCode(t, "viewer on her rail", viewer.b.put("/v1/trending/products?side=women", map[string]any{"ids": []string{everyone}}), 403, "FORBIDDEN")
	})

	t.Run("a role without catalog.manage is refused", func(t *testing.T) {
		before, order := outboxCount(), e.trendOrder()
		for label, r := range map[string]*resp{
			"star":      viewer.b.call("PUT", "/v1/trending/products/"+p[1], nil),
			"star many": viewer.b.put("/v1/trending/products", map[string]any{"ids": []string{p[4]}}),
			"unstar":    viewer.b.del("/v1/trending/products/" + p[1]),
			"reorder":   viewer.b.put("/v1/trending/order", map[string]any{"ids": order}),
			"rail":      viewer.b.put("/v1/trending/rail", map[string]any{"enabled": true, "eyebrow": "x", "heading": "x"}),
		} {
			if r.code != 403 || r.errCode() != "FORBIDDEN" {
				t.Errorf("%s as viewer: %d %s, want 403 FORBIDDEN", label, r.code, r.body)
			}
		}
		if r := e.newBrowser().get("/v1/trending"); r.code != 401 {
			t.Errorf("signed out: %d", r.code)
		}
		if got := e.trendOrder(); !sameIDs(got, order) || outboxCount() != before {
			t.Errorf("a refused write changed the rail")
		}
	})
}
