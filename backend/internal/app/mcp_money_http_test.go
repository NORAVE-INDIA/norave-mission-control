package app_test

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Phase 18, F6b2: money from the chat. Finance sets a purchase cost (asked first, in paise, for every size or some),
// every report answers the screen's own numbers, Razorpay is checked and a row marked reviewed; an editor sees none.
func TestMCPMoneyHTTP(t *testing.T) {
	c := newCatEnv(t)
	e := c.e
	id := c.newProduct("mcp cost hat", c.skuPrefix("MCPC"))
	c.generate(id, []string{"M", "L", "XL"}, nil)
	ids, _ := c.variantIDs(id)
	t.Cleanup(func() { e.exec(`DELETE FROM finance.variant_costs WHERE variant_id = ANY($1::uuid[])`, ids) })
	fa, ea := newMCPApp(e), newMCPApp(e)
	fa.connect(c.finance, true)
	ea.connect(c.editor, true)
	call := func(tool string, args map[string]any) string {
		t.Helper()
		out, isErr := fa.call(fa.access, tool, args)
		if isErr {
			t.Fatalf("%s: %s", tool, out)
		}
		return out
	}
	refused := func(tool string, args map[string]any, want string) {
		t.Helper()
		if out, isErr := fa.call(fa.access, tool, args); !isErr || !strings.Contains(out, want) {
			t.Fatalf("%s should be refused with %q: %v %s", tool, want, isErr, out)
		}
	}
	yes := func(tool string, args map[string]any, want string) string {
		t.Helper()
		prev := call(tool, args)
		if !strings.Contains(prev, want) || !strings.Contains(prev, "confirm_key") {
			t.Fatalf("%s preview, want %q: %s", tool, want, prev)
		}
		args["confirm_key"] = between(prev, `"confirm_key":"`, `"`)
		return call(tool, args)
	}
	if l := string(ea.rpc(ea.access, "tools/list", "", nil).body); strings.Contains(l, `"name":"money_report"`) || strings.Contains(l, `"name":"set_cost"`) {
		t.Fatal("an editor's app lists money tools")
	}
	for tool, args := range map[string]map[string]any{"money_report": {"view": "profit"}, "get_costs": {"product_id": id}, "set_cost": {"product_id": id, "cost_paise": 1}} {
		if out := string(ea.rpc(ea.access, "tools/call", tool, map[string]any{"name": tool, "arguments": args}).body); !strings.Contains(out, "unknown tool") {
			t.Errorf("an editor called %s: %s", tool, out)
		}
	}
	// XL is archived: every size means M and L; naming it, a size of another product, or a wrong shape is refused first.
	e.exec(`UPDATE catalog.variants SET status = 'archived' WHERE id = $1::uuid`, ids[2])
	refused("set_cost", map[string]any{"product_id": id, "variant_ids": []any{ids[2]}, "cost_paise": 240000}, "archived")
	refused("set_cost", map[string]any{"product_id": id, "variant_ids": []any{randUUID()}, "cost_paise": 240000}, "not a size of")
	refused("set_cost", map[string]any{"product_id": id, "variant_ids": ids[0], "cost_paise": 240000}, "is a list")
	refused("set_cost", map[string]any{"product_id": id, "cost_paise": 240000, "starts_on": "2999-01-01"}, "today or an earlier day")
	refused("set_cost", map[string]any{"product_id": id, "cost_paise": 100_000_001}, "up to ₹10,00,000")
	refused("set_cost", map[string]any{"product_id": id, "cost_paise": 240000, "note": strings.Repeat("a", 201)}, "200 characters")
	off := c.finance.b.post("/v1/vendors", map[string]any{"name": c.name("Mcp Closed")})
	mustCode(t, "vendor", off, 201, "")
	t.Cleanup(func() { e.exec(`DELETE FROM finance.vendors WHERE id = $1::uuid`, off.str("id")) })
	mustCode(t, "switch it off", c.finance.b.put("/v1/vendors/"+off.str("id"), map[string]any{"version": int(off.num("version")), "name": c.name("Mcp Closed"), "active": false}), 200, "")
	refused("set_cost", map[string]any{"product_id": id, "cost_paise": 240000, "vendor_id": off.str("id")}, "switched off")

	// Costs: every size, then one size, each asked first and in paise.
	if out := call("get_costs", map[string]any{"product_id": id}); !strings.Contains(out, `"items":[]`) {
		t.Fatalf("get_costs before: %s", out)
	}
	yes("set_cost", map[string]any{"product_id": id, "cost_paise": 240000}, "M and L, to ₹2,400 a piece from today")
	yes("set_cost", map[string]any{"product_id": id, "variant_ids": []any{ids[0]}, "cost_paise": 250000}, ", M, to ₹2,500")
	if n := e.queryInt(`SELECT count(*) FROM finance.variant_costs WHERE variant_id = ANY($1::uuid[]) AND ends_on IS NULL AND replaced_at IS NULL AND cost_paise IN (240000, 250000)`, ids); n != 2 {
		t.Fatalf("costs now: %d", n)
	}

	// Each report is the screen's own numbers.
	day := time.Now().In(istZone).Format(time.DateOnly)
	same := func(view string, args map[string]any, screen string) {
		t.Helper()
		args["view"] = view
		var got struct {
			Numbers any `json:"numbers"`
		}
		if err := json.Unmarshal([]byte(call("money_report", args)), &got); err != nil {
			t.Fatal(err)
		}
		r := c.finance.b.get(screen)
		var want any
		if err := json.Unmarshal(r.body, &want); err != nil || !reflect.DeepEqual(got.Numbers, want) {
			t.Fatalf("money_report %s differs from %s (%v)", view, screen, err)
		}
	}
	same("margin", map[string]any{"from": day, "to": day, "product": id}, "/v1/margin?from="+day+"&to="+day+"&product="+id)
	same("profit", map[string]any{}, "/v1/pnl")
	refused("money_report", map[string]any{"view": "profit", "month": "2026-11"}, "does not apply to the profit report")
	refused("money_report", map[string]any{"view": "profit", "year": 2026.5}, "not a value the profit report reads")

	// Razorpay: checked now, an adjustment marked reviewed once, one payout read.
	bg := context.Background()
	tag := strings.ToLower(randHex(4))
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
	setl, adj := "setl_test"+tag, "adj_test"+tag
	rzpFake.set("rzp_live_fake", "secret", 0, []map[string]any{{"entity_id": adj, "type": "adjustment", "debit": 100, "amount": 100, "settled": true,
		"created_at": now + 30, "settled_at": now - 3600, "settlement_id": setl}},
		[]map[string]any{{"id": setl, "amount": 9900, "status": "processed", "utr": "UTR" + tag, "created_at": now - 3600}})
	call("check_payouts", nil)
	if out := call("money_report", map[string]any{"view": "payouts"}); !strings.Contains(out, adj) {
		t.Fatalf("the adjustment needs a look: %s", out)
	}
	refused("mark_payout_reviewed", map[string]any{"type": "adjustment", "entity_id": "../payouts"}, "as the payouts report gives them")
	call("mark_payout_reviewed", map[string]any{"type": "adjustment", "entity_id": adj})
	call("mark_payout_reviewed", map[string]any{"type": "adjustment", "entity_id": adj})
	if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE entity_id = $1`, adj); n != 1 {
		t.Fatalf("reviewed recorded %d times", n)
	}
	if out := call("money_report", map[string]any{"view": "payout", "id": setl}); !strings.Contains(out, "UTR"+tag) {
		t.Fatalf("one payout: %s", out)
	}
	// The owner reads the same reports.
	oa := newMCPApp(e)
	oa.connect(c.owner, true)
	if out, isErr := oa.call(oa.access, "money_report", map[string]any{"view": "payouts"}); isErr || !strings.Contains(out, setl) || strings.Contains(out, `"key":"`) {
		t.Fatalf("the owner's payouts: %v %s", isErr, out)
	}
}
