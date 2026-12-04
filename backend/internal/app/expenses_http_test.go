package app_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// Phase 9b: expenses by hand. A partner who is an editor adds one; it is split by head between the partners and the
// shares are kept; a form opened before the partners changed is refused; the same bill twice asks first; a partner
// changes only their own; finance changes any; a viewer who is not a partner is refused; delete keeps it with a reason;
// the list finds it by month, a misspelt vendor and its amount, and the month's tiles count it.
func TestExpensesHTTP(t *testing.T) {
	e := newEnv(t)
	owner, editor, finance, viewer := e.join(auth.RoleOwner), e.join(auth.RoleEditor), e.join(auth.RoleFinance), e.join(auth.RoleViewer)
	vendor := "Testvendor " + strings.ToUpper(randHex(3))
	t.Cleanup(func() {
		bg := context.Background()
		// Shares and expenses go in one statement: the shares-add-up check runs at its end and skips expenses gone by then.
		if _, err := e.mig.Exec(bg, `WITH gone AS (DELETE FROM finance.expense_shares WHERE expense_id IN (SELECT id FROM finance.expenses WHERE vendor_name LIKE $1))
			DELETE FROM finance.expenses WHERE vendor_name LIKE $1`, vendor+"%"); err != nil {
			t.Errorf("remove the test expenses: %v", err)
		}
		if _, err := e.mig.Exec(bg, `DELETE FROM finance.partners WHERE staff_user_id = ANY($1::uuid[])`, []string{owner.id, editor.id}); err != nil {
			t.Errorf("remove the test partners: %v", err)
		}
	})

	// The owner and the editor are the partners, sharing equally.
	rev := int(owner.b.get("/v1/partners").json["revision"].(float64))
	e.stepUp(owner, owner.b)
	if r := owner.b.call("PUT", "/v1/partners", map[string]any{"revision": rev, "equal": true,
		"partners": []map[string]any{{"staff_id": owner.id}, {"staff_id": editor.id}}}); r.code != 200 {
		t.Fatalf("set partners: %d %s", r.code, r.body)
	}
	list := editor.b.get("/v1/expenses")
	mustCode(t, "list as a partner", list, 200, "")
	rev = int(list.json["revision"].(float64))
	var cat, ownerPartner, editorPartner string
	for _, c := range list.json["categories"].([]any) {
		if m := c.(map[string]any); m["name"] == "Software and tools" {
			cat = m["id"].(string)
		}
	}
	for _, p := range list.json["partners"].([]any) {
		if m := p.(map[string]any); m["me"] == true {
			editorPartner = m["id"].(string)
		} else {
			ownerPartner = m["id"].(string)
		}
	}
	today := time.Now().In(time.FixedZone("IST", 19800)).Format(time.DateOnly)
	body := func(over map[string]any) map[string]any {
		b := map[string]any{"version": 0, "partner_revision": rev, "expense_date": today, "bill_date": "", "vendor_name": vendor,
			"vendor_gstin": "27AAPFU0939F1ZV", "bill_number": "INV-" + randHex(3), "category_id": cat, "description": "Hosting", "payment_mode": "card",
			"paid_by": "partner", "paid_by_partner": ownerPartner, "taxable_paise": 250000, "cgst_paise": 22500, "sgst_paise": 22500,
			"igst_paise": 0, "cess_paise": 0, "total_paise": 295000, "place_of_supply": "27", "reverse_charge": false, "input_credit": "",
			"split_mode": "shares", "split": []any{}, "notes": "", "confirm_duplicate": false}
		for k, v := range over {
			b[k] = v
		}
		return b
	}

	if r := viewer.b.get("/v1/expenses"); r.code != 403 {
		t.Errorf("a viewer who is not a partner read expenses: %d", r.code)
	}
	first := body(nil)
	r := editor.b.post("/v1/expenses", first)
	if r.code != 201 {
		t.Fatalf("a partner adds an expense: %d %s", r.code, r.body)
	}
	id := r.str("id")
	shares := r.json["shares"].([]any)
	if len(shares) != 2 || shares[0].(map[string]any)["amount_paise"] != float64(147500) || r.json["input_credit"] != "eligible" {
		t.Errorf("split equally between two: %s", r.body)
	}

	// The same bill again asks first, and saves when confirmed.
	// Typed in small letters this time: still the same bill.
	again := body(map[string]any{"bill_number": strings.ToLower(first["bill_number"].(string)), "vendor_name": vendor + " again"})
	if r := editor.b.post("/v1/expenses", again); r.code != 409 || r.errCode() != "DUPLICATE_BILL" {
		t.Errorf("the same bill twice: %d %s", r.code, r.errCode())
	}
	again["confirm_duplicate"] = true
	if r := editor.b.post("/v1/expenses", again); r.code != 201 {
		t.Errorf("the same bill twice, confirmed: %d %s", r.code, r.body)
	}

	// A form opened before the partners changed is refused.
	e.stepUp(owner, owner.b)
	if r := owner.b.call("PUT", "/v1/partners", map[string]any{"revision": rev, "equal": false,
		"partners": []map[string]any{{"staff_id": owner.id, "share_bp": 6000}, {"staff_id": editor.id, "share_bp": 4000}}}); r.code != 200 {
		t.Fatalf("change shares: %d %s", r.code, r.body)
	}
	if r := editor.b.post("/v1/expenses", body(map[string]any{"bill_number": "", "vendor_gstin": ""})); r.code != 409 || r.errCode() != "PARTNERS_CHANGED" {
		t.Errorf("a split from before the partners changed: %d %s", r.code, r.errCode())
	}
	// The first expense keeps its split: partners changing never moves an old expense.
	if r := finance.b.get("/v1/expenses/" + id); r.json["shares"].([]any)[0].(map[string]any)["amount_paise"] != float64(147500) {
		t.Errorf("an old expense moved with the partners: %s", r.body)
	}

	// Finance adds one paid by the company, split by amounts; the editor (a partner without money rights) may not change it.
	fin := finance.b.post("/v1/expenses", body(map[string]any{"partner_revision": rev + 1, "paid_by": "company", "paid_by_partner": "",
		"bill_number": "", "vendor_gstin": "", "vendor_name": vendor + " lunch", "total_paise": 120000,
		"taxable_paise": 0, "cgst_paise": 0, "sgst_paise": 0, "split_mode": "amount",
		"split": []map[string]any{{"partner_id": ownerPartner, "value": 120000}, {"partner_id": editorPartner, "value": 0}}}))
	if fin.code != 201 {
		t.Fatalf("finance adds one split by amounts: %d %s", fin.code, fin.body)
	}
	finID := fin.str("id")
	if r := editor.b.get("/v1/expenses/" + finID); r.json["can_change"] != false {
		t.Error("a partner without money rights may change someone else's expense")
	}
	if r := editor.b.call("PUT", "/v1/expenses/"+finID, body(map[string]any{"version": 1, "description": "Changed"})); r.code != 403 {
		t.Errorf("a partner changed finance's expense: %d", r.code)
	}
	// The editor added the first one, so may change it; then a save over the old version is refused.
	if r := editor.b.call("PUT", "/v1/expenses/"+id, body(map[string]any{"version": 1, "bill_number": first["bill_number"],
		"description": "Hosting, December", "confirm_duplicate": true})); r.code != 200 {
		t.Errorf("a partner changes their own: %d %s", r.code, r.body)
	}
	if r := finance.b.call("PUT", "/v1/expenses/"+id, body(map[string]any{"version": 1, "confirm_duplicate": true})); r.code != 409 {
		t.Errorf("saving over a change made since: %d", r.code)
	}

	// The list: by this month, a misspelt vendor, and the amount.
	month := today[:7]
	for name, q := range map[string]string{"misspelt": strings.Replace(vendor, "vendor", "vendr", 1), "amount": "2950"} {
		r := finance.b.get("/v1/expenses?month=" + month + "&q=" + strings.ReplaceAll(q, " ", "%20"))
		found := false
		for _, it := range r.json["items"].([]any) {
			found = found || it.(map[string]any)["id"] == id
		}
		if !found {
			t.Errorf("not found by the %s search: %s", name, r.body)
		}
	}
	m := finance.b.get("/v1/expenses?month=" + month).json["month"].(map[string]any)
	if m["total_paise"].(float64) < 295000*2+120000 || m["share_paise"] != nil {
		t.Errorf("the month for finance (not a partner, so no share): %v", m)
	}
	if mine := editor.b.get("/v1/expenses?month=" + month).json["month"].(map[string]any); mine["share_paise"] == nil {
		t.Errorf("a partner's own share of the month is missing: %v", mine)
	}

	// The search bar finds it for a partner who is an editor, never for a viewer who is not a partner.
	searchFinds := func(u *person) bool {
		for _, g := range u.b.get("/v1/search?q=" + strings.ReplaceAll(vendor, " ", "%20")).json["groups"].([]any) {
			if m := g.(map[string]any); m["kind"] == "expenses" {
				return len(m["hits"].([]any)) > 0
			}
		}
		return false
	}
	if !searchFinds(editor) || searchFinds(viewer) {
		t.Errorf("search: a partner editor finds expenses %v, a viewer finds them %v", searchFinds(editor), searchFinds(viewer))
	}

	// Delete keeps it, with the reason, out of the list.
	if r := finance.b.post("/v1/expenses/"+finID+"/delete", map[string]any{"reason": ""}); r.code != 422 {
		t.Errorf("deleting without a reason: %d", r.code)
	}
	if r := finance.b.post("/v1/expenses/"+finID+"/delete", map[string]any{"reason": "Entered by mistake"}); r.code != 204 {
		t.Fatalf("delete: %d %s", r.code, r.body)
	}
	if r := finance.b.get("/v1/expenses/" + finID); r.json["status"] != "deleted" || r.json["delete_reason"] != "Entered by mistake" || r.json["can_change"] != false {
		t.Errorf("deleted expense: %s", r.body)
	}
	if n := e.queryInt(`SELECT count(*)::int FROM admin.audit_log WHERE entity = 'expense' AND entity_id = $1`, finID); n != 2 {
		t.Errorf("audit rows for the deleted expense: %d, want 2 (added, deleted)", n)
	}
}
