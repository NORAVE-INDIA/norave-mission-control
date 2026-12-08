package app_test

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Phase 11b: purchase cost per size. Finance sets a cost for two sizes from a week ago with a vendor; a new cost today
// ends it today, a second cost on the same day replaces the first (kept, marked), an earlier day than the cost in force
// is refused on the day and names the size, a future day too; an archived size takes no new cost; a switched off vendor
// is refused; a size of another product is not found. An editor, operations and a viewer neither see nor set costs; the
// product read carries no cost for anyone. Batch cost is shown to money roles only.
func TestPurchaseCostsHTTP(t *testing.T) {
	c := newCatEnv(t)
	id := c.newProduct("cost hat", c.skuPrefix("COST"))
	c.generate(id, []string{"M", "L", "XL"}, nil)
	ids, skus := c.variantIDs(id)
	path := "/v1/products/" + id + "/costs"

	// Who may.
	for _, p := range []*person{c.editor, c.ops, c.viewer} {
		mustCode(t, "read as "+p.role, p.b.get(path), 403, "FORBIDDEN")
		mustCode(t, "set as "+p.role, p.b.post(path, map[string]any{"variant_ids": ids[:1], "cost_paise": 50000}), 403, "FORBIDDEN")
	}
	empty := c.finance.b.get(path)
	mustCode(t, "finance reads", empty, 200, "")
	if len(empty.arr("items")) != 0 || empty.json["can_manage"] != true {
		t.Fatalf("no costs yet, finance may set: %s", empty.body)
	}

	// A vendor to buy from, and one switched off.
	vendor := c.finance.b.post("/v1/vendors", map[string]any{"name": c.name("Cost Tannery"), "makes": "Hats"})
	mustCode(t, "vendor", vendor, 201, "")
	off := c.finance.b.post("/v1/vendors", map[string]any{"name": c.name("Cost Closed")})
	mustCode(t, "vendor", off, 201, "")
	mustCode(t, "switch it off", c.finance.b.put("/v1/vendors/"+off.str("id"), map[string]any{"version": int(off.num("version")), "name": c.name("Cost Closed"), "active": false}), 200, "")
	// Registered after the catalog cleanup, so it runs first: the costs go, then the vendors they name.
	t.Cleanup(func() {
		c.e.exec(`DELETE FROM finance.variant_costs WHERE variant_id = ANY($1::uuid[])`, ids)
		c.e.exec(`DELETE FROM finance.vendors WHERE name LIKE $1`, c.e.prefix+"%")
	})

	week := c.day(-7)
	first := c.finance.b.post(path, map[string]any{"variant_ids": ids[:2], "cost_paise": 52000, "vendor_id": vendor.str("id"), "starts_on": week, "note": "  First quote "})
	mustCode(t, "set from a week ago", c.wrote("set cost", "cost.set", first), 200, "")
	if n := len(first.arr("items")); n != 2 {
		t.Fatalf("two rows: %d %s", n, first.body)
	}
	row := first.arr("items")[0].(map[string]any)
	if row["vendor_name"] != c.name("Cost Tannery") || row["starts_on"] != week || row["ends_on"] != "" || row["note"] != "First quote" {
		t.Errorf("row as set: %v", row)
	}

	today := c.finance.b.post(path, map[string]any{"variant_ids": ids[:1], "cost_paise": 55000})
	mustCode(t, "new cost today", c.wrote("set cost", "cost.set", today), 200, "")
	if n := c.sqlCount(`SELECT count(*) FROM finance.variant_costs WHERE variant_id = $1::uuid AND ends_on = $2::date AND replaced_at IS NULL`, ids[0], c.day(0)); n != 1 {
		t.Errorf("the week old cost ends today: %d", n)
	}
	fix := c.owner.b.post(path, map[string]any{"variant_ids": ids[:1], "cost_paise": 54000, "starts_on": c.day(0)})
	mustCode(t, "fixed the same day", c.wrote("set cost", "cost.set", fix), 200, "")
	if n := c.sqlCount(`SELECT count(*) FROM finance.variant_costs WHERE variant_id = $1::uuid AND replaced_at IS NOT NULL AND cost_paise = 55000`, ids[0]); n != 1 {
		t.Errorf("the same day cost is kept, marked replaced: %d", n)
	}
	if n := c.sqlCount(`SELECT count(*) FROM finance.variant_costs WHERE variant_id = $1::uuid AND ends_on IS NULL AND replaced_at IS NULL AND cost_paise = 54000`, ids[0]); n != 1 {
		t.Errorf("the fixed cost is the one in force: %d", n)
	}

	// The same save again (a second tap) changes nothing.
	mustCode(t, "the same save again", c.owner.b.post(path, map[string]any{"variant_ids": ids[:1], "cost_paise": 54000, "starts_on": c.day(0)}), 200, "")
	if n := c.sqlCount(`SELECT count(*) FROM finance.variant_costs WHERE variant_id = $1::uuid`, ids[0]); n != 3 {
		t.Errorf("a repeated save adds no row: %d rows", n)
	}
	// An ended row is never reopened, even by hand.
	if _, err := c.e.pool.Exec(context.Background(), `UPDATE finance.variant_costs SET ends_on = NULL WHERE variant_id = $1::uuid AND ends_on IS NOT NULL`, ids[0]); err == nil || !strings.Contains(err.Error(), "COST_ROW_LOCKED") {
		t.Errorf("reopening an ended cost is refused: %v", err)
	}

	early := c.finance.b.post(path, map[string]any{"variant_ids": ids[:1], "cost_paise": 50000, "starts_on": c.day(-3)})
	mustCode(t, "an earlier day", early, 422, "VALIDATION")
	if !strings.Contains(early.field("starts_on"), skus[0]) {
		t.Errorf("the refusal names the size: %s", early.body)
	}
	mustCode(t, "a future day", c.finance.b.post(path, map[string]any{"variant_ids": ids[:1], "cost_paise": 50000, "starts_on": c.day(2)}), 422, "VALIDATION")
	mustCode(t, "no cost", c.finance.b.post(path, map[string]any{"variant_ids": ids[:1], "cost_paise": 0}), 422, "VALIDATION")
	if r := c.finance.b.post(path, map[string]any{"variant_ids": ids[2:], "cost_paise": 50000, "vendor_id": off.str("id")}); r.code != 422 || r.field("vendor_id") == "" {
		t.Errorf("a switched off vendor is refused on the vendor: %d %s", r.code, r.body)
	}
	other := c.newProduct("cost other", c.skuPrefix("COSTO"))
	mustCode(t, "a size of another product", c.finance.b.post("/v1/products/"+other+"/costs", map[string]any{"variant_ids": ids[:1], "cost_paise": 50000}), 404, "NOT_FOUND")

	c.e.exec(`UPDATE catalog.variants SET status = 'archived' WHERE id = $1::uuid`, ids[2])
	if r := c.finance.b.post(path, map[string]any{"variant_ids": ids[2:], "cost_paise": 50000}); r.code != 422 || !strings.Contains(r.field("variant_ids"), "archived") {
		t.Errorf("an archived size takes no new cost: %d %s", r.code, r.body)
	}
	if all := c.finance.b.get(path); len(all.arr("items")) != 4 {
		t.Errorf("every row, the replaced one too: %s", all.body)
	}

	// The product read never carries a cost, for anyone.
	for _, p := range []*person{c.owner, c.viewer} {
		if r := p.b.get("/v1/products/" + id); strings.Contains(string(r.body), "cost_paise") || strings.Contains(string(r.body), "52000") {
			t.Errorf("%s product read has a cost: %s", p.role, r.body)
		}
	}

	// Batch cost: money roles only.
	pid, _ := c.readyProduct("cb")
	b := c.planBatch(t, pid, 4)
	c.e.exec(`UPDATE catalog.batches SET cost_paise = 400000 WHERE id = $1::uuid`, b.str("id"))
	for p, want := range map[*person]bool{c.owner: true, c.finance: true, c.viewer: false, c.ops: false, c.editor: false} {
		r := p.b.get("/v1/batches/" + b.str("id"))
		mustCode(t, "batch as "+p.role, r, 200, "")
		if got := r.json["cost_paise"] != nil; got != want {
			t.Errorf("%s sees batch cost %v, want %v", p.role, got, want)
		}
	}
}

