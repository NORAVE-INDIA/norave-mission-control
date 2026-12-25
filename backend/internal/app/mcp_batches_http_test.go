package app_test

import (
	"strings"
	"testing"
)

// Phase 18, F3c: Batch 01 planned, opened, moved, closed, started, arrived and dispatched from an owner's app; the
// three fresh code steps run only once the person approves them on the Approve page; delivery read and saved.
func TestMCPBatchesHTTP(t *testing.T) {
	c := newCatEnv(t)
	e := c.e
	owner := c.owner
	oa := newMCPApp(e)
	oa.connect(owner, true)

	product, sizes := c.readyProduct("btch")
	mustCode(t, "publish", c.publishAs(owner.b, product, "First release"), 200, "")
	shown := func() string {
		return e.queryStr(`SELECT sell_state FROM catalog_public.products_v1 WHERE id = $1::uuid`, product)
	}

	call := func(tool string, args map[string]any) string {
		t.Helper()
		out, isErr := oa.call(oa.access, tool, args)
		if isErr {
			t.Fatalf("%s: %s", tool, out)
		}
		return out
	}
	refused := func(tool string, args map[string]any, want string) {
		t.Helper()
		if out, isErr := oa.call(oa.access, tool, args); !isErr || !strings.Contains(out, want) {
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
	approve := func(tool string, args map[string]any, want string) string {
		t.Helper()
		ask := call(tool, args)
		if !strings.Contains(ask, "/approve#") {
			t.Fatalf("%s gives no approval page: %s", tool, ask)
		}
		key := between(ask, `"confirm_key":"`, `"`)
		chk := owner.b.post("/v1/mcp/approvals/check", map[string]string{"key": key})
		if !strings.Contains(chk.str("action"), want) {
			t.Fatalf("%s: the Approve page says %q, want %q", tool, chk.str("action"), want)
		}
		args["confirm_key"] = key
		if out := call(tool, args); !strings.Contains(out, "Not approved yet") {
			t.Fatalf("%s ran before it was approved: %s", tool, out)
		}
		e.stepUp(owner, owner.b)
		mustCode(t, "approve "+tool, owner.b.post("/v1/mcp/approvals/approve", map[string]string{"key": key}), 200, "")
		return call(tool, args)
	}
	var batch string
	version := func() float64 {
		t.Helper()
		return owner.b.get("/v1/batches/" + batch).num("version")
	}
	step := func(more map[string]any) map[string]any {
		args := map[string]any{"id": batch, "version": version()}
		for k, v := range more {
			args[k] = v
		}
		return args
	}

	// Plan, then change the plan; nothing shows on the store yet.
	planned := yes("plan_batch", map[string]any{"product_id": product, "pieces": 4, "go_ahead": 1, "opens_on": c.day(0), "closes_on": c.day(14), "dispatch_by": c.day(60)}, "4 pieces")
	batch = between(planned, `"id":"`, `"`)
	refused("plan_batch", map[string]any{"product_id": product, "pieces": 4, "go_ahead": 1, "opens_on": c.day(5), "closes_on": c.day(2), "dispatch_by": c.day(60)}, "closes_on")
	yes("update_batch", step(map[string]any{"pieces": 6}), "6 pieces")
	if shown() == "preorder" {
		t.Fatal("a planned batch shows on the store")
	}
	refused("update_batch", map[string]any{"id": batch, "version": version() - 1, "pieces": 7}, "read get_batches again")
	refused("close_batch", step(nil), "not open for it")

	// Opening asks the person's fresh code on the Approve page; then the product turns Pre-order on the store.
	approve("open_batch", step(nil), "turns Pre-order on the store")
	if shown() != "preorder" {
		t.Fatalf("the store shows %q after opening", shown())
	}
	refused("batch_new_date", step(map[string]any{"dispatch_by": c.day(30)}), "comes after the one promised")
	approve("batch_new_date", step(map[string]any{"dispatch_by": c.day(75)}), "Move the dispatch day")
	if got := owner.b.get("/v1/batches/" + batch).str("dispatch_by"); got != c.day(75) {
		t.Fatalf("dispatch day %s", got)
	}

	refused("batch_new_date", step(map[string]any{"dispatch_by": c.day(90)}), "not open for it")
	yes("close_batch", step(nil), "Stop reservations")
	yes("batch_go_ahead", step(map[string]any{"maker_name": "Test maker", "cost_rupees": 45000}), "Tell Test maker to start")
	refused("batch_arrived", step(map[string]any{"sizes": []any{map[string]any{"variant_id": product, "good": 1}}}), "not a size of this batch")
	approve("batch_arrived", step(map[string]any{"sizes": []any{
		map[string]any{"variant_id": sizes[0], "good": 4}, map[string]any{"variant_id": sizes[1], "good": 2},
	}}), "6 go into stock")
	yes("dispatch_batch", step(nil), "dispatched")
	if got := owner.b.get("/v1/batches/" + batch).str("state"); got != "dispatched" {
		t.Fatalf("batch state %s", got)
	}
	if out := call("get_batches", map[string]any{"product": product}); !strings.Contains(out, batch) {
		t.Fatalf("get_batches: %s", out)
	}
	if out := call("get_batches", map[string]any{"id": batch, "orders": true, "size": 10}); !strings.Contains(out, `"items"`) {
		t.Fatalf("get_batches orders: %s", out)
	}

	// Delivery: read, and a save of the same settings asks first and changes nothing.
	if out := call("get_delivery", map[string]any{}); !strings.Contains(out, "couriers") {
		t.Fatalf("get_delivery: %s", out)
	}
	before := int(owner.b.get("/v1/delivery").num("version"))
	yes("update_delivery", map[string]any{}, "Shoppers see the new window and arrival dates at once")
	if int(owner.b.get("/v1/delivery").num("version")) != before {
		t.Fatal("saving the same delivery settings made a new version")
	}
	refused("update_delivery", map[string]any{"couriers": []any{}}, "Keep at least one courier")
	refused("update_delivery", map[string]any{"ready_min_days": 10, "ready_max_days": 5}, "ready_max_days")

	// Operations reads batches but plans and opens none.
	ops := newMCPApp(e)
	ops.connect(c.ops, true)
	list := string(ops.rpc(ops.access, "tools/list", "", nil).body)
	if !strings.Contains(list, `"name":"get_batches"`) || strings.Contains(list, `"name":"plan_batch"`) || strings.Contains(list, `"name":"open_batch"`) {
		t.Fatal("operations' tools: get_batches yes, plan_batch and open_batch no")
	}
	tried := ops.rpc(ops.access, "tools/call", "plan_batch", map[string]any{"name": "plan_batch", "arguments": map[string]any{"product_id": product, "pieces": 4}})
	if !strings.Contains(string(tried.body), `unknown tool \"plan_batch\"`) {
		t.Fatalf("operations called plan_batch: %s", tried.body)
	}
}
