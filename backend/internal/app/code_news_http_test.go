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

// Phase 7e: a code's uses and sales on Discounts (sales only for roles that see money), and the two dots for the
// people who change codes: a code nearly used up (80 percent of its limit) and each order paid with a creator's code.
func TestCodeUsesAndNewsHTTP(t *testing.T) {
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
	owner, editor := e.join(auth.RoleOwner), e.join(auth.RoleEditor)

	text := "TEST-" + strings.ToUpper(randHex(4))
	var codeID string
	if err := e.mig.QueryRow(ctx, `INSERT INTO catalog.discount_codes (code, kind, value, max_uses, creator, created_by_name, updated_by_name)
	  VALUES ($1, 'percent', 1000, 5, 'Testcreator', 'Test', 'Test') RETURNING id::text`, text).Scan(&codeID); err != nil {
		t.Fatal(err)
	}
	var numbers, ids []string
	t.Cleanup(func() {
		// Orders are never deleted: the test ones let go of the code and are cancelled, so no list counts them.
		for _, id := range ids {
			_, _ = store.Exec(context.Background(), `UPDATE commerce.orders SET status = 'cancelled', cancelled_at = now(), code_id = NULL, code = NULL WHERE id = $1::uuid`, id)
		}
		_, _ = e.mig.Exec(context.Background(), `DELETE FROM catalog.discount_codes WHERE id = $1::uuid`, codeID)
	})
	// Four paid orders of five allowed: 80 percent, so the code is nearly used up.
	for i := 0; i < 4; i++ {
		var id, number string
		if err := store.QueryRow(ctx, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, pay_engine, pay_mode,
		    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode, code_id, code)
		  VALUES ($1, 'paid', 149900, 149900, true, now(), 'simulator', 'test', 'Test Shopper', '+919876543210', '1 Test Road', 'Test City', '07', '110001', $2::uuid, $3)
		  RETURNING id::text, number`, e.prefix+randHex(4)+"@example.invalid", codeID, text).Scan(&id, &number); err != nil {
			t.Fatalf("make a paid test order with the code: %v", err)
		}
		ids, numbers = append(ids, id), append(numbers, number)
	}

	news := func(p *person) map[string]bool {
		t.Helper()
		r := p.b.get("/v1/news")
		mustCode(t, "news", r, 200, "")
		got := map[string]bool{}
		items, _ := r.json["items"].([]any)
		for _, it := range items {
			m := it.(map[string]any)
			if m["row"] == codeID {
				got[m["kind"].(string)+" "+m["key"].(string)] = true
			}
		}
		return got
	}
	got := news(owner)
	if !got["code_nearly_used "+codeID+"-5"] {
		t.Errorf("the owner has no nearly used up dot: %v", got)
	}
	for _, n := range numbers {
		if !got["creator_code_used "+n] {
			t.Errorf("the owner has no dot for %s paid with a creator's code: %v", n, got)
		}
	}
	if g := news(editor); len(g) != 0 {
		t.Errorf("an editor, who cannot change codes, got code news: %v", g)
	}

	// The list: uses for everyone, sales only for a role that sees money.
	code := func(p *person) map[string]any {
		t.Helper()
		r := p.b.get("/v1/discounts")
		mustCode(t, "codes", r, 200, "")
		items, _ := r.json["items"].([]any)
		for _, it := range items {
			if m := it.(map[string]any); m["id"] == codeID {
				return m
			}
		}
		t.Fatal("the code is not in the list")
		return nil
	}
	if c := code(owner); c["uses"] != float64(4) || c["sales_paise"] != float64(4*149900) {
		t.Errorf("owner sees uses %v and sales %v, want 4 and ₹5,996", c["uses"], c["sales_paise"])
	}
	if c := code(editor); c["uses"] != float64(4) || c["sales_paise"] != nil {
		t.Errorf("editor sees uses %v and sales %v, want 4 and no money", c["uses"], c["sales_paise"])
	}
}
