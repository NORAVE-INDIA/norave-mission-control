package app_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// Phase 10a: "Check now" reads Razorpay's payouts with the saved live keys. Owners and finance may, an editor may
// not; test keys are not set up; rows and payouts are kept once however often they are read; Razorpay refusing the
// keys is kept as the sync's problem, not an error, and leaves what was read before.
func TestPayoutsCheckHTTP(t *testing.T) {
	e := newEnv(t)
	owner, finance, editor := e.join(auth.RoleOwner), e.join(auth.RoleFinance), e.join(auth.RoleEditor)
	tag := strings.ToLower(randHex(4))
	bg := context.Background()
	// The sync row is shared on the dev database: put it back as it was.
	var first, ok, try *time.Time
	var problem string
	if err := e.mig.QueryRow(bg, `SELECT first_live_ok_at, last_ok_at, last_try_at, last_problem FROM finance.razorpay_sync WHERE id = 1`).Scan(&first, &ok, &try, &problem); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		rzpFake.set("", "", 0, nil, nil)
		_, _ = e.mig.Exec(bg, `DELETE FROM finance.razorpay_rows WHERE entity_id LIKE $1`, "%test"+tag+"%")
		_, _ = e.mig.Exec(bg, `DELETE FROM finance.razorpay_payouts WHERE id = $1`, "setl_test"+tag)
		_, _ = e.mig.Exec(bg, `UPDATE finance.razorpay_sync SET first_live_ok_at = $1, last_ok_at = $2, last_try_at = $3, last_problem = $4 WHERE id = 1`, first, ok, try, problem)
	})
	now := time.Now().Unix()
	setl := "setl_test" + tag
	rows := []map[string]any{
		{"entity_id": "pay_test" + tag, "type": "payment", "credit": 100000, "amount": 100000, "fee": 2360, "tax": 360, "settled": true,
			"created_at": now - 86400, "settled_at": now - 3600, "settlement_id": setl, "settlement_utr": "UTR" + tag, "order_id": "order_test" + tag, "method": "upi"},
		{"entity_id": "rfnd_test" + tag, "type": "refund", "debit": 50000, "amount": 50000, "settled": true, "created_at": now - 7200,
			"settled_at": now - 3600, "settlement_id": setl, "payment_id": "pay_test" + tag},
		{"entity_id": "adj_test" + tag, "type": "adjustment", "debit": 100, "amount": 100, "settled": true, "created_at": now - 7200, "settled_at": now - 3600, "settlement_id": setl},
		{"entity_id": "pay_test" + tag + "b", "type": "payment", "credit": 20000, "amount": 20000, "settled": false, "created_at": now - 600, "settlement_id": nil},
	}
	payouts := []map[string]any{{"id": setl, "entity": "settlement", "amount": 47540, "status": "processed", "utr": "UTR" + tag, "created_at": now - 3600}}

	rzpFake.set("rzp_live_fake", "secret", 0, rows, payouts)
	if r := editor.b.post("/v1/payouts/check", nil); r.code != http.StatusForbidden {
		t.Errorf("an editor checked payouts: %d", r.code)
	}
	rzpFake.set("rzp_test_fake", "secret", 0, rows, payouts)
	if r := owner.b.post("/v1/payouts/check", nil); r.code != http.StatusConflict || r.errCode() != "NOT_SET_UP" {
		t.Errorf("test keys: %d %s", r.code, r.body)
	}

	rzpFake.set("rzp_live_fake", "secret", 0, rows, payouts)
	for i := range 2 {
		r := finance.b.post("/v1/payouts/check", nil)
		if r.code != 200 || r.json["problem"] != "" || r.json["payouts"] != float64(1) {
			t.Fatalf("check %d: %d %s", i+1, r.code, r.body)
		}
	}
	if n := e.queryInt(`SELECT count(*)::int FROM finance.razorpay_rows WHERE entity_id LIKE $1`, "%test"+tag+"%"); n != 4 {
		t.Errorf("rows kept: %d, want 4 (read twice, kept once)", n)
	}
	if n := e.queryInt(`SELECT count(*)::int FROM finance.razorpay_rows WHERE entity_id = $1 AND fee_paise = 2360 AND tax_paise = 360 AND settlement_id = $2 AND mode = 'live'`, "pay_test"+tag, setl); n != 1 {
		t.Error("the payment row lost its fee, tax or payout")
	}
	if n := e.queryInt(`SELECT count(*)::int FROM finance.razorpay_rows WHERE entity_id = $1 AND settlement_id IS NULL AND NOT settled`, "pay_test"+tag+"b"); n != 1 {
		t.Error("a row not settled yet was given a payout")
	}
	if n := e.queryInt(`SELECT count(*)::int FROM finance.razorpay_sync WHERE last_problem = '' AND first_live_ok_at IS NOT NULL AND last_ok_at IS NOT NULL`); n != 1 {
		t.Error("the sync state after a sync that worked")
	}

	// Razorpay refuses the keys: kept as the problem, said in words; what was read before stays.
	rzpFake.set("rzp_live_fake", "secret", http.StatusUnauthorized, rows, payouts)
	r := owner.b.post("/v1/payouts/check", nil)
	if r.code != 200 || !strings.Contains(r.str("problem"), "refused the saved keys") {
		t.Errorf("refused keys: %d %s", r.code, r.body)
	}
	if n := e.queryInt(`SELECT count(*)::int FROM finance.razorpay_sync WHERE last_problem LIKE 'Razorpay refused%'`); n != 1 {
		t.Error("the problem was not kept")
	}
	if n := e.queryInt(`SELECT count(*)::int FROM finance.razorpay_rows WHERE entity_id LIKE $1`, "%test"+tag+"%"); n != 4 {
		t.Errorf("rows after a refused check: %d", n)
	}
	// The live keys are taken away: the old problem is not one now.
	rzpFake.set("rzp_test_fake", "secret", 0, rows, payouts)
	if r := owner.b.post("/v1/payouts/check", nil); r.code != http.StatusConflict {
		t.Errorf("test keys after a problem: %d", r.code)
	}
	if n := e.queryInt(`SELECT count(*)::int FROM finance.razorpay_sync WHERE last_problem = ''`); n != 1 {
		t.Error("a problem from live keys that are gone was kept")
	}
}

