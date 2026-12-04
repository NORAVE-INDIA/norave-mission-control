package app_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// Phase 9d: balances and settling up. Three partners (owner, an editor, finance) share equally; the owner pays
// ₹2,950. The editor owes ₹983.33, sees their own balance first, is told by a Blinking Dot, records paying it back,
// but may not record a payment between the other two; finance deletes the payment with a reason and the debt
// returns; a viewer who is not a partner sees no balances and records nothing.
func TestSettleUpHTTP(t *testing.T) {
	e := newEnv(t)
	owner, editor, finance, viewer := e.join(auth.RoleOwner), e.join(auth.RoleEditor), e.join(auth.RoleFinance), e.join(auth.RoleViewer)
	vendor := "Testvendor " + strings.ToUpper(randHex(3))
	staff := []string{owner.id, editor.id, finance.id}
	t.Cleanup(func() {
		bg := context.Background()
		if _, err := e.mig.Exec(bg, `DELETE FROM finance.settlements WHERE created_by = ANY($1::uuid[])`, staff); err != nil {
			t.Errorf("cleanup: %v", err)
		}
		if _, err := e.mig.Exec(bg, `WITH s AS (DELETE FROM finance.expense_shares WHERE expense_id IN (SELECT id FROM finance.expenses WHERE vendor_name LIKE $1))
			DELETE FROM finance.expenses WHERE vendor_name LIKE $1`, vendor+"%"); err != nil {
			t.Errorf("cleanup: %v", err)
		}
		if _, err := e.mig.Exec(bg, `DELETE FROM finance.partners WHERE staff_user_id = ANY($1::uuid[])`, staff); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})

	rev := int(owner.b.get("/v1/partners").json["revision"].(float64))
	e.stepUp(owner, owner.b)
	if r := owner.b.call("PUT", "/v1/partners", map[string]any{"revision": rev, "equal": true,
		"partners": []map[string]any{{"staff_id": owner.id}, {"staff_id": editor.id}, {"staff_id": finance.id}}}); r.code != 200 {
		t.Fatalf("set partners: %d %s", r.code, r.body)
	}
	partnerOf := map[string]string{}
	for _, who := range []*person{owner, editor, finance} {
		for _, p := range who.b.get("/v1/expenses").json["partners"].([]any) {
			if m := p.(map[string]any); m["me"] == true {
				partnerOf[who.id] = m["id"].(string)
			}
		}
	}
	ownerP, editorP, financeP := partnerOf[owner.id], partnerOf[editor.id], partnerOf[finance.id]
	list := owner.b.get("/v1/expenses")
	today := time.Now().In(time.FixedZone("IST", 19800)).Format(time.DateOnly)
	saved := owner.b.post("/v1/expenses", map[string]any{"version": 0, "partner_revision": int(list.json["revision"].(float64)), "expense_date": today,
		"bill_date": "", "vendor_name": vendor, "vendor_gstin": "", "bill_number": "", "category_id": list.json["categories"].([]any)[0].(map[string]any)["id"],
		"description": "", "payment_mode": "card", "paid_by": "partner", "paid_by_partner": ownerP, "taxable_paise": 0, "cgst_paise": 0,
		"sgst_paise": 0, "igst_paise": 0, "cess_paise": 0, "total_paise": 295000, "place_of_supply": "", "reverse_charge": false, "input_credit": "",
		"split_mode": "shares", "split": []any{}, "notes": "", "confirm_duplicate": false})
	if saved.code != 201 {
		t.Fatalf("the owner pays an expense: %d %s", saved.code, saved.body)
	}
	expenseID := saved.str("id")

	// net reads a partner's balance from the Balances view, as who sees it.
	net := func(who *person, partnerID string) (float64, map[string]any) {
		t.Helper()
		r := who.b.get("/v1/expenses/balances")
		if r.code != 200 {
			t.Fatalf("balances: %d %s", r.code, r.body)
		}
		for _, b := range r.json["balances"].([]any) {
			if m := b.(map[string]any); m["partner_id"] == partnerID {
				return m["net_paise"].(float64), r.json
			}
		}
		t.Fatalf("partner %s not in the balances: %s", partnerID, r.body)
		return 0, nil
	}
	owes, view := net(editor, editorP)
	if owes != -98333 || view["record_any"] != false || view["balances"].([]any)[0].(map[string]any)["me"] != true {
		t.Errorf("the editor's balance (first, owing a third): %v %v", owes, view)
	}
	if owed, _ := net(owner, ownerP); owed != 196666 {
		t.Errorf("the owner is owed the others' shares: %v", owed)
	}
	// The dev database is shared, so other partners may owe too: each of this test's two debtors pays a third in all.
	pays := view["payments"].([]any)
	if out := paysFrom(pays, editorP); out != 98333 {
		t.Errorf("the editor pays %v in all, want 98333: %v", out, pays)
	}
	if out := paysFrom(pays, financeP); out != 98333 {
		t.Errorf("finance pays %v in all, want 98333: %v", out, pays)
	}
	if r := viewer.b.get("/v1/expenses/balances"); r.code != 403 {
		t.Errorf("a viewer who is not a partner saw the balances: %d", r.code)
	}

	// The editor's Blinking Dot: their share of an expense the owner paid. The owner, who paid and added it, has none.
	hasShare := func(who *person) bool {
		for _, it := range who.b.get("/v1/news").json["items"].([]any) {
			if m := it.(map[string]any); m["kind"] == "expense_share" && m["row"] == expenseID {
				return true
			}
		}
		return false
	}
	if !hasShare(editor) || hasShare(owner) {
		t.Errorf("expense_share news: editor %v, owner %v", hasShare(editor), hasShare(owner))
	}

	// A partner without money rights records a payment they made, not one between the other two.
	payment := func(from, to string, amount int) map[string]any {
		return map[string]any{"from_id": from, "to_id": to, "amount_paise": amount, "paid_on": today, "payment_mode": "upi", "note": ""}
	}
	if r := editor.b.post("/v1/settlements", payment(financeP, ownerP, 98333)); r.code != 403 {
		t.Errorf("the editor recorded a payment between others: %d %s", r.code, r.body)
	}
	if r := viewer.b.post("/v1/settlements", payment(editorP, ownerP, 98333)); r.code != 403 {
		t.Errorf("a viewer recorded a payment: %d", r.code)
	}
	paid := editor.b.post("/v1/settlements", payment(editorP, ownerP, 98333))
	if paid.code != 201 {
		t.Fatalf("the editor pays the owner back: %d %s", paid.code, paid.body)
	}
	if owes, view := net(owner, editorP); owes != 0 || paysFrom(view["payments"].([]any), editorP) != 0 {
		t.Errorf("after paying back: %v %v", owes, view["payments"])
	}

	// Finance deletes it with a reason; the debt comes back; the deleted payment stays listed, no longer deletable.
	if r := finance.b.post("/v1/settlements/"+paid.str("id")+"/delete", map[string]any{"reason": ""}); r.code != 422 {
		t.Errorf("deleting without a reason: %d", r.code)
	}
	if r := finance.b.post("/v1/settlements/"+paid.str("id")+"/delete", map[string]any{"reason": "Paid twice by mistake"}); r.code != 204 {
		t.Fatalf("delete a payment: %d %s", r.code, r.body)
	}
	if owes, _ := net(finance, editorP); owes != -98333 {
		t.Errorf("after the payment was deleted: %v", owes)
	}
	if n := e.queryInt(`SELECT count(*)::int FROM admin.audit_log WHERE entity = 'settlement' AND entity_id = $1`, paid.str("id")); n != 2 {
		t.Errorf("audit rows for the payment: %d, want 2", n)
	}
	found := false
	for _, s := range finance.b.get("/v1/expenses/balances").json["settlements"].([]any) {
		if m := s.(map[string]any); m["id"] == paid.str("id") {
			found = m["status"] == "deleted" && m["delete_reason"] == "Paid twice by mistake" && m["can_delete"] == false
		}
	}
	if !found {
		t.Error("the deleted payment is not listed with its reason")
	}
}

// paysFrom adds up the payments a partner is asked to make.
func paysFrom(pays []any, partnerID string) float64 {
	var n float64
	for _, p := range pays {
		if m := p.(map[string]any); m["from_id"] == partnerID {
			n += m["amount_paise"].(float64)
		}
	}
	return n
}