// Phase 13b: the Margin page reads every sold line of the year (the development data has orders, batches, purchase
// orders and costs), adds them up, and lists the ones with no cost apart; only money and costs roles may open it.
func TestMarginHTTP(t *testing.T) {
	c := newCatEnv(t)
	now := time.Now()
	q := "/v1/margin?from=" + now.AddDate(-1, 0, 1).Format(time.DateOnly) + "&to=" + now.Format(time.DateOnly)
	for _, p := range []*person{c.owner, c.finance} {
		r := p.b.get(q)
		mustCode(t, "margin", r, 200, "")
		tot, _ := r.json["totals"].(map[string]any)
		if tot == nil || r.json["orders"] == nil || r.json["unknown"] == nil {
			t.Fatalf("the report: %s", r.body)
		}
		known, unknown := tot["lines"].(float64), tot["unknown_cost"].(float64)
		if int(unknown) != len(r.arr("unknown")) {
			t.Errorf("every line with no cost is listed apart: %v vs %d", unknown, len(r.arr("unknown")))
		}
		if known > 0 && tot["cm1_paise"].(float64) != tot["sales_paise"].(float64)-tot["credit_paise"].(float64)-tot["cost_paise"].(float64) {
			t.Errorf("CM1 adds up: %v", tot)
		}
	}
	// Narrowed to one order (as the order sheet links): only its lines, named by its number.
	for _, x := range c.owner.b.get(q).arr("orders") {
		g := x.(map[string]any)
		key := g["key"].(string)
		if strings.HasPrefix(key, "invoice:") {
			continue
		}
		one := c.owner.b.get(q + "&order=" + key)
		mustCode(t, "margin of one order", one, 200, "")
		tot := one.json["totals"].(map[string]any)
		only := one.json["only"].(map[string]any)
		if tot["lines"] != g["lines"] || tot["unknown_cost"] != g["unknown_cost"] || only["label"] != g["label"] || len(one.arr("orders")) != 1 {
			t.Errorf("one order: totals %v only %v, want the order's %v", tot, only, g)
		}
		break
	}
	for _, p := range []*person{c.editor, c.ops, c.viewer} {
		mustCode(t, "no margins without money and costs rights", p.b.get(q), 403, "")
	}
	mustCode(t, "a range the wrong way round", c.owner.b.get("/v1/margin?from=2026-12-09&to=2026-12-01"), 422, "VALIDATION")
}

