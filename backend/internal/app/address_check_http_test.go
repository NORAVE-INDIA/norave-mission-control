package app_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// The address check before dispatch (5a1) through the real router and database. Test orders are never checked by the
// worker, so the check's row is written here as the worker writes it; the rest (the order page, "It is right", the
// roles, an address change dropping the mark) runs as people use it.
func TestAddressCheckHTTP(t *testing.T) {
	e := newEnv(t)
	storeEnv, err := godotenv.Read(filepath.Join("..", "..", "..", "..", "norave-store", "backend", ".env"))
	if err != nil || storeEnv["MIGRATION_DATABASE_URL"] == "" {
		t.Skip("the store's .env is needed to make paid test orders")
	}
	ctx := context.Background()
	store, err := pgx.Connect(ctx, storeEnv["MIGRATION_DATABASE_URL"])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close(context.Background()) })
	var id string
	if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, pay_engine, pay_mode,
	    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode)
	  VALUES ($1, 'paid', 149900, 149900, true, now(), 'simulator', 'test', 'Test Shopper', '+919999999999', 'Village Road', 'Test City', '07', '110001')
	  RETURNING id::text`, e.prefix+randHex(4)+"@example.invalid").Scan(&id); err != nil {
		t.Fatalf("make a paid test order: %v", err)
	}
	if _, err := store.Exec(ctx, `INSERT INTO commerce.order_lines (order_id, variant_id, product_name, sku, size, unit_price_paise, quantity, line_total_paise, dispatch_by)
	  VALUES ($1::uuid, uuidv7(), 'Test Belt', 'TEST-BELT', 'M', 149900, 1, 149900, current_date + 3)`, id); err != nil {
		t.Fatalf("make its line: %v", err)
	}
	t.Cleanup(func() {
		_, _ = e.mig.Exec(context.Background(), `DELETE FROM ops.order_address_checks WHERE order_id = $1::uuid`, id)
	})
	// The fingerprint as ops.address_key makes it, read through the store's login (Mission Control's migrator cannot read orders).
	var key string
	if err := store.QueryRow(ctx, `SELECT md5(concat_ws('|', coalesce(ship_phone, ''), coalesce(ship_line1, ''), coalesce(ship_line2, ''),
	    coalesce(ship_landmark, ''), coalesce(ship_city, ''), coalesce(ship_state_code, ''), coalesce(ship_pincode, '')))
	  FROM commerce.orders WHERE id = $1::uuid`, id).Scan(&key); err != nil {
		t.Fatal(err)
	}
	e.exec(`INSERT INTO ops.order_address_checks (order_id, address_key, problems, couriers_checked)
	  VALUES ($1::uuid, $2, ARRAY['no_number', 'phone'], true)`, id, key)

	owner, ops := e.join(auth.RoleOwner), e.join(auth.RoleOperations)
	finance, viewer := e.join(auth.RoleFinance), e.join(auth.RoleViewer)
	problems := func(p *person) string {
		r := p.b.get("/v1/orders/" + id)
		mustCode(t, "read order", r, 200, "")
		return string(r.body)
	}
	fine := func(p *person) *resp { return p.b.post("/v1/orders/"+id+"/address-check/fine", map[string]any{}) }

	t.Run("every role that sees orders sees what needs a look", func(t *testing.T) {
		for role, p := range map[string]*person{"owner": owner, "finance": finance, "viewer": viewer} {
			if b := problems(p); !strings.Contains(b, "There is no house, flat or plot number.") || !strings.Contains(b, "The phone number looks made up.") {
				t.Errorf("%s does not see the problems: %s", role, b)
			}
		}
	})

	t.Run("only owners, admins and operations mark it right", func(t *testing.T) {
		for role, p := range map[string]*person{"finance": finance, "viewer": viewer} {
			if r := fine(p); r.code != 403 {
				t.Errorf("%s: %d %s, want 403", role, r.code, r.body)
			}
		}
	})

	t.Run("It is right is kept once, with who said it, and audited", func(t *testing.T) {
		mustCode(t, "mark right", fine(ops), 200, "")
		mustCode(t, "again", fine(owner), 409, "NOTHING_TO_MARK")
		r := owner.b.get("/v1/orders/" + id)
		if r.str("address_check", "fine_by") == "" || r.str("address_check", "fine_at") == "" {
			t.Errorf("no mark on the order: %s", r.body)
		}
		if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'order.address_fine' AND entity_id = $1`, id); n != 1 {
			t.Errorf("%d audit rows, want 1", n)
		}
	})

	t.Run("a changed address drops the old check and its mark", func(t *testing.T) {
		v := int(owner.b.get("/v1/orders/" + id).num("version"))
		mustCode(t, "change", ops.b.post("/v1/orders/"+id+"/address", map[string]any{"name": "Test Shopper", "phone": "98123 45670",
			"line1": "House 14, Green Avenue", "line2": "", "landmark": "", "city": "Delhi", "state_code": "07", "pincode": "110001",
			"note": "", "reason": "Shopper sent the full address", "version": v}), 200, "")
		if r := owner.b.get("/v1/orders/" + id); !strings.Contains(string(r.body), `"address_check":null`) {
			t.Errorf("the old check still shows: %s", r.body)
		}
		mustCode(t, "mark the new address", fine(ops), 409, "NOTHING_TO_MARK")
	})
}
