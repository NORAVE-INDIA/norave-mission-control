package app_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// TestDemandHTTP seeds one quiet test day (60 days back, before the store counted anyone) the way the store records
// visits, then checks the Demand board against Visitors and the Funnel for the same day.
func TestDemandHTTP(t *testing.T) {
	e := newEnv(t)
	url := os.Getenv("PEER_DATABASE_URL")
	if url == "" {
		t.Fatal("PEER_DATABASE_URL is empty")
	}
	store, err := pgx.Connect(context.Background(), url)
	if err != nil {
		t.Fatalf("connect as the store role: %v", err)
	}
	t.Cleanup(func() { _ = store.Close(context.Background()) })

	slug := "test-" + e.run + "-demand-belt"
	coll := "test-" + e.run + "-demand-coll"
	empty := "test-" + e.run + "-demand-empty"
	prod := e.queryStr(`INSERT INTO catalog.products (slug, name, status) VALUES ($1::text, $2::text, 'active') RETURNING id::text`, slug, "Test Demand Belt "+e.run)
	cid := e.queryStr(`INSERT INTO catalog.collections (slug, name, position, status) VALUES ($1::text, $2::text, 9998, 'active') RETURNING id::text`, coll, "Test Demand Collection "+e.run)
	eid := e.queryStr(`INSERT INTO catalog.collections (slug, name, position, status) VALUES ($1::text, $2::text, 9999, 'active') RETURNING id::text`, empty, "Test Demand Empty "+e.run)
	e.exec(`INSERT INTO catalog.collection_products (collection_id, product_id, position) VALUES ($1::uuid, $2::uuid, 0)`, cid, prod)

	day := time.Now().In(istZone).AddDate(0, 0, -60)
	at := func(h, m int) time.Time { return time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, istZone) }
	var visits []string
	visit := func(start time.Time, source, device string) string {
		t.Helper()
		var id string
		if err := store.QueryRow(context.Background(),
			`INSERT INTO analytics.visits (day_id, started_at, last_at, landing_path, last_path, source, device)
			 VALUES ($1::text, $2::timestamptz, $2::timestamptz, '/', '/', $3::text, $4::text) RETURNING id::text`,
			"test-"+e.run+"-"+randHex(8), start, source, device).Scan(&id); err != nil {
			t.Fatalf("seed a visit: %v", err)
		}
		visits = append(visits, id)
		return id
	}
	event := func(v, name, path, props string, when time.Time) {
		t.Helper()
		if _, err := store.Exec(context.Background(),
			`INSERT INTO analytics.events (visit_id, name, path, props, occurred_at) VALUES ($1::uuid, $2::text, $3::text, $4::jsonb, $5::timestamptz)`,
			v, name, path, props, when); err != nil {
			t.Fatalf("seed an event: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = store.Exec(context.Background(), `DELETE FROM analytics.events WHERE visit_id = ANY($1::uuid[])`, visits)
		_, _ = store.Exec(context.Background(), `DELETE FROM analytics.visits WHERE id = ANY($1::uuid[])`, visits)
		e.exec(`DELETE FROM catalog.collection_products WHERE collection_id = $1::uuid`, cid)
		e.exec(`DELETE FROM catalog.collections WHERE id = ANY($1::uuid[])`, []string{cid, eid})
		e.exec(`DELETE FROM catalog.products WHERE id = $1::uuid`, prod)
	})

	pp := "/products/" + slug
	sp := fmt.Sprintf(`{"slug":%q}`, slug)
	// 7:10 PM from Instagram on a phone: the collection, the belt for 30 s, size M, joins the belt's list.
	v1 := visit(at(19, 10), "instagram", "phone")
	event(v1, "collection_view", "/collections/"+coll, fmt.Sprintf(`{"slug":%q}`, coll), at(19, 10))
	event(v1, "product_view", pp, sp, at(19, 11))
	event(v1, "size_pick", pp, fmt.Sprintf(`{"slug":%q,"size":"M"}`, slug), at(19, 11))
	event(v1, "list_join", pp, fmt.Sprintf(`{"list":"product","slug":%q}`, slug), at(19, 12))
	event(v1, "page_leave", pp, `{"ms":30000,"depth":80}`, at(19, 12))
	// 10 AM, typed address on a computer: the collection, the belt for 10 s.
	v2 := visit(at(10, 0), "direct", "computer")
	event(v2, "collection_view", "/collections/"+coll, fmt.Sprintf(`{"slug":%q}`, coll), at(10, 0))
	event(v2, "product_view", pp, sp, at(10, 1))
	event(v2, "page_leave", pp, `{"ms":10000,"depth":40}`, at(10, 1))
	// 7:40 PM from Instagram: the home page only.
	v3 := visit(at(19, 40), "instagram", "phone")
	event(v3, "page_view", "/", `{}`, at(19, 40))

	owner, viewer := e.join(auth.RoleOwner), e.join(auth.RoleViewer)
	q := "?from=" + day.Format("2006-01-02") + "&to=" + day.Format("2006-01-02")

	t.Run("roles", func(t *testing.T) {
		for _, path := range []string{"/v1/analytics/demand" + q, "/v1/analytics/demand/audience" + q, "/v1/analytics/today"} {
			if r := viewer.b.get(path); r.code != 200 {
				t.Errorf("viewer %s: %d %s", path, r.code, r.body)
			}
			if r := e.newBrowser().get(path); r.code != 401 {
				t.Errorf("signed out %s: %d", path, r.code)
			}
		}
	})

	t.Run("the board agrees with Visitors and the Funnel", func(t *testing.T) {
		d := owner.b.get("/v1/analytics/demand" + q)
		mustCode(t, "demand", d, 200, "")
		v := owner.b.get("/v1/analytics/visits" + q)
		f := owner.b.get("/v1/analytics/funnel" + q)
		mustCode(t, "visits", v, 200, "")
		mustCode(t, "funnel", f, 200, "")
		steps := map[string]float64{}
		for _, s := range f.arr("steps") {
			m := s.(map[string]any)
			steps[m["key"].(string)] = m["count"].(float64)
		}
		if d.num("totals", "visits") != 3 || v.num("total") != 3 || steps["visits"] != 3 {
			t.Errorf("visits: board %v, visitors %v, funnel %v", d.num("totals", "visits"), v.num("total"), steps["visits"])
		}
		if d.num("totals", "product_visits") != 2 || steps["product"] != 2 {
			t.Errorf("product visits: board %v, funnel %v", d.num("totals", "product_visits"), steps["product"])
		}
		if d.num("totals", "joins") != 1 || steps["bag"] != 1 || d.num("threshold") != 100 {
			t.Errorf("joins: board %v, funnel %v, threshold %v", d.num("totals", "joins"), steps["bag"], d.num("threshold"))
		}

		var p, c, ec map[string]any
		for _, it := range d.arr("products") {
			if m := it.(map[string]any); m["id"] == prod {
				p = m
			}
		}
		for _, it := range d.arr("collections") {
			switch m := it.(map[string]any); m["id"] {
			case cid:
				c = m
			case eid:
				ec = m
			}
		}
		if p == nil || p["visits"] != float64(2) || p["seconds"] != float64(20) || p["sizes"] != float64(1) || p["joins"] != float64(1) || p["sell_state"] != "notify" ||
			p["wanted"] != float64(1) || p["thumb_url"] == nil {
			t.Errorf("product row: %v", p)
		}
		if c == nil || c["pieces"] != float64(1) || c["visits"] != float64(2) || c["product_visits"] != float64(2) || c["joins"] != float64(1) {
			t.Errorf("collection row: %v", c)
		}
		if ec == nil || ec["pieces"] != float64(0) || ec["visits"] != float64(0) {
			t.Errorf("a collection with no pieces is listed with pieces 0: %v", ec)
		}
		var opt map[string]any
		for _, it := range d.arr("options") {
			if m := it.(map[string]any); m["slug"] == slug && m["kind"] == "size" {
				opt = m
			}
		}
		if opt == nil || opt["value"] != "M" || opt["visits"] != float64(1) || opt["name"] != "Test Demand Belt "+e.run {
			t.Errorf("option row: %v", opt)
		}
	})

	t.Run("the audience", func(t *testing.T) {
		src := owner.b.get("/v1/analytics/demand/audience" + q + "&by=source")
		mustCode(t, "by source", src, 200, "")
		rows := map[string]map[string]any{}
		for _, it := range src.arr("rows") {
			m := it.(map[string]any)
			rows[m["key"].(string)] = m
		}
		ig := rows["instagram"]
		if ig == nil || ig["label"] != "Instagram" || ig["visits"] != float64(2) || ig["product_visits"] != float64(1) || ig["joins"] != float64(1) {
			t.Errorf("instagram row: %v", ig)
		}
		if top, _ := ig["top_product"].(map[string]any); top == nil || top["slug"] != slug || top["visits"] != float64(1) {
			t.Errorf("instagram top product: %v", ig["top_product"])
		}
		if d := rows["direct"]; d == nil || d["label"] != "A typed address" || d["visits"] != float64(1) {
			t.Errorf("direct row: %v", d)
		}

		hr := owner.b.get("/v1/analytics/demand/audience" + q + "&by=hour")
		mustCode(t, "by hour", hr, 200, "")
		hours := hr.arr("rows")
		if len(hours) != 24 {
			t.Fatalf("24 hours: %d", len(hours))
		}
		if h := hours[19].(map[string]any); h["label"] != "7 PM" || h["visits"] != float64(2) {
			t.Errorf("7 PM in IST: %v", h)
		}
		if h := hours[10].(map[string]any); h["label"] != "10 AM" || h["visits"] != float64(1) {
			t.Errorf("10 AM in IST: %v", h)
		}
		if r := owner.b.get("/v1/analytics/demand/audience" + q + "&by=postcode"); r.code != 400 || r.errCode() != "VALIDATION" {
			t.Errorf("unknown split: %d %s", r.code, r.body)
		}
	})

	t.Run("the chart series", func(t *testing.T) {
		days := owner.b.get("/v1/analytics/days" + q)
		mustCode(t, "days", days, 200, "")
		ds := days.arr("days")
		if len(ds) != 1 {
			t.Fatalf("one day: %s", days.body)
		}
		if d := ds[0].(map[string]any); d["day"] != day.Format("2006-01-02") || d["visits"] != float64(3) || d["product_visits"] != float64(2) || d["joins"] != float64(1) {
			t.Errorf("the test day: %v", d)
		}
		heat := owner.b.get("/v1/analytics/heat" + q)
		mustCode(t, "heat", heat, 200, "")
		cells := heat.arr("cells")
		wd := int(day.Weekday()+6)%7 + 1 // Monday is 1
		if len(cells) != 168 || heat.num("max") != 2 {
			t.Fatalf("heat: %d cells, max %v", len(cells), heat.num("max"))
		}
		if c := cells[(wd-1)*24+19].(map[string]any); c["visits"] != float64(2) || c["hour"] != float64(19) {
			t.Errorf("7 PM on the test day: %v", c)
		}
		mins := owner.b.get("/v1/analytics/live/minutes")
		mustCode(t, "minutes", mins, 200, "")
		if len(mins.arr("minutes")) != 60 {
			t.Errorf("60 minutes: %s", mins.body)
		}
		if r := viewer.b.get("/v1/analytics/heat" + q); r.code != 200 {
			t.Errorf("viewer heat: %d", r.code)
		}
		if r := e.newBrowser().get("/v1/analytics/days" + q); r.code != 401 {
			t.Errorf("signed out days: %d", r.code)
		}
	})

	t.Run("ranges", func(t *testing.T) {
		long := "?from=" + day.AddDate(0, 0, -100).Format("2006-01-02") + "&to=" + day.AddDate(0, 0, 100).Format("2006-01-02")
		if r := owner.b.get("/v1/analytics/demand" + long); r.code != 400 || r.errCode() != "VALIDATION" {
			t.Errorf("over six months: %d %s", r.code, r.body)
		}
		r := owner.b.get("/v1/analytics/today")
		mustCode(t, "today", r, 200, "")
		if r.num("live") < 0 || r.num("visitors") < 0 || r.num("joins") < 0 {
			t.Errorf("today: %s", r.body)
		}
	})
}
