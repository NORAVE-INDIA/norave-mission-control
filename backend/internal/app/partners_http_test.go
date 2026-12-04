package app_test

import (
	"context"
	"slices"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// Phase 9a: the owner chooses the partners and their shares with a fresh code; a partner whose role has no money (an
// editor) gets expenses in their session at once; anyone else is refused; a page opened before a change is refused;
// shares that do not add up are refused.
func TestPartnersHTTP(t *testing.T) {
	e := newEnv(t)
	owner, admin, editor, viewer := e.join(auth.RoleOwner), e.join(auth.RoleAdmin), e.join(auth.RoleEditor), e.join(auth.RoleViewer)
	t.Cleanup(func() {
		// The test's partner rows go entirely (as the test's people do), so the development database's Partners page is
		// left as it was found, with no "Partners before" from tests.
		_, _ = e.mig.Exec(context.Background(), `DELETE FROM finance.partners WHERE staff_user_id = ANY($1::uuid[])`, []string{owner.id, editor.id, admin.id})
	})

	perms := func(p *person) []string {
		t.Helper()
		r := p.b.get("/v1/auth/session")
		mustCode(t, "session", r, 200, "")
		var out []string
		for _, v := range r.json["permissions"].([]any) {
			out = append(out, v.(string))
		}
		return out
	}
	revision := func() int {
		r := owner.b.get("/v1/partners")
		mustCode(t, "partners", r, 200, "")
		return int(r.json["revision"].(float64))
	}
	if slices.Contains(perms(editor), "expenses.view") {
		t.Fatal("an editor who is not a partner already sees expenses")
	}
	if r := editor.b.get("/v1/partners"); r.code != 403 {
		t.Errorf("an editor who is not a partner read the partners: %d", r.code)
	}

	rev := revision()
	body := map[string]any{"revision": rev, "equal": true, "partners": []map[string]any{{"staff_id": owner.id}, {"staff_id": editor.id}}}
	if r := admin.b.call("PUT", "/v1/partners", body); r.code != 403 {
		t.Errorf("an admin chose the partners: %d", r.code)
	}
	if r := owner.b.call("PUT", "/v1/partners", body); r.code != 403 || r.errCode() != "STEP_UP_REQUIRED" {
		t.Errorf("the owner without a fresh code: %d %s", r.code, r.errCode())
	}
	e.stepUp(owner, owner.b)
	r := owner.b.call("PUT", "/v1/partners", body)
	if r.code != 200 {
		t.Fatalf("set partners: %d %s", r.code, r.body)
	}
	ps := r.json["partners"].([]any)
	if len(ps) != 2 || ps[0].(map[string]any)["share_bp"] != float64(5000) || r.json["equal"] != true {
		t.Errorf("partners = %s", r.body)
	}
	// The editor is a partner now: expenses in their session (the menu, the screens) and the partners readable.
	if p := perms(editor); !slices.Contains(p, "expenses.view") || !slices.Contains(p, "expenses.manage") || slices.Contains(p, "partners.manage") {
		t.Errorf("a partner who is an editor has %v", p)
	}
	if r := editor.b.get("/v1/partners"); r.code != 200 || r.json["people"] != nil {
		t.Errorf("a partner reads the partners without the team list: %d %v", r.code, r.json["people"])
	}
	if slices.Contains(perms(viewer), "expenses.view") {
		t.Error("a viewer who is not a partner sees expenses")
	}

	// Disabling a partner's sign in does not end the partnership: the owner can still save with them kept.
	if _, err := e.mig.Exec(context.Background(), `UPDATE admin.staff_users SET status = 'disabled' WHERE id = $1::uuid`, editor.id); err != nil {
		t.Fatal(err)
	}
	keep := map[string]any{"revision": rev + 1, "equal": true, "partners": []map[string]any{{"staff_id": owner.id}, {"staff_id": editor.id}}}
	if r := owner.b.call("PUT", "/v1/partners", keep); r.code != 200 {
		t.Fatalf("keeping a partner whose sign in was disabled: %d %s", r.code, r.body)
	}
	rev++
	if _, err := e.mig.Exec(context.Background(), `UPDATE admin.staff_users SET status = 'active' WHERE id = $1::uuid`, editor.id); err != nil {
		t.Fatal(err)
	}

	// A page opened before that change is refused; shares that do not add to 100 percent are refused.
	if r := owner.b.call("PUT", "/v1/partners", body); r.code != 409 {
		t.Errorf("saving over a change made since: %d %s", r.code, r.body)
	}
	set := map[string]any{"revision": rev + 1, "equal": false, "partners": []map[string]any{{"staff_id": owner.id, "share_bp": 6000}, {"staff_id": editor.id, "share_bp": 3000}}}
	if r := owner.b.call("PUT", "/v1/partners", set); r.code != 422 {
		t.Errorf("shares adding to 90%%: %d %s", r.code, r.body)
	}
	set["partners"] = []map[string]any{{"staff_id": owner.id, "share_bp": 6000}, {"staff_id": admin.id, "share_bp": 4000}}
	r = owner.b.call("PUT", "/v1/partners", set)
	if r.code != 200 || len(r.json["past"].([]any)) < 1 {
		t.Fatalf("owner and admin at 60 and 40: %d %s", r.code, r.body)
	}
	// The editor is no longer a partner: expenses go from their session at once, and their row is kept as past.
	if slices.Contains(perms(editor), "expenses.view") {
		t.Error("an editor who stopped being a partner still sees expenses")
	}
	if n := e.queryInt(`SELECT count(*)::int FROM finance.partners WHERE staff_user_id = $1 AND NOT active AND share_bp = 0 AND left_at IS NOT NULL`, editor.id); n != 1 {
		t.Errorf("the editor's partner row is not kept as past: %d", n)
	}
	if n := e.queryInt(`SELECT count(*)::int FROM admin.audit_log WHERE action = 'partners.set' AND actor_id = $1::uuid`, owner.id); n != 3 {
		t.Errorf("%d audit rows for setting partners, want 3", n)
	}
}