// Phase 13c: profit and loss for this financial year. Every month adds up (sales less credit notes less the pieces
// less fees and running costs is profit, and the year is the months added), only money and costs roles read it, and
// the download for the CA asks for a fresh code and is written in the audit log.
func TestPnlHTTP(t *testing.T) {
	c := newCatEnv(t)
	r := c.finance.b.get("/v1/pnl")
	mustCode(t, "profit and loss", r, 200, "")
	var year float64
	for _, x := range r.arr("months") {
		m := x.(map[string]any)
		num := func(k string) float64 { return m[k].(float64) }
		if num("profit_paise") != num("sales_paise")-num("credit_paise")-num("cost_paise")-num("fees_paise")-num("running_paise") {
			t.Errorf("%v does not add up: %v", m["month"], m)
		}
		year += num("profit_paise")
	}
	if tot := r.json["total"].(map[string]any); tot["profit_paise"].(float64) != year {
		t.Errorf("the year is its months: %v vs %v", tot["profit_paise"], year)
	}
	mustCode(t, "a year still to come", c.finance.b.get("/v1/pnl?year=2099"), 422, "VALIDATION")
	for _, p := range []*person{c.editor, c.ops, c.viewer} {
		mustCode(t, "no profit and loss without money and costs rights", p.b.get("/v1/pnl"), 403, "")
	}
	if d := c.finance.b.get("/v1/pnl/download"); d.code != 403 || d.errCode() != "STEP_UP_REQUIRED" {
		t.Errorf("the download without a fresh code: %d %s", d.code, d.errCode())
	}
	c.e.stepUp(c.finance, c.finance.b)
	if d := c.finance.b.get("/v1/pnl/download"); d.code != 200 || !strings.Contains(string(d.body), "Cost of pieces sold") {
		t.Errorf("finance downloads the year: %d %.200s", d.code, d.body)
	}
	if d := c.finance.b.get("/v1/pnl/download?format=pdf"); d.code != 200 || !strings.HasPrefix(string(d.body), "%PDF") {
		t.Errorf("the year as a PDF: %d", d.code)
	}
	if d := c.finance.b.get("/v1/pnl/download?format=md"); d.code != 200 || !strings.Contains(string(d.body), "## Month by month") {
		t.Errorf("the year as Markdown: %d %.200s", d.code, d.body)
	}
	mustCode(t, "an unknown format", c.finance.b.get("/v1/pnl/download?format=xls"), 400, "BAD_FORMAT")
}

