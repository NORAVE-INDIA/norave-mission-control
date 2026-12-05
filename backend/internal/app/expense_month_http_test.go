package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// Phase 9e3: the month at a glance. The list carries the month's spend per category, largest first; the month downloads
// as a CSV only with a fresh code, every cell safe in a spreadsheet, one audit row with the month and how many; a viewer
// who is not a partner gets neither.
func TestExpenseMonthHTTP(t *testing.T) {
	e := newEnv(t)
	owner, editor, viewer := e.join(auth.RoleOwner), e.join(auth.RoleEditor), e.join(auth.RoleViewer)
	vendor := "Testmonth " + strings.ToUpper(randHex(3))
	// A month long past, so nothing else in the development database is in it.
	const month, dayIn = "2001-03", "2001-03-10"
	t.Cleanup(func() {
		bg := context.Background()
		if _, err := e.mig.Exec(bg, `WITH gone AS (DELETE FROM finance.expense_shares WHERE expense_id IN (SELECT id FROM finance.expenses WHERE vendor_name LIKE $1))
			DELETE FROM finance.expenses WHERE vendor_name LIKE $1`, "%"+vendor+"%"); err != nil {
			t.Errorf("remove the test expenses: %v", err)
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
	list := editor.b.get("/v1/expenses?month=" + month)
	mustCode(t, "list as a partner", list, 200, "")
	rev = int(list.json["revision"].(float64))
	cats := map[string]string{}
	for _, c := range list.json["categories"].([]any) {
		m := c.(map[string]any)
		cats[m["name"].(string)] = m["id"].(string)
	}
	add := func(name, cat string, paise int) {
		t.Helper()
		r := editor.b.post("/v1/expenses", map[string]any{"version": 0, "partner_revision": rev, "expense_date": dayIn, "bill_date": "", "vendor_name": name,
			"vendor_gstin": "", "bill_number": "", "category_id": cats[cat], "description": "", "payment_mode": "upi", "paid_by": "company",
			"paid_by_partner": "", "taxable_paise": 0, "cgst_paise": 0, "sgst_paise": 0, "igst_paise": 0, "cess_paise": 0, "total_paise": paise,
			"place_of_supply": "", "reverse_charge": false, "input_credit": "", "split_mode": "shares", "split": []any{}, "notes": "", "confirm_duplicate": false})
		if r.code != 201 {
			t.Fatalf("add %s: %d %s", name, r.code, r.body)
		}
	}
	add(vendor, "Software and tools", 50000)
	add("=HYPERLINK(1) "+vendor, "Marketing", 120000)
	add(vendor+" again", "Software and tools", 25000)

	got := editor.b.get("/v1/expenses?month=" + month).json["month"].(map[string]any)["by_category"].([]any)
	if len(got) != 2 {
		t.Fatalf("two categories in the month: %v", got)
	}
	top, next := got[0].(map[string]any), got[1].(map[string]any)
	if top["name"] != "Marketing" || top["total_paise"] != float64(120000) || next["name"] != "Software and tools" || next["total_paise"] != float64(75000) ||
		next["expenses"] != float64(2) || next["category_id"] != cats["Software and tools"] {
		t.Errorf("the month by category, largest first: %v", got)
	}

	export := "/v1/expenses/export?month=" + month
	mustCode(t, "download without a fresh code", editor.b.get(export), 403, "STEP_UP_REQUIRED")
	if r := viewer.b.get(export); r.code != 403 {
		t.Errorf("a viewer downloaded expenses: %d", r.code)
	}
	e.stepUp(editor, editor.b)
	r := editor.b.get(export)
	mustCode(t, "download as a partner", r, 200, "")
	csv := string(r.body)
	if !strings.HasPrefix(csv, "\ufeffDate,Paid to,") || !strings.Contains(csv, "10 Mar 2001,"+vendor+",") || !strings.Contains(csv, ",500.00,,") ||
		!strings.Contains(csv, "'=HYPERLINK(1) "+vendor) || strings.Count(csv, "\n") != 4 || !strings.Contains(csv, "The company") {
		t.Errorf("the file:\n%s", csv)
	}
	// The printed month and the same as Markdown; an unknown format is refused.
	if r := editor.b.get(export + "&format=pdf"); r.code != 200 || !strings.HasPrefix(string(r.body), "%PDF") {
		t.Errorf("the PDF: %d %.80s", r.code, r.body)
	}
	md := editor.b.get(export + "&format=md")
	if body := string(md.body); md.code != 200 || !strings.Contains(body, " expenses, March 2001\n") || !strings.Contains(body, "| Marketing | 1 | ₹1,200 |") ||
		!strings.Contains(body, "**₹1,950**") || !strings.Contains(body, vendor+" again") {
		t.Errorf("the Markdown: %d\n%s", md.code, body)
	}
	mustCode(t, "an unknown format", editor.b.get(export+"&format=xls"), 400, "BAD_FORMAT")
	if after := e.queryStr(`SELECT COALESCE(string_agg(after::text, ' '), '') FROM admin.audit_log WHERE action = 'expenses.exported' AND request_id = ANY($1::text[])`,
		e.requestsSoFar()); !strings.Contains(after, `"month": "2001-03"`) || !strings.Contains(after, `"expenses": 3`) ||
		!strings.Contains(after, `"format": "pdf"`) || !strings.Contains(after, `"format": "md"`) {
		t.Errorf("the audit row: %s", after)
	}
}