// Phase 10b: Razorpay's rows matched to the store. A payment by its id, a refund whose id the store never got back by
// its payment and amount; an unknown row, an amount that differs, a payment not paid out after a week and an
// adjustment need a look (and are a loud dot for finance); an adjustment marked reviewed leaves the list, audited; an
// editor and a viewer see nothing. The test orders stay (orders are never deleted).
func TestPayoutsMatchHTTP(t *testing.T) {
	e := newEnv(t)
	store := storeDB(t)
	if store == nil {
		t.Skip("the store's .env is needed to make test orders")
	}
	finance, editor, viewer := e.join(auth.RoleFinance), e.join(auth.RoleEditor), e.join(auth.RoleViewer)
	tag := strings.ToLower(randHex(4))
	bg := context.Background()
	var first, ok, try *time.Time
	var problem string
	if err := e.mig.QueryRow(bg, `SELECT first_live_ok_at, last_ok_at, last_try_at, last_problem FROM finance.razorpay_sync WHERE id = 1`).Scan(&first, &ok, &try, &problem); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		rzpFake.set("", "", 0, nil, nil)
		_, _ = e.mig.Exec(bg, `DELETE FROM finance.razorpay_rows WHERE entity_id LIKE $1`, "%test"+tag+"%")
		_, _ = e.mig.Exec(bg, `DELETE FROM finance.razorpay_payouts WHERE id = $1`, "setl_test"+tag)
		_, _ = e.mig.Exec(bg, `UPDATE finance.razorpay_sync SET first_live_ok_at = $1, last_ok_at = $2, last_try_at = $3, last_problem = $4 WHERE id = 1`, first, ok, try, problem)
	})
	order := func(paidDaysAgo int, amount int64, payID string) (orderID, number, paymentID string) {
		t.Helper()
		if err := store.QueryRow(bg, `INSERT INTO commerce.orders (email, status, subtotal_paise, total_paise, is_test, paid_at, pay_engine, pay_mode,
		    ship_name, ship_phone, ship_line1, ship_city, ship_state_code, ship_pincode)
		  VALUES ($1, 'paid', $2, $2, true, now() - make_interval(days => $3), 'razorpay', 'live', 'Test Shopper', '+919876543210',
		    '1 Test Road', 'Test City', '07', '110001')
		  RETURNING id::text, number::text`, e.prefix+randHex(4)+"@example.invalid", amount, paidDaysAgo).Scan(&orderID, &number); err != nil {
			t.Fatalf("make a test order: %v", err)
		}
		if err := store.QueryRow(bg, `INSERT INTO commerce.payments (order_id, engine, mode, provider_order_id, provider_payment_id, amount_paise, status, captured_at)
		  VALUES ($1::uuid, 'razorpay', 'live', $2, $3, $4, 'captured', now() - make_interval(days => $5)) RETURNING id::text`,
			orderID, "order_test"+randHex(6), payID, amount, paidDaysAgo).Scan(&paymentID); err != nil {
			t.Fatalf("make a test payment: %v", err)
		}
		return orderID, number, paymentID
	}
	paid, number, payment := order(1, 100000, "pay_test"+tag)
	// The refund's call timed out: the store never got Razorpay's refund id.
	if _, err := store.Exec(bg, `INSERT INTO commerce.refunds (order_id, payment_id, amount_paise, reason, actor, status)
	  VALUES ($1::uuid, $2::uuid, 50000, 'Test refund', 'store', 'processed')`, paid, payment); err != nil {
		t.Fatal(err)
	}
	_, lateNumber, latePayment := order(10, 70000, "pay_test"+tag+"late")
	// Not news: paid only 3 days ago, and one refunded before any payout.
	_, _, recentPayment := order(3, 30000, "pay_test"+tag+"recent")
	refundedOrder, _, refundedPayment := order(10, 40000, "pay_test"+tag+"refunded")
	if _, err := store.Exec(bg, `INSERT INTO commerce.refunds (order_id, payment_id, amount_paise, reason, actor, status, provider_refund_id)
	  VALUES ($1::uuid, $2::uuid, 40000, 'Test refund', 'store', 'processed', $3)`, refundedOrder, refundedPayment, "rfnd_test"+tag+"r"); err != nil {
		t.Fatal(err)
	}

	now := time.Now().Unix()
	setl := "setl_test" + tag
	rows := []map[string]any{
		{"entity_id": "pay_test" + tag, "type": "payment", "credit": 100000, "amount": 100000, "fee": 2360, "tax": 360, "settled": true,
			"created_at": now - 86400, "settled_at": now - 3600, "settlement_id": setl, "method": "upi"},
		{"entity_id": "rfnd_test" + tag, "type": "refund", "debit": 50000, "amount": 50000, "settled": true, "created_at": now - 7200,
			"settled_at": now - 3600, "settlement_id": setl, "payment_id": "pay_test" + tag},
		{"entity_id": "adj_test" + tag, "type": "adjustment", "debit": 100, "amount": 100, "settled": true, "created_at": now + 30, "settled_at": now - 3600, "settlement_id": setl},
		// A payment the store does not know, after the person joined so it is news to them.
		{"entity_id": "pay_test" + tag + "x", "type": "payment", "credit": 20000, "amount": 20000, "settled": false, "created_at": now + 30},
	}
	payouts := []map[string]any{{"id": setl, "amount": 47540, "status": "processed", "utr": "UTR" + tag, "created_at": now - 3600}}
	rzpFake.set("rzp_live_fake", "secret", 0, rows, payouts)
	if r := finance.b.post("/v1/payouts/check", nil); r.code != 200 {
		t.Fatalf("check: %d %s", r.code, r.body)
	}
	// Syncing has worked for a month, so a payment captured 10 days ago without a payout needs a look.
	if _, err := e.mig.Exec(bg, `UPDATE finance.razorpay_sync SET first_live_ok_at = now() - interval '30 days' WHERE id = 1`); err != nil {
		t.Fatal(err)
	}

	look := func() map[string]string {
		t.Helper()
		r := finance.b.get("/v1/payouts")
		if r.code != 200 {
			t.Fatalf("payouts: %d %s", r.code, r.body)
		}
		out := map[string]string{}
		for _, it := range r.json["needs_look"].([]any) {
			m := it.(map[string]any)
			if strings.Contains(m["key"].(string), "test"+tag) || m["order_number"] == lateNumber {
				out[m["key"].(string)] = m["kind"].(string)
			}
		}
		return out
	}
	got := look()
	want := map[string]string{"payment-pay-test" + tag + "x": "not_ours", "adj-adj-test" + tag: "adjustment", "late-" + latePayment: "not_paid_out"}
	for k, kind := range want {
		if got[k] != kind {
			t.Errorf("needs a look %s = %q, want %q (all: %v)", k, got[k], kind, got)
		}
	}
	if _, bad := got["payment-pay-test"+tag]; bad {
		t.Error("a matched payment needs a look")
	}
	if _, bad := got["refund-rfnd-test"+tag]; bad {
		t.Error("a refund matched by its payment and amount needs a look")
	}
	for _, p := range []string{recentPayment, refundedPayment} {
		if _, bad := got["late-"+p]; bad {
			t.Errorf("payment %s needs a look as not paid out (paid 3 days ago, or refunded first)", p)
		}
	}

	// The payout's rows, each with its order.
	one := finance.b.get("/v1/payouts/" + setl)
	if one.code != 200 || len(one.json["rows"].([]any)) != 3 {
		t.Fatalf("one payout: %d %s", one.code, one.body)
	}
	for _, r := range one.json["rows"].([]any) {
		m := r.(map[string]any)
		if (m["type"] == "payment" || m["type"] == "refund") && m["order_number"] != number {
			t.Errorf("%s row not matched to %s: %v", m["type"], number, m)
		}
	}

	// An amount that differs.
	if _, err := e.mig.Exec(bg, `UPDATE finance.razorpay_rows SET amount_paise = 99999 WHERE entity_id = $1`, "pay_test"+tag); err != nil {
		t.Fatal(err)
	}
	if look()["payment-pay-test"+tag] != "amount_differs" {
		t.Error("a payment of another amount does not need a look")
	}

	// Finance's loud dot names the adjustment and the unknown payment.
	dots := map[string]bool{}
	for _, it := range finance.b.get("/v1/news").json["items"].([]any) {
		if m := it.(map[string]any); m["kind"] == "settlement_mismatch" {
			dots[m["key"].(string)] = m["loud"] == true
		}
	}
	if !dots["adj-adj-test"+tag] || !dots["payment-pay-test"+tag+"x"] {
		t.Errorf("finance's dots: %v", dots)
	}

	// The adjustment, reviewed: gone for everyone, audited; an editor and a viewer see and change nothing.
	if r := editor.b.post("/v1/payouts/rows/adjustment/adj_test"+tag+"/reviewed", nil); r.code != 403 {
		t.Errorf("an editor marked an adjustment: %d", r.code)
	}
	if r := viewer.b.get("/v1/payouts"); r.code != 403 {
		t.Errorf("a viewer read payouts: %d", r.code)
	}
	if r := finance.b.post("/v1/payouts/rows/adjustment/adj_test"+tag+"/reviewed", nil); r.code != 204 {
		t.Fatalf("mark reviewed: %d %s", r.code, r.body)
	}
	// A payment the store does not know (one taken in Razorpay's dashboard) can be marked reviewed too.
	if r := finance.b.post("/v1/payouts/rows/payment/pay_test"+tag+"x/reviewed", nil); r.code != 204 {
		t.Fatalf("mark a payment reviewed: %d %s", r.code, r.body)
	}
	after := look()
	if _, still := after["adj-adj-test"+tag]; still {
		t.Error("a reviewed adjustment still needs a look")
	}
	if _, still := after["payment-pay-test"+tag+"x"]; still {
		t.Error("a reviewed payment still needs a look")
	}
	if r := finance.b.post("/v1/payouts/rows/payout/setl_x/reviewed", nil); r.code != 404 {
		t.Errorf("a type that cannot be reviewed: %d", r.code)
	}
	if n := e.queryInt(`SELECT count(*)::int FROM admin.audit_log WHERE entity = 'razorpay_row' AND entity_id = $1`, "adj_test"+tag); n != 1 {
		t.Errorf("audit rows for the review: %d", n)
	}
}
