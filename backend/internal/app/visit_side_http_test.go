package app_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// TestVisitSideHTTP seeds one quiet test day (63 days back) with a visit of every kind, then checks that each number
// about the men's and the women's side opens a list of exactly that many visits (H7b).
func TestVisitSideHTTP(t *testing.T) {
	e := newEnv(t)
	store, err := pgx.Connect(context.Background(), os.Getenv("PEER_DATABASE_URL"))
	if err != nil {
		t.Fatalf("connect as the store role: %v", err)
	}
	t.Cleanup(func() { _ = store.Close(context.Background()) })

	day := time.Now().In(istZone).AddDate(0, 0, -63)
	noon := time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, istZone)
	var visits []string
	t.Cleanup(func() {
		_, _ = store.Exec(context.Background(), `DELETE FROM analytics.events WHERE visit_id = ANY($1::uuid[])`, visits)
		_, _ = store.Exec(context.Background(), `DELETE FROM analytics.visits WHERE id = ANY($1::uuid[])`, visits)
	})
	// Two to the men's side, one to the women's, one to both, one to neither. The women's visit and the one to both open a piece.
	for _, v := range []struct {
		side   string
		opened bool
	}{{"men", false}, {"men", false}, {"women", true}, {"both", true}, {"", false}} {
		var id string
		if err := store.QueryRow(context.Background(),
			`INSERT INTO analytics.visits (day_id, started_at, last_at, landing_path, last_path, source, device, side)
			 VALUES ($1::text, $2::timestamptz, $2::timestamptz, '/', '/', 'direct', 'phone', NULLIF($3::text, '')) RETURNING id::text`,
			"test-"+e.run+"-"+randHex(8), noon, v.side).Scan(&id); err != nil {
			t.Fatalf("seed a visit: %v", err)
		}
		visits = append(visits, id)
		if v.opened {
			if _, err := store.Exec(context.Background(),
				`INSERT INTO analytics.events (visit_id, name, path, props, occurred_at) VALUES ($1::uuid, 'product_view', '/products/test-side', '{"slug":"test-side"}', $2::timestamptz)`, id, noon); err != nil {
				t.Fatalf("seed an event: %v", err)
			}
		}
	}

	owner, viewer := e.join(auth.RoleOwner), e.join(auth.RoleViewer)
	q := "?from=" + day.Format("2006-01-02") + "&to=" + day.Format("2006-01-02")
	step := func(r *resp, key string) float64 {
		for _, s := range r.arr("steps") {
			if m := s.(map[string]any); m["key"] == key {
				return m["count"].(float64)
			}
		}
		return -1
	}

	for _, c := range []struct {
		side             string
		visits, products float64
	}{{"", 5, 2}, {"men", 3, 1}, {"women", 2, 2}, {"both", 1, 1}, {"none", 1, 0}} {
		list := owner.b.get("/v1/analytics/visits" + q + "&side=" + c.side)
		mustCode(t, "visits "+c.side, list, 200, "")
		if list.num("total") != c.visits || len(list.arr("visits")) != int(c.visits) {
			t.Errorf("%q list: %v of %v", c.side, list.num("total"), c.visits)
		}
		for _, it := range list.arr("visits") {
			got := it.(map[string]any)["side"].(string)
			if c.side != "" && got != c.side && got != "both" && (c.side != "none" || got != "") {
				t.Errorf("%q list holds a visit of %q", c.side, got)
			}
		}
		funnel := owner.b.get("/v1/analytics/funnel" + q + "&side=" + c.side)
		mustCode(t, "funnel "+c.side, funnel, 200, "")
		if step(funnel, "visits") != c.visits || step(funnel, "product") != c.products {
			t.Errorf("%q funnel: %v visits, %v opened a product", c.side, step(funnel, "visits"), step(funnel, "product"))
		}
	}

	days := owner.b.get("/v1/analytics/days" + q)
	mustCode(t, "days", days, 200, "")
	if d := days.arr("days")[0].(map[string]any); d["visits"] != float64(5) || d["men"] != float64(3) || d["women"] != float64(2) {
		t.Errorf("the day's sides: %v", d)
	}

	split := owner.b.get("/v1/analytics/demand/audience" + q + "&by=side")
	mustCode(t, "audience by side", split, 200, "")
	rows := map[string]float64{}
	for _, it := range split.arr("rows") {
		m := it.(map[string]any)
		rows[m["label"].(string)] = m["visits"].(float64)
	}
	if rows["Men only"] != 2 || rows["Women only"] != 1 || rows["Both sides"] != 1 || rows["Neither side"] != 1 {
		t.Errorf("each visit is in one group: %v", rows)
	}

	one := owner.b.get("/v1/analytics/visits/" + visits[3])
	mustCode(t, "one visit", one, 200, "")
	if one.str("visit", "side") != "both" {
		t.Errorf("one visit's side: %s", one.body)
	}

	for _, path := range []string{"/v1/analytics/visits" + q + "&side=women", "/v1/analytics/funnel" + q + "&side=women"} {
		if r := viewer.b.get(path); r.code != 200 {
			t.Errorf("viewer %s: %d", path, r.code)
		}
		if r := e.newBrowser().get(path); r.code != 401 {
			t.Errorf("signed out %s: %d", path, r.code)
		}
	}
	for _, path := range []string{"/v1/analytics/visits" + q + "&side=kids", "/v1/analytics/funnel" + q + "&side=kids"} {
		if r := owner.b.get(path); r.code != 400 || r.errCode() != "VALIDATION" {
			t.Errorf("an unknown side %s: %d %s", path, r.code, r.body)
		}
	}
}
