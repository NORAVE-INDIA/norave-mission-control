package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// Phase 11d: input credit by hand. The month lists every bill with GST by its state (waiting, no GSTIN, blocked by its
// category, reverse charge) and sums claimable, waiting and blocked; a bill without GST is not in it. Only owners, admins
// and finance see the month and mark a bill: a partner who is an editor and a viewer are refused. Seen needs a GSTR-2B
// month from the bill's own on; a bill without a GSTIN cannot be seen, one its category blocks cannot be blocked again,
// one without GST has nothing to mark. The same mark twice writes one audit row; taking it off puts the bill back to
// waiting; a partner reads the state on the expense; a deleted expense has nothing to mark.
func TestInputCreditHTTP(t *testing.T) {
	e := newEnv(t)
	owner, editor, finance, viewer := e.join(auth.RoleOwner), e.join(auth.RoleEditor), e.join(auth.RoleFinance), e.join(auth.RoleViewer)
	vendor := "Testcredit " + strings.ToUpper(randHex(3))
	// A month long past, so nothing else in the development database is in it.
	const month, dayIn = "2001-03", "2001-03-10"
	t.Cleanup(func() {
		bg := context.Background()
		for _, q := range []string{
			`DELETE FROM finance.expense_credit WHERE expense_id IN (SELECT id FROM finance.expenses WHERE vendor_name LIKE $1)`,
			`WITH gone AS (DELETE FROM finance.expense_shares WHERE expense_id IN (SELECT id FROM finance.expenses WHERE vendor_name LIKE $1))
			 DELETE FROM finance.expenses WHERE vendor_name LIKE $1`,
		} {
			if _, err := e.mig.Exec(bg, q, vendor+"%"); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
		if _, err := e.mig.Exec(bg, `DELETE FROM finance.partners WHERE staff_user_id = ANY($1::uuid[])`, []string{owner.id, editor.id}); err != nil {
			t.Errorf("remove the test partners: %v", err)
		}
	})
	rev := int(owner.b.get("/v1/partners").json["revision"].(float64))
	e.stepUp(owner, owner.b)
	if r := owner.b.call("PUT", "/v1/partners", map[string]any{"revision": rev, "equal": true,
		"partners": []map[string]any{{"staff_id": owner.id}, {"staff_id": editor.id}}}); r.code != 200 {
		t.Fatalf("set partners: %d %s", r.code, r.body)
	}
	list := finance.b.get("/v1/expenses?month=" + month)
	mustCode(t, "list as finance", list, 200, "")
	rev = int(list.json["revision"].(float64))
	cats := map[string]string{}
	for _, c := range list.json["categories"].([]any) {
		m := c.(map[string]any)
		cats[m["name"].(string)] = m["id"].(string)
	}
	add := func(name, cat, gstin string, gst int, reverse bool) string {
		t.Helper()
		taxable := 0
		if gst > 0 {
			taxable = 10000
		}
		r := finance.b.post("/v1/expenses", map[string]any{"version": 0, "partner_revision": rev, "expense_date": dayIn, "bill_date": dayIn,
			"vendor_name": vendor + " " + name, "vendor_gstin": gstin, "bill_number": "B-" + randHex(3), "category_id": cats[cat], "description": "",
			"payment_mode": "upi", "paid_by": "company", "paid_by_partner": "", "taxable_paise": taxable, "cgst_paise": gst / 2, "sgst_paise": gst / 2,
			"igst_paise": 0, "cess_paise": 0, "total_paise": 10000 + gst, "place_of_supply": "", "reverse_charge": reverse, "input_credit": "",
			"split_mode": "shares", "split": []any{}, "notes": "", "confirm_duplicate": false})
		if r.code != 201 {
			t.Fatalf("add %s: %d %s", name, r.code, r.body)
		}
		return r.json["id"].(string)
	}
	const gstin = "27AAPFU0939F1ZV"
	hosting := add("Hosting", "Software and tools", gstin, 1800, false)
	noGSTIN := add("Cab", "Travel", "", 500, false)
	food := add("Lunch", "Food and refreshments", gstin, 900, false)
	reverse := add("Advocate", "Professional fees", gstin, 1200, true)
	noGST := add("Stamps", "Office", "", 0, false)

	// Who may.
	mustCode(t, "a partner who is an editor sees no month", editor.b.get("/v1/expenses/credit?month="+month), 403, "FORBIDDEN")
	mustCode(t, "a viewer sees no month", viewer.b.get("/v1/expenses/credit?month="+month), 403, "")
	mustCode(t, "a partner who is an editor marks none", editor.b.call("PUT", "/v1/expenses/"+hosting+"/credit", map[string]any{"state": "blocked"}), 403, "FORBIDDEN")
	mustCode(t, "a viewer marks none", viewer.b.call("PUT", "/v1/expenses/"+hosting+"/credit", map[string]any{"state": "blocked"}), 403, "")

	read := func(label string, claimable, waiting, blocked float64, states map[string]string) {
		t.Helper()
		r := finance.b.get("/v1/expenses/credit?month=" + month)
		mustCode(t, label, r, 200, "")
		if r.json["claimable_paise"] != claimable || r.json["waiting_paise"] != waiting || r.json["blocked_paise"] != blocked {
			t.Errorf("%s: sums %v %v %v, want %v %v %v", label, r.json["claimable_paise"], r.json["waiting_paise"], r.json["blocked_paise"], claimable, waiting, blocked)
		}
		got := map[string]string{}
		for _, l := range r.arr("lines") {
			m := l.(map[string]any)
			got[m["id"].(string)] = m["credit"].(map[string]any)["state"].(string)
		}
		if len(got) != len(states) {
			t.Errorf("%s: %d lines, want %d (a bill without GST is not listed): %v", label, len(got), len(states), got)
		}
		for id, want := range states {
			if got[id] != want {
				t.Errorf("%s: %s is %q, want %q", label, id, got[id], want)
			}
		}
	}
	read("the month as the bills say", 0, 1800+1200, 500+900,
		map[string]string{hosting: "waiting", noGSTIN: "no_gstin", food: "blocked", reverse: "reverse_charge"})

	mark := func(id string, body map[string]any) *resp {
		return finance.b.call("PUT", "/v1/expenses/"+id+"/credit", body)
	}
	if r := mark(hosting, map[string]any{"state": "seen", "month": "2001-02"}); r.code != 422 || r.field("month") == "" {
		t.Errorf("a GSTR-2B month before the bill's is refused on the month: %d %s", r.code, r.body)
	}
	mustCode(t, "seen without a GSTIN", mark(noGSTIN, map[string]any{"state": "seen", "month": "2001-04"}), 422, "NO_GSTIN")
	mustCode(t, "seen on reverse charge", mark(reverse, map[string]any{"state": "seen", "month": "2001-04"}), 422, "REVERSE_CHARGE")
	mustCode(t, "blocking what its category blocks", mark(food, map[string]any{"state": "blocked"}), 422, "CREDIT_BLOCKED")
	mustCode(t, "a bill without GST", mark(noGST, map[string]any{"state": "blocked"}), 422, "NO_GST")

	seen := mark(hosting, map[string]any{"state": "seen", "month": "2001-04"})
	mustCode(t, "seen in April's GSTR-2B", seen, 200, "")
	if c := seen.json["credit"].(map[string]any); c["state"] != "seen" || c["month"] != "2001-04" || c["by_hand"] != true || c["set_by_name"] == "" {
		t.Errorf("the expense answers its new state: %v", c)
	}
	mustCode(t, "the same mark again", mark(hosting, map[string]any{"state": "seen", "month": "2001-04"}), 200, "")
	credits := func(id string) int {
		return e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'expense.credit' AND entity_id = $1`, id)
	}
	if n := credits(hosting); n != 1 {
		t.Errorf("the same mark twice writes one audit row: %d", n)
	}
	mustCode(t, "a cab blocked by hand", mark(noGSTIN, map[string]any{"state": "blocked"}), 200, "")
	read("after marking", 1800, 1200, 500+900, map[string]string{hosting: "seen", noGSTIN: "blocked", food: "blocked", reverse: "reverse_charge"})

	// A marked bill edited (its bill number) goes back to its own state, and the edit's audit row says so.
	got := finance.b.get("/v1/expenses/" + hosting).json
	got["bill_number"] = "B-CHANGED"
	got["partner_revision"], got["split"], got["confirm_duplicate"], got["add_bills"], got["remove_bills"] = rev, []any{}, false, []any{}, []any{}
	for _, k := range []string{"id", "status", "category_name", "paid_by_name", "credit", "created_by_name", "created_at", "updated_by_name", "updated_at", "shares", "bills", "can_change", "purchase_order_number"} {
		delete(got, k)
	}
	if r := finance.b.call("PUT", "/v1/expenses/"+hosting, got); r.code != 200 || r.json["credit"].(map[string]any)["state"] != "waiting" {
		t.Fatalf("an edited bill drops its mark: %d %s", r.code, r.body)
	}
	if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'expense.edited' AND entity_id = $1
		AND before->>'credit' LIKE 'Seen in GSTR-2B%' AND after->>'credit' = 'Waiting'`, hosting); n != 1 {
		t.Errorf("the edit's audit row names the mark taken off: %d", n)
	}
	mustCode(t, "seen again", mark(hosting, map[string]any{"state": "seen", "month": "2001-04"}), 200, "")

	// A partner reads the state on the expense.
	if c := editor.b.get("/v1/expenses/" + hosting).json["credit"].(map[string]any); c["state"] != "seen" {
		t.Errorf("a partner sees it seen: %v", c)
	}
	// Taken off: back to waiting, and said in the audit log.
	off := mark(hosting, map[string]any{"state": ""})
	mustCode(t, "the mark taken off", off, 200, "")
	if off.json["credit"].(map[string]any)["state"] != "waiting" || credits(hosting) != 3 {
		t.Errorf("back to waiting with a second audit row: %v, %d rows", off.json["credit"], credits(hosting))
	}
	// A deleted expense has nothing to mark.
	if r := finance.b.post("/v1/expenses/"+reverse+"/delete", map[string]any{"reason": "entered twice"}); r.code != 204 {
		t.Fatalf("delete: %d %s", r.code, r.body)
	}
	mustCode(t, "marking a deleted expense", mark(reverse, map[string]any{"state": "blocked"}), 409, "DELETED")
	mustCode(t, "a bad state", mark(hosting, map[string]any{"state": "maybe"}), 422, "VALIDATION")
}
