package app_test

import (
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// Delivery settings (S9c) through the real router and database. ops.delivery_settings is append only, so each run
// adds two versions (a change and the change back), leaves the settings as they were, and checks only relative
// changes: a version goes up by one, a save with nothing new adds nothing.
func TestDeliveryHTTP(t *testing.T) {
	e := newEnv(t)
	owner, admin := e.join(auth.RoleOwner), e.join(auth.RoleAdmin)
	others := map[string]*person{"operations": e.join(auth.RoleOperations), "finance": e.join(auth.RoleFinance), "editor": e.join(auth.RoleEditor), "viewer": e.join(auth.RoleViewer)}

	read := func() (int, map[string]any) {
		r := owner.b.get("/v1/delivery")
		mustCode(t, "read delivery", r, 200, "")
		return int(r.num("version")), map[string]any{"ready_min_days": r.json["ready_min_days"], "ready_max_days": r.json["ready_max_days"],
			"road_days": r.json["road_days"], "courier_min_days": r.json["courier_min_days"], "courier_max_days": r.json["courier_max_days"], "couriers": r.json["couriers"]}
	}
	saved := func(r *resp) int {
		return e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE request_id = $1::text AND action = 'delivery.saved'`, r.header.Get("X-Request-ID"))
	}
	version, form := read()

	t.Run("everyone reads, only owners and admins save", func(t *testing.T) {
		for role, p := range others {
			if r := p.b.get("/v1/delivery"); r.code != 200 {
				t.Errorf("%s read: %d %s", role, r.code, r.body)
			}
			if r := p.b.put("/v1/delivery", form); r.code != 403 || r.errCode() != "FORBIDDEN" {
				t.Errorf("%s save: %d %s, want 403 FORBIDDEN", role, r.code, r.body)
			}
		}
		if r := e.newBrowser().get("/v1/delivery"); r.code != 401 {
			t.Errorf("signed out: %d", r.code)
		}
		r := admin.b.put("/v1/delivery", form)
		mustCode(t, "admin saves the same", r, 200, "")
		if v, _ := read(); v != version || saved(r) != 0 {
			t.Errorf("a save with nothing new added a version (%d to %d) or an audit row", version, v)
		}
	})

	t.Run("a bad form is refused with fields and adds nothing", func(t *testing.T) {
		r := owner.b.put("/v1/delivery", map[string]any{"ready_min_days": 4, "ready_max_days": 2, "couriers": []any{}})
		mustCode(t, "bad form", r, 422, "VALIDATION")
		if r.field("ready_max_days") == "" || r.field("couriers") == "" {
			t.Errorf("fields: %s", r.body)
		}
		if v, _ := read(); v != version {
			t.Errorf("a refused save added a version")
		}
		// Courier days (19f3) out of order are refused after the range check, on the second number.
		r = owner.b.put("/v1/delivery", map[string]any{"ready_min_days": form["ready_min_days"], "ready_max_days": form["ready_max_days"], "couriers": form["couriers"],
			"courier_min_days": 5, "courier_max_days": 4})
		mustCode(t, "courier days out of order", r, 422, "VALIDATION")
		if r.field("courier_max_days") == "" {
			t.Errorf("courier fields: %s", r.body)
		}
		// Only the quickest sent, past the saved slowest: the saved day fills in and the pair is refused the same way.
		if slowest := form["courier_max_days"].(float64); slowest < 30 {
			r = owner.b.put("/v1/delivery", map[string]any{"ready_min_days": form["ready_min_days"], "ready_max_days": form["ready_max_days"], "couriers": form["couriers"],
				"courier_min_days": slowest + 1})
			mustCode(t, "quickest past the saved slowest", r, 422, "VALIDATION")
			if r.field("courier_max_days") == "" {
				t.Errorf("one side sent: %s", r.body)
			}
		}
		if v, _ := read(); v != version {
			t.Errorf("a refused courier save added a version")
		}
	})

	t.Run("a change adds one version and one audit row, and the change back restores it", func(t *testing.T) {
		// Long on the road (13b-3a) changes with it: 10 days, or 9 if it is 10 already.
		changed := map[string]any{"ready_min_days": form["ready_min_days"], "couriers": form["couriers"], "road_days": 10.0}
		if form["road_days"] == 10.0 {
			changed["road_days"] = 9.0
		}
		if form["ready_max_days"].(float64) < 30 {
			changed["ready_max_days"] = form["ready_max_days"].(float64) + 1
		} else {
			changed["ready_max_days"] = form["ready_max_days"].(float64) - 1
		}
		// The courier's slowest day (19f3) moves too: one more, or one less at 30.
		changed["courier_max_days"] = form["courier_max_days"].(float64) + 1
		if form["courier_max_days"] == 30.0 {
			changed["courier_max_days"], changed["courier_min_days"] = 29.0, min(form["courier_min_days"].(float64), 29)
		}
		r := owner.b.put("/v1/delivery", changed)
		mustCode(t, "change", r, 200, "")
		if v, _ := read(); v != version+1 || saved(r) != 1 || r.num("ready_max_days") != changed["ready_max_days"] || r.num("road_days") != changed["road_days"] ||
			r.num("courier_max_days") != changed["courier_max_days"] {
			t.Fatalf("change: version %d (was %d), audit %d, body %s", v, version, saved(r), r.body)
		}
		back := owner.b.put("/v1/delivery", form)
		mustCode(t, "change back", back, 200, "")
		if v, now := read(); v != version+2 || now["ready_max_days"] != form["ready_max_days"] || now["road_days"] != form["road_days"] ||
			now["courier_max_days"] != form["courier_max_days"] {
			t.Errorf("change back: version %d, max %v", v, now["ready_max_days"])
		}
	})
}
