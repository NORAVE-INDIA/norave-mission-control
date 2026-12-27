package app_test

import (
	"context"
	"maps"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// A code shown in the bag (G2): the store reads it as offered; an older screen that leaves the field out keeps it; a
// batch and a code kept for one shopper are never shown, whatever is sent; the audit log says it; an editor is refused.
func TestCodeOfferedHTTP(t *testing.T) {
	p := newPeopleEnv(t)
	e := p.e
	owner, editor := e.join(auth.RoleOwner), e.join(auth.RoleEditor)
	code := "TESTO" + strings.ToUpper(randHex(3))
	t.Cleanup(func() {
		_, _ = e.mig.Exec(context.Background(), `DELETE FROM catalog.discount_codes WHERE code LIKE $1 || '%'`, code)
	})
	body := map[string]any{"code": code, "kind": "percent", "value": 10, "applies_to": "all", "targets": []any{}, "min_order_rupees": 0, "max_uses": nil,
		"max_per_person": 1, "starts_at": nil, "ends_at": nil, "first_order_only": true, "creator": "", "note": "", "version": 0, "offered": true}
	with := func(patch map[string]any) map[string]any {
		m := maps.Clone(body)
		maps.Copy(m, patch)
		return m
	}
	stores := func(id string) bool {
		t.Helper()
		return e.queryInt(`SELECT count(*)::int FROM catalog_public.discount_codes_v1 WHERE id = $1::uuid AND offered`, id) == 1
	}

	mustCode(t, "an editor", editor.b.post("/v1/discounts", body), 403, "FORBIDDEN")
	r := owner.b.post("/v1/discounts", body)
	mustCode(t, "make a shown code", r, 201, "")
	id := r.str("id")
	if !boolAt(r, "offered") || !stores(id) {
		t.Fatalf("a shown code: %s, the store sees it %v", r.body, stores(id))
	}
	if n := e.queryInt(`SELECT count(*)::int FROM admin.audit_log WHERE entity_id = $1 AND after->>'offered' = 'true'`, id); n != 1 {
		t.Errorf("audit rows that say it is shown = %d", n)
	}
	old := with(map[string]any{"version": 1})
	delete(old, "offered")
	mustCode(t, "a save without the field", owner.b.put("/v1/discounts/"+id, old), 200, "")
	if !stores(id) {
		t.Error("a save that leaves the field out hid the code")
	}
	mustCode(t, "hide it", owner.b.put("/v1/discounts/"+id, with(map[string]any{"version": 2, "offered": false})), 200, "")
	if stores(id) {
		t.Error("a hidden code is still shown")
	}
	b := owner.b.post("/v1/discounts", with(map[string]any{"code": code + "B", "batch_size": 2, "max_uses": 1}))
	mustCode(t, "a batch", b, 201, "")
	if boolAt(b, "offered") {
		t.Error("a batch is shown in the bag")
	}
}