// Phase 13d: the dashboard's overview. Each part is there only for the roles that may see it: sales and margin for
// money and costs roles, and every role that reads the dashboard gets an answer; the sales match Margin's.
func TestDashboardOverviewHTTP(t *testing.T) {
	c := newCatEnv(t)
	q := "?from=" + time.Now().AddDate(0, 0, -89).Format(time.DateOnly) + "&to=" + time.Now().Format(time.DateOnly)
	owner := c.owner.b.get("/v1/dashboard/overview" + q)
	mustCode(t, "overview", owner, 200, "")
	if owner.json["orders"] == nil || owner.json["money"] == nil {
		t.Fatalf("the owner sees every part: %s", owner.body)
	}
	mg := c.owner.b.get("/v1/margin" + q)
	tot := mg.json["totals"].(map[string]any)
	if m := owner.json["money"].(map[string]any); m["sales_paise"].(float64) != tot["sales_paise"].(float64)-tot["credit_paise"].(float64) {
		t.Errorf("the overview's sales are Margin's: %v vs %v", m["sales_paise"], tot)
	}
	for _, p := range []*person{c.editor, c.ops, c.viewer} {
		r := p.b.get("/v1/dashboard/overview" + q)
		mustCode(t, "overview for a role without money", r, 200, "")
		if r.json["money"] != nil {
			t.Errorf("%s sees sales and margin: %s", p.role, r.body)
		}
	}
	if f := c.finance.b.get("/v1/dashboard/overview" + q); f.json["money"] == nil {
		t.Errorf("finance sees sales and margin: %s", f.body)
	}
	// D3: what shoppers paid only for money.view (owners, admins, finance), the counts for everyone who sees orders.
	for _, p := range []*person{c.owner, c.admin, c.editor, c.ops, c.finance, c.viewer} {
		o, _ := p.b.get("/v1/dashboard/overview" + q).json["orders"].(map[string]any)
		money := p.role == "owner" || p.role == "admin" || p.role == "finance"
		if o == nil || (o["paid_paise"] != nil) != money {
			t.Errorf("%s: orders %v, paid by shoppers shown %v, may see money %v", p.role, o != nil, o != nil && o["paid_paise"] != nil, money)
		}
		// D6: the real orders behind that money go with it, for the average order, and to nobody else.
		if o != nil && (o["money_orders"] != nil) != money {
			t.Errorf("%s: real orders behind the money shown %v, may see money %v", p.role, o["money_orders"] != nil, money)
		}
	}
	// D1: the money tiles open Margin and Profit and loss, so whoever sees them may open both, and nobody else.
	for _, p := range []*person{c.owner, c.admin, c.editor, c.ops, c.finance, c.viewer} {
		sees := p.b.get("/v1/dashboard/overview" + q).json["money"] != nil
		if mg, pl := p.b.get("/v1/margin"+q).code == 200, p.b.get("/v1/pnl").code == 200; sees != mg || sees != pl {
			t.Errorf("%s: money tiles %v, Margin opens %v, Profit and loss opens %v", p.role, sees, mg, pl)
		}
	}
}

