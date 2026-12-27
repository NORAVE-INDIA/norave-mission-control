package app_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// TestSeasonResultHTTP puts a Christmas look on a quiet stretch of past days, records visits the way the store does,
// and checks the season's numbers against Visitors and the Funnel on the very range the card links to (W6).
func TestSeasonResultHTTP(t *testing.T) {
	e := newEnv(t)
	store, err := pgx.Connect(context.Background(), os.Getenv("PEER_DATABASE_URL"))
	if err != nil {
		t.Fatalf("connect as the store role: %v", err)
	}
	t.Cleanup(func() { _ = store.Close(context.Background()) })

	day := func(back, h int) time.Time {
		d := time.Now().In(istZone).AddDate(0, 0, -back)
		return time.Date(d.Year(), d.Month(), d.Day(), h, 0, 0, 0, istZone)
	}
	// Whatever this database published lately would count too, so its versions step out of the window for the test.
	e.exec(`UPDATE content.site_versions SET published_at = published_at - interval '400 days' WHERE status <> 'draft'`)
	t.Cleanup(func() {
		e.exec(`DELETE FROM content.site_versions WHERE version >= 900000`)
		e.exec(`UPDATE content.site_versions SET published_at = published_at + interval '400 days' WHERE status <> 'draft'`)
	})
	for i, v := range []struct {
		look string
		at   time.Time
	}{{"christmas", day(40, 9)}, {"off", day(38, 20)}} {
		e.exec(`INSERT INTO content.site_versions (version, status, payload, published_at) VALUES ($1::int, 'archived', jsonb_build_object('season', jsonb_build_object('look', $2::text)), $3::timestamptz)`,
			900000+i, v.look, v.at)
	}

	var visits []string
	visit := func(start time.Time, events ...[2]string) {
		t.Helper()
		var id string
		if err := store.QueryRow(context.Background(),
			`INSERT INTO analytics.visits (day_id, started_at, last_at, landing_path, last_path, source, device)
			 VALUES ($1::text, $2::timestamptz, $2::timestamptz, '/', '/', 'instagram', 'phone') RETURNING id::text`,
			"test-"+e.run+"-"+randHex(8), start).Scan(&id); err != nil {
			t.Fatalf("seed a visit: %v", err)
		}
		visits = append(visits, id)
		for _, ev := range events {
			if _, err := store.Exec(context.Background(),
				`INSERT INTO analytics.events (visit_id, name, path, props, occurred_at) VALUES ($1::uuid, $2::text, '/', $3::jsonb, $4::timestamptz)`,
				id, ev[0], ev[1], start); err != nil {
				t.Fatalf("seed an event: %v", err)
			}
		}
	}
	t.Cleanup(func() {
		_, _ = store.Exec(context.Background(), `DELETE FROM analytics.events WHERE visit_id = ANY($1::uuid[])`, visits)
		_, _ = store.Exec(context.Background(), `DELETE FROM analytics.visits WHERE id = ANY($1::uuid[])`, visits)
	})
	slug := `{"slug":"test-belt"}`
	visit(day(42, 11), [2]string{"product_view", slug})
	visit(day(40, 11), [2]string{"product_view", slug}, [2]string{"bag_add", slug}, [2]string{"lights", `{"on":false}`}, [2]string{"lights", `{"on":true}`})
	visit(day(38, 0), [2]string{"page_view", `{}`}, [2]string{"lights", `{"on":true}`})

	from, to := day(40, 0).Format("2006-01-02"), day(38, 0).Format("2006-01-02")
	q := "?from=" + from + "&to=" + to
	for _, role := range []string{auth.RoleOwner, auth.RoleAdmin, auth.RoleEditor, auth.RoleOperations, auth.RoleFinance, auth.RoleViewer} {
		p := e.join(role)
		r := p.b.get("/v1/analytics/season")
		mustCode(t, role+" season", r, 200, "")
		looks := r.arr("looks")
		if len(looks) != 1 {
			t.Fatalf("%s: looks %s", role, r.body)
		}
		l := looks[0].(map[string]any)
		f := p.b.get("/v1/analytics/funnel" + q)
		mustCode(t, "funnel", f, 200, "")
		steps := map[string]any{}
		for _, s := range f.arr("steps") {
			m := s.(map[string]any)
			steps[m["key"].(string)] = m["count"]
		}
		all, dark := p.b.get("/v1/analytics/visits"+q), p.b.get("/v1/analytics/visits"+q+"&did=lights_off")
		if l["look"] != "christmas" || l["from"] != from || l["to"] != to || l["running"] != false ||
			l["visits"] != all.num("total") || l["visits"] != steps["visits"] || l["products"] != steps["product"] || l["bags"] != steps["bag"] ||
			l["lights_off"] != dark.num("total") || l["visits"].(float64) < 2 || l["lights_off"] != float64(1) || len(dark.arr("visits")) != 1 {
			t.Errorf("%s: season %v, funnel %v, visitors %v, lights off %v", role, l, steps, all.num("total"), dark.num("total"))
		}
		if b, _ := l["before"].(map[string]any); b == nil || b["to"] != day(41, 0).Format("2006-01-02") || b["visits"].(float64) < 1 {
			t.Errorf("%s: before %v", role, l["before"])
		}
	}
	if r := e.newBrowser().get("/v1/analytics/season"); r.code != 401 {
		t.Errorf("signed out: %d", r.code)
	}
	owner := e.join(auth.RoleOwner)
	if r := owner.b.get("/v1/analytics/visits" + q + "&did=sang"); r.code != 400 || r.errCode() != "VALIDATION" {
		t.Errorf("an unknown deed: %d %s", r.code, r.body)
	}
}
