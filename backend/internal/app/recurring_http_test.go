package app_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/finance/expenses"
)

// Phase 11c: recurring costs. A viewer who is not a partner sees none; a partner who is an editor adds one they pay
// themselves but not the company's or another partner's; finance adds the company's. On its day the worker adds the
// month as an expense made by "Recurring", split between the partners, once: a second run, and the same month again,
// add nothing; a cost behind by two months catches up to today. Pause stops the months and resume starts from today. A
// partner leaving pauses their cost by itself, with a quiet dot for the owner; finance gets a dot for each month added.
// End stops it for good and an edit over an old version is refused.
func TestRecurringCostsHTTP(t *testing.T) {
	e := newEnv(t)
	owner, editor, finance, viewer := e.join(auth.RoleOwner), e.join(auth.RoleEditor), e.join(auth.RoleFinance), e.join(auth.RoleViewer)
	vendor := "Testrecurring " + strings.ToUpper(randHex(3))
	bg := context.Background()
	t.Cleanup(func() {
		for _, q := range []string{
			`WITH gone AS (DELETE FROM finance.expense_shares WHERE expense_id IN (SELECT id FROM finance.expenses WHERE vendor_name LIKE $1))
			 DELETE FROM finance.expenses WHERE vendor_name LIKE $1`,
			`DELETE FROM finance.recurring_costs WHERE vendor_name LIKE $1`,
		} {
			if _, err := e.mig.Exec(bg, q, vendor+"%"); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
		if _, err := e.mig.Exec(bg, `DELETE FROM finance.partners WHERE staff_user_id = ANY($1::uuid[])`, []string{owner.id, editor.id}); err != nil {
			t.Errorf("cleanup partners: %v", err)
		}
	})
	setPartners := func(ids ...string) {
		t.Helper()
		rev := int(owner.b.get("/v1/partners").json["revision"].(float64))
		e.stepUp(owner, owner.b)
		ps := []map[string]any{}
		for _, id := range ids {
			ps = append(ps, map[string]any{"staff_id": id})
		}
		if r := owner.b.call("PUT", "/v1/partners", map[string]any{"revision": rev, "equal": true, "partners": ps}); r.code != 200 {
			t.Fatalf("set partners: %d %s", r.code, r.body)
		}
	}
	setPartners(owner.id, editor.id)
	list := editor.b.get("/v1/expenses")
	mustCode(t, "list as a partner", list, 200, "")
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
	ist := time.FixedZone("IST", 19800)
	now := e.clk.Now().In(ist)
	today := now.Format(time.DateOnly)
	body := func(over map[string]any) map[string]any {
		b := map[string]any{"version": 0, "vendor_name": vendor + " Hosting", "vendor_gstin": "", "vendor_id": "", "category_id": cat,
			"description": "Monthly hosting", "payment_mode": "card", "paid_by": "company", "paid_by_partner": "", "taxable_paise": 0,
			"cgst_paise": 0, "sgst_paise": 0, "igst_paise": 0, "cess_paise": 0, "total_paise": 150000, "day_of_month": now.Day(),
			"starts_on": now.AddDate(0, -3, 0).Format(time.DateOnly), "ends_on": ""}
		for k, v := range over {
			b[k] = v
		}
		return b
	}
	find := func(r *resp, name string) map[string]any {
		for _, it := range r.arr("items") {
			if m := it.(map[string]any); m["vendor_name"] == name {
				return m
			}
		}
		t.Fatalf("no recurring cost %q in %s", name, r.body)
		return nil
	}
	months := func(id string) int {
		return e.queryInt(`SELECT count(*) FROM finance.expenses WHERE recurring_id = $1::uuid AND status = 'recorded'`, id)
	}
	run := func() (int, int) {
		t.Helper()
		added, paused, err := expenses.NewService(e.pool, e.clk.Now).AddDue(bg)
		if err != nil {
			t.Fatalf("worker: %v", err)
		}
		return added, paused
	}

	// Who may.
	mustCode(t, "a viewer who is not a partner", viewer.b.get("/v1/expenses/recurring"), 403, "")
	mustCode(t, "a partner adds the company's", editor.b.post("/v1/expenses/recurring", body(nil)), 403, "FORBIDDEN")
	mustCode(t, "a partner adds another's", editor.b.post("/v1/expenses/recurring", body(map[string]any{"paid_by": "partner", "paid_by_partner": ownerPartner})), 403, "FORBIDDEN")
	mine := editor.b.post("/v1/expenses/recurring", body(map[string]any{"vendor_name": vendor + " Domain", "paid_by": "partner", "paid_by_partner": editorPartner, "total_paise": 90000}))
	mustCode(t, "a partner adds their own", mine, 201, "")
	if r := finance.b.post("/v1/expenses/recurring", body(map[string]any{"day_of_month": 0, "ends_on": "2020-01-01"})); r.code != 422 || r.field("day_of_month") == "" || r.field("ends_on") == "" {
		t.Errorf("a bad day and an end before the start are refused on their fields: %d %s", r.code, r.body)
	}
	added := finance.b.post("/v1/expenses/recurring", body(nil))
	mustCode(t, "finance adds the company's", added, 201, "")
	hosting := find(added, vendor+" Hosting")
	id := hosting["id"].(string)
	if hosting["next_due"] != today || hosting["state"] != "active" || hosting["can_change"] != true {
		t.Fatalf("a start three months ago begins today, never the months gone by: %v", hosting)
	}

	// The worker adds today's month, once.
	if a, _ := run(); a < 1 || months(id) != 1 {
		t.Fatalf("the worker adds the month: added %d, months %d", a, months(id))
	}
	if n := e.queryInt(`SELECT count(*) FROM finance.expenses WHERE recurring_id = $1::uuid AND created_by_name = 'Recurring' AND expense_date = $2::date
		AND (SELECT count(*) FROM finance.expense_shares s WHERE s.expense_id = expenses.id) = 2`, id, today); n != 1 {
		t.Errorf("made by Recurring, on its day, split between both partners: %d", n)
	}
	run()
	e.exec(`UPDATE finance.recurring_costs SET next_due = $2::date WHERE id = $1::uuid`, id, today)
	run()
	if months(id) != 1 {
		t.Errorf("a second run and the same month again add nothing: %d months", months(id))
	}
	// Behind by two months (the worker was down): both are caught up, this month stays once.
	e.exec(`UPDATE finance.recurring_costs SET next_due = $2::date WHERE id = $1::uuid`, id, now.AddDate(0, -2, 0).Format(time.DateOnly))
	run()
	if months(id) != 3 {
		t.Errorf("two months caught up: %d months", months(id))
	}
	if next := e.queryStr(`SELECT to_char(next_due, 'YYYY-MM-DD') FROM finance.recurring_costs WHERE id = $1::uuid`, id); next <= today {
		t.Errorf("the next due day is after today: %s", next)
	}

	// Pause and resume (the partner's own), and the version.
	domain := find(mine, vendor+" Domain")
	did := domain["id"].(string)
	base := months(did) // its month today was added by the runs above
	v := int(domain["version"].(float64))
	paused := editor.b.post("/v1/expenses/recurring/"+did+"/state", map[string]any{"action": "pause", "version": v})
	mustCode(t, "pause", paused, 200, "")
	if find(paused, vendor+" Domain")["state"] != "paused" {
		t.Errorf("paused: %s", paused.body)
	}
	mustCode(t, "a second pause is no error", editor.b.post("/v1/expenses/recurring/"+did+"/state", map[string]any{"action": "pause", "version": v}), 200, "")
	mustCode(t, "an old version", editor.b.post("/v1/expenses/recurring/"+did+"/state", map[string]any{"action": "resume", "version": v}), 409, "STALE_VERSION")
	run()
	e.exec(`UPDATE finance.recurring_costs SET next_due = $2::date WHERE id = $1::uuid`, did, today)
	run()
	if months(did) != base {
		t.Errorf("a paused cost adds nothing: %d, was %d", months(did), base)
	}
	resumed := editor.b.post("/v1/expenses/recurring/"+did+"/state", map[string]any{"action": "resume", "version": v + 1})
	mustCode(t, "resume", resumed, 200, "")
	if d := find(resumed, vendor+" Domain"); d["state"] != "active" || d["next_due"] != today {
		t.Errorf("resume starts from today: %v", d)
	}

	// The editor leaves the partners: their cost pauses itself, with a dot for the owner.
	setPartners(owner.id)
	run()
	// Due today again (its month is there already): the partner check comes first, so it pauses rather than skips.
	if months(did) != base || e.queryStr(`SELECT pause_reason FROM finance.recurring_costs WHERE id = $1::uuid`, did) != "The partner who pays it is no longer a partner." {
		t.Errorf("a cost whose partner left pauses itself: %d months, %q", months(did), e.queryStr(`SELECT pause_reason FROM finance.recurring_costs WHERE id = $1::uuid`, did))
	}
	kinds := func(p *person, row string) map[string]bool {
		got := map[string]bool{}
		for _, it := range p.b.get("/v1/news").arr("items") {
			if m := it.(map[string]any); strings.HasPrefix(m["row"].(string), row) || row == "" {
				got[m["kind"].(string)] = true
			}
		}
		return got
	}
	if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'recurring.paused' AND entity_id = $1 AND actor_label = 'Recurring'`, did); n != 1 {
		t.Errorf("pausing itself writes an audit row by Recurring: %d", n)
	}
	if !kinds(owner, "recurring-"+did)["recurring_paused"] {
		t.Errorf("the owner has a dot for the cost that paused itself")
	}
	if !kinds(finance, "")["recurring_added"] {
		t.Errorf("finance has a dot for a month added")
	}

	// An edit keeps a month that is due and not yet added (the worker runs every half hour).
	pending := now.AddDate(0, 0, -3)
	e.exec(`UPDATE finance.recurring_costs SET next_due = $2::date WHERE id = $1::uuid`, id, pending.Format(time.DateOnly))
	cur := find(finance.b.get("/v1/expenses/recurring"), vendor+" Hosting")
	edited := finance.b.put("/v1/expenses/recurring/"+id, body(map[string]any{"version": int(cur["version"].(float64)), "total_paise": 160000, "day_of_month": pending.Day()}))
	mustCode(t, "edit with a month due", edited, 200, "")
	if h := find(edited, vendor+" Hosting"); h["next_due"] != pending.Format(time.DateOnly) {
		t.Errorf("the month due is kept: next %v, want %s", h["next_due"], pending.Format(time.DateOnly))
	}

	// End stops it for good.
	cur = find(finance.b.get("/v1/expenses/recurring"), vendor+" Hosting")
	ended := finance.b.post("/v1/expenses/recurring/"+id+"/state", map[string]any{"action": "end", "version": int(cur["version"].(float64))})
	mustCode(t, "end", ended, 200, "")
	if h := find(ended, vendor+" Hosting"); h["state"] != "ended" || h["can_change"] != false || h["next_due"] != "" {
		t.Errorf("ended: %v", h)
	}
	mustCode(t, "an ended one is not changed", finance.b.put("/v1/expenses/recurring/"+id, body(map[string]any{"version": int(cur["version"].(float64)) + 1})), 409, "ENDED")
}