// Phase 13e: the e-way bill limits. Owners, admins and finance read them, only the owner changes them (over the version
// read, audited), a limit under ₹1 is refused on its field, and an order's number needs an order that needs one.
func TestEwayLimitsHTTP(t *testing.T) {
	c := newCatEnv(t)
	var between, within int64
	var by string
	var at time.Time
	if err := c.e.mig.QueryRow(context.Background(), `SELECT between_paise, within_paise, updated_by_name, updated_at FROM finance.eway_settings`).Scan(&between, &within, &by, &at); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c.e.exec(`UPDATE finance.eway_settings SET between_paise = $1, within_paise = $2, updated_by_name = $3, updated_at = $4`, between, within, by, at)
	})
	got := c.owner.b.get("/v1/finance/eway")
	mustCode(t, "owner reads", got, 200, "")
	if got.json["can_change"] != true || got.num("default_paise") != 5000000 {
		t.Fatalf("the owner may change, the law's default: %s", got.body)
	}
	for _, p := range []*person{c.admin, c.finance} {
		r := p.b.get("/v1/finance/eway")
		mustCode(t, p.role+" reads", r, 200, "")
		if r.json["can_change"] != false {
			t.Errorf("%s may not change: %s", p.role, r.body)
		}
		mustCode(t, p.role+" saves", p.b.put("/v1/finance/eway", map[string]any{"between_paise": 5000000, "within_paise": 5000000, "version": int(r.num("version"))}), 403, "FORBIDDEN")
	}
	for _, p := range []*person{c.editor, c.ops, c.viewer} {
		mustCode(t, p.role+" reads", p.b.get("/v1/finance/eway"), 403, "")
	}
	v := int(got.num("version"))
	bad := c.owner.b.put("/v1/finance/eway", map[string]any{"between_paise": 50, "within_paise": 5000000, "version": v})
	mustCode(t, "under ₹1", bad, 422, "VALIDATION")
	if !strings.Contains(string(bad.body), "between_paise") {
		t.Errorf("the refusal names the field: %s", bad.body)
	}
	saved := c.owner.b.put("/v1/finance/eway", map[string]any{"between_paise": 5000000, "within_paise": 10000000, "version": v})
	mustCode(t, "owner saves", c.wrote("save limits", "eway.limits_saved", saved), 200, "")
	if saved.num("within_paise") != 10000000 || int(saved.num("version")) != v+1 {
		t.Errorf("saved: %s", saved.body)
	}
	mustCode(t, "over an old version", c.owner.b.put("/v1/finance/eway", map[string]any{"between_paise": 5000000, "within_paise": 5000000, "version": v}), 409, "STALE_VERSION")

	none := "/v1/orders/00000000-0000-4000-8000-000000000000/eway"
	mustCode(t, "a 12 digit number only", c.ops.b.put(none, map[string]any{"number": "12345"}), 422, "VALIDATION")
	mustCode(t, "an order that is not here", c.ops.b.put(none, map[string]any{"number": "123456789012"}), 404, "NOT_FOUND")
	mustCode(t, "a viewer types no number", c.viewer.b.put(none, map[string]any{"number": "123456789012"}), 403, "")
}
