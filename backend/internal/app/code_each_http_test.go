package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// A code with its own saving on each product (owner, 9 Dec 2026): saved with each product's percent or rupees off
// each piece, read back the same, handed to the store per product, and refused to an editor.
func TestCodeEachHTTP(t *testing.T) {
	e := newEnv(t)
	owner, editor := e.join(auth.RoleOwner), e.join(auth.RoleEditor)
	hat := e.queryStr(`INSERT INTO catalog.products (slug, name, status) VALUES ($1::text, $2::text, 'active') RETURNING id::text`, "test-"+e.run+"-each-hat", "Test Each Hat "+e.run)
	belt := e.queryStr(`INSERT INTO catalog.products (slug, name, status) VALUES ($1::text, $2::text, 'active') RETURNING id::text`, "test-"+e.run+"-each-belt", "Test Each Belt "+e.run)
	code := "TESTE" + strings.ToUpper(randHex(3))
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = e.mig.Exec(ctx, `DELETE FROM catalog.discount_codes WHERE code = $1`, code)
		_, _ = e.mig.Exec(ctx, `DELETE FROM catalog.products WHERE id = ANY($1::uuid[])`, []string{hat, belt})
	})
	body := map[string]any{"code": code, "kind": "", "value": 0, "applies_to": "each", "min_order_rupees": 0, "max_uses": nil, "max_per_person": 1,
		"starts_at": nil, "ends_at": nil, "first_order_only": false, "creator": "", "note": "", "version": 0,
		"targets": []any{
			map[string]any{"product_id": hat, "variant_id": "", "kind": "flat", "value": 300},
			map[string]any{"product_id": belt, "variant_id": "", "kind": "percent", "value": 10},
		}}

	if r := editor.b.post("/v1/discounts", body); r.code != 403 {
		t.Errorf("an editor made a code: %d", r.code)
	}
	r := owner.b.post("/v1/discounts", body)
	if r.code != 201 {
		t.Fatalf("make the code: %d %s", r.code, r.body)
	}
	id := r.str("id")
	got := owner.b.get("/v1/discounts/" + id)
	for _, want := range []string{`"applies_to":"each"`, `"kind":"flat","value":300`, `"kind":"percent","value":10`} {
		if !strings.Contains(string(got.body), want) {
			t.Errorf("read back without %s: %s", want, got.body)
		}
	}
	// The store reads each product's own saving, in paise and basis points.
	if n := e.queryInt(`SELECT count(*)::int FROM catalog_public.discount_code_targets_v1 WHERE code_id = $1::uuid
		AND ((product_id = $2::uuid AND kind = 'flat' AND value = 30000) OR (product_id = $3::uuid AND kind = 'percent' AND value = 1000))`, id, hat, belt); n != 2 {
		t.Errorf("the store sees %d of the 2 savings", n)
	}
	// A product without a saving is refused on the field.
	bad := map[string]any{}
	for k, v := range body {
		bad[k] = v
	}
	bad["code"] = code + "X"
	bad["targets"] = []any{map[string]any{"product_id": hat, "variant_id": ""}}
	if r := owner.b.post("/v1/discounts", bad); (r.code != 400 && r.code != 422) || !strings.Contains(string(r.body), "targets.0") {
		t.Errorf("a product without a saving: %d %s", r.code, r.body)
	}
}
