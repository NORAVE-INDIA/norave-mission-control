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
}
