package app_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/gst"
)

// testGSTIN makes a GSTIN that passes the check: a random PAN, then the one check character that fits.
func testGSTIN(t *testing.T) string {
	t.Helper()
	letters := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return 'A' + (r - '0')
		}
		return r
	}, strings.ToUpper(randHex(2)))
	pan := "AA" + letters[:3] + "1234F"
	for _, c := range "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ" {
		if g, err := gst.ParseGSTIN("27" + pan + "1Z" + string(c)); err == nil {
			return g.Number
		}
	}
	t.Fatalf("no check character fits %s", pan)
	return ""
}

func offers(list *resp, id string) bool {
	for _, v := range list.json["vendors"].([]any) {
		if v.(map[string]any)["id"] == id {
			return true
		}
	}
	return false
}

// Phase 11a: vendors. Finance adds one (the GSTIN checked, the name tidied), a second with the same name or GSTIN is
// refused on the right field, an edit over an old version is refused; operations sees vendors but not the spend and
// cannot add one; a viewer sees nothing; an expense names the vendor and the vendor shows the spend; a switched off
// vendor is not offered on new expenses but stays on old ones; the owner makes a vendor from a lead, twice gives the
// same one, finance (no Leads) may not.
func TestVendorsHTTP(t *testing.T) {
	e := newEnv(t)
	owner, finance, ops, viewer := e.join(auth.RoleOwner), e.join(auth.RoleFinance), e.join(auth.RoleOperations), e.join(auth.RoleViewer)
	name := "Testvendor " + strings.ToUpper(randHex(3))
	bg := context.Background()
	var leadID string
	if err := e.mig.QueryRow(bg, `INSERT INTO ops.leads (name, category, phone, source) VALUES ($1, 'Leather belts', '+91 98765 43210', 'manual') RETURNING id::text`,
		name+" Lead Works").Scan(&leadID); err != nil {
		t.Fatalf("lead: %v", err)
	}
	t.Cleanup(func() {
		if _, err := e.mig.Exec(bg, `WITH s AS (DELETE FROM finance.expense_shares WHERE expense_id IN (SELECT id FROM finance.expenses WHERE vendor_name LIKE $1))
			DELETE FROM finance.expenses WHERE vendor_name LIKE $1`, name+"%"); err != nil {
			t.Errorf("cleanup: %v", err)
		}
		if _, err := e.mig.Exec(bg, `DELETE FROM finance.vendors WHERE name LIKE $1`, name+"%"); err != nil {
			t.Errorf("cleanup: %v", err)
		}
		if _, err := e.mig.Exec(bg, `DELETE FROM ops.leads WHERE id = $1`, leadID); err != nil {
			t.Errorf("cleanup: %v", err)
		}
		// Last: the partners the expense was split between.
		if _, err := e.mig.Exec(bg, `DELETE FROM finance.partners WHERE staff_user_id = ANY($1::uuid[])`, []string{owner.id, finance.id}); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})

	gstin := testGSTIN(t)
	add := finance.b.post("/v1/vendors", map[string]any{"version": 0, "name": "  " + name + "   Tannery ", "gstin": strings.ToLower(gstin),
		"makes": "Belts", "phone": "", "email": "", "notes": "", "active": false})
	if add.code != 201 || add.str("name") != name+" Tannery" || add.str("gstin") != gstin || add.json["active"] != true || add.json["can_change"] != true {
		t.Fatalf("finance adds a vendor (tidied, active): %d %s", add.code, add.body)
	}
	id := add.str("id")
	if add.json["spend"] == nil {
		t.Errorf("finance sees the spend: %s", add.body)
	}

	if r := owner.b.post("/v1/vendors", map[string]any{"name": strings.ToUpper(name) + " TANNERY", "gstin": ""}); r.code != 422 || !strings.Contains(string(r.body), `"name"`) {
		t.Errorf("the same name in other letters is refused on the name: %d %s", r.code, r.body)
	}
	if r := owner.b.post("/v1/vendors", map[string]any{"name": name + " Other", "gstin": gstin}); r.code != 422 || !strings.Contains(string(r.body), "already on") {
		t.Errorf("the same GSTIN is refused on the GSTIN: %d %s", r.code, r.body)
	}
	if r := owner.b.post("/v1/vendors", map[string]any{"name": name + " Bad", "gstin": "27AAPFU0939F1ZX", "email": "not an email"}); r.code != 422 ||
		!strings.Contains(string(r.body), `"gstin"`) || !strings.Contains(string(r.body), `"email"`) {
		t.Errorf("a mistyped GSTIN and email are refused: %d %s", r.code, r.body)
	}
	if r := finance.b.call("PUT", "/v1/vendors/"+id, map[string]any{"version": 1, "name": name + " Tannery", "gstin": gstin, "makes": "Belts and wallets",
		"active": true}); r.code != 200 || r.str("makes") != "Belts and wallets" {
		t.Fatalf("finance edits: %d %s", r.code, r.body)
	}
	if r := owner.b.call("PUT", "/v1/vendors/"+id, map[string]any{"version": 1, "name": name + " Tannery", "active": true}); r.code != 409 {
		t.Errorf("an edit over an old version is refused: %d %s", r.code, r.body)
	}

	// Operations sees vendors (no spend) and changes none; a viewer sees nothing.
	if r := ops.b.get("/v1/vendors?q=" + strings.ReplaceAll(name, " ", "+")); r.code != 200 || !strings.Contains(string(r.body), id) {
		t.Errorf("operations lists vendors: %d %s", r.code, r.body)
	}
	if r := ops.b.get("/v1/vendors/" + id); r.code != 200 || r.json["spend"] != nil || r.json["can_change"] != false {
		t.Errorf("operations reads a vendor without the spend: %d %s", r.code, r.body)
	}
	if r := ops.b.post("/v1/vendors", map[string]any{"name": name + " Ops"}); r.code != 403 {
		t.Errorf("operations may not add a vendor: %d %s", r.code, r.body)
	}
	if r := viewer.b.get("/v1/vendors"); r.code != 403 {
		t.Errorf("a viewer sees no vendors: %d", r.code)
	}

	// From a lead: the owner (who sees Leads) makes one, a second tap gives the same; finance has no Leads.
	if r := finance.b.post("/v1/vendors/from-lead/"+leadID, map[string]any{}); r.code != 403 {
		t.Errorf("finance (no Leads) may not make a vendor from a lead: %d %s", r.code, r.body)
	}
	first := owner.b.post("/v1/vendors/from-lead/"+leadID, map[string]any{})
	if first.code != 200 || first.str("lead_id") != leadID || first.str("name") != name+" Lead Works" || first.str("makes") != "Leather belts" ||
		first.str("phone") != "+91 98765 43210" {
		t.Fatalf("the owner makes a vendor from a lead: %d %s", first.code, first.body)
	}
	if again := owner.b.post("/v1/vendors/from-lead/"+leadID, map[string]any{}); again.str("id") != first.str("id") {
		t.Errorf("a second tap gives the same vendor: %s", again.body)
	}

	// An expense names the vendor; the vendor shows what was spent.
	rev := int(owner.b.get("/v1/partners").json["revision"].(float64))
	e.stepUp(owner, owner.b)
	if r := owner.b.call("PUT", "/v1/partners", map[string]any{"revision": rev, "equal": true,
		"partners": []map[string]any{{"staff_id": owner.id}, {"staff_id": finance.id}}}); r.code != 200 {
		t.Fatalf("set partners: %d %s", r.code, r.body)
	}
	list := finance.b.get("/v1/expenses")
	if !offers(list, id) {
		t.Fatalf("the expense form offers the vendor: %s", list.body)
	}
	today := time.Now().In(gst.IST).Format(time.DateOnly)
	expense := func(vendorID string) *resp {
		return finance.b.post("/v1/expenses", map[string]any{"version": 0, "partner_revision": int(list.json["revision"].(float64)), "expense_date": today,
			"vendor_name": name + " Tannery", "vendor_id": vendorID, "category_id": list.json["categories"].([]any)[0].(map[string]any)["id"],
			"payment_mode": "upi", "paid_by": "company", "total_paise": 125000, "split_mode": "shares", "split": []any{}})
	}
	saved := expense(id)
	if saved.code != 201 || saved.str("vendor_id") != id {
		t.Fatalf("an expense names the vendor: %d %s", saved.code, saved.body)
	}
	// Quick add (9e1): the payee comes back with its category, and finance's last payment mode.
	recent := finance.b.get("/v1/expenses").json["recent"].(map[string]any)
	if recent["payment_mode"] != "upi" {
		t.Errorf("the last payment mode: %v", recent["payment_mode"])
	}
	if p := recent["payees"].([]any)[0].(map[string]any); p["name"] != name+" Tannery" || p["vendor_id"] != id || p["category_id"] != list.json["categories"].([]any)[0].(map[string]any)["id"] {
		t.Errorf("the newest payee with its category: %v", p)
	}
	if r := finance.b.get("/v1/vendors/" + id); r.json["spend"].(map[string]any)["total_paise"] != float64(125000) {
		t.Errorf("the vendor shows the spend: %s", r.body)
	}
	if r := expense("8f14e45f-ceea-467a-9575-000000000000"); r.code != 422 || !strings.Contains(string(r.body), "vendor_id") {
		t.Errorf("a vendor that is not there is refused: %d %s", r.code, r.body)
	}

	// Switched off: not offered, refused on a new expense, kept on the old one.
	if r := finance.b.call("PUT", "/v1/vendors/"+id, map[string]any{"version": 2, "name": name + " Tannery", "gstin": gstin, "active": false}); r.code != 200 {
		t.Fatalf("switch off: %d %s", r.code, r.body)
	}
	if offers(finance.b.get("/v1/expenses"), id) {
		t.Errorf("a switched off vendor is still offered")
	}
	if r := expense(id); r.code != 422 {
		t.Errorf("a new expense may not name a switched off vendor: %d %s", r.code, r.body)
	}
	old := finance.b.get("/v1/expenses/" + saved.str("id"))
	edit := map[string]any{"split": []any{}}
	for _, k := range []string{"version", "expense_date", "bill_date", "vendor_name", "vendor_gstin", "vendor_id", "bill_number", "category_id",
		"description", "payment_mode", "paid_by", "paid_by_partner", "taxable_paise", "cgst_paise", "sgst_paise", "igst_paise", "cess_paise",
		"total_paise", "place_of_supply", "reverse_charge", "input_credit", "split_mode"} {
		edit[k] = old.json[k]
	}
	edit["notes"] = "kept"
	if r := finance.b.call("PUT", "/v1/expenses/"+saved.str("id"), edit); r.code != 200 || r.str("vendor_id") != id {
		t.Errorf("the old expense keeps its switched off vendor when edited: %d %s", r.code, r.body)
	}
}
