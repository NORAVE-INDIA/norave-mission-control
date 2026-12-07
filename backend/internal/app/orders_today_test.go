package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// The dashboard's order tiles (S9a-4): a paid test order joins To pack but is never money in, and the amounts never
// leave the server for a person without money.view.
func TestOrderTilesCountAndHideMoney(t *testing.T) {
	e := newEnv(t)
	store := storeDB(t)
	if store == nil {
		t.Skip("the store's .env is needed to make test orders")
	}
	owner, viewer := e.join(auth.RoleOwner), e.join(auth.RoleViewer)
	tiles := func(b *browser) map[string]any {
		r := b.get("/v1/orders/today")
		if r.code != 200 {
			t.Fatalf("tiles: %d %s", r.code, r.body)
		}
		return r.json
	}
	before := tiles(owner.b)
	// D3: the dashboard's Sales card for today says what shoppers paid, the same figure as Money in today.
	day := time.Now().In(time.FixedZone("IST", 5*3600+30*60)).Format(time.DateOnly)
	paidToday := func(b *browser) any {
		r := b.get("/v1/dashboard/overview?from=" + day + "&to=" + day)
		if r.code != 200 {
			t.Fatalf("overview: %d %s", r.code, r.body)
		}
		return r.json["orders"].(map[string]any)["paid_paise"]
	}
	if got := paidToday(owner.b); got != before["money_paise"] {
		t.Errorf("paid by shoppers today %v, Money in today %v", got, before["money_paise"])
	}
	if _, err := store.Exec(context.Background(), `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, pay_engine, pay_mode,
	    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode)
	  VALUES ($1, 'paid', 149900, 149900, true, now(), 'simulator', 'test', 'Test Shopper', '+919876543210', '1 Test Road', 'Test City', '07', '110001')`,
		e.prefix+randHex(4)+"@example.invalid"); err != nil {
		t.Fatalf("make a paid test order: %v", err)
	}
	after := tiles(owner.b)
	if after["to_pack"].(float64) < before["to_pack"].(float64)+1 {
		t.Errorf("to pack %v then %v: a paid order joins the queue", before["to_pack"], after["to_pack"])
	}
	if after["money_paise"] != before["money_paise"] || after["orders"] != before["orders"] {
		t.Errorf("a test order counted as money in: %v then %v", before["money_paise"], after["money_paise"])
	}
	if got := paidToday(owner.b); got != after["money_paise"] {
		t.Errorf("a test order counted as paid by shoppers: %v, Money in today %v", got, after["money_paise"])
	}
	if got := paidToday(viewer.b); got != nil {
		t.Errorf("a viewer got what shoppers paid: %v", got)
	}
	if before["money_paise"] == nil || before["month_paise"] == nil || before["refunds_paise"] == nil {
		t.Errorf("the owner sees no money: %v", before)
	}
	v := tiles(viewer.b)
	if v["money_paise"] != nil || v["month_paise"] != nil || v["refunds_paise"] != nil {
		t.Errorf("a viewer got money: %v", v)
	}
	if v["to_pack"] == nil {
		t.Errorf("a viewer sees the counts: %v", v)
	}
}
