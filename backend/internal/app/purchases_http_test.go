package app_test

import (
	"context"
	"strings"
	"testing"
)

// Phase 12a: purchase orders. Finance makes a draft to a vendor for two sizes; a new line starts at the size's last PO
// price, else its purchase cost. Operations see it with no prices; an editor and a viewer see none. A draft changes at
// its version; ordering needs the expected day and fixes the lines (the database refuses a line change after that). A
// switched off vendor takes no new PO. A PO may fill one batch, of that product's sizes only; the batch shows its PO
// (the number only to someone who may not open POs). Past its day it is late (a loud dot); cancelling needs a reason and
// ends it. The vendor lists its POs, the search bar finds them, and every change is in the audit log.
func TestPurchaseOrdersHTTP(t *testing.T) {
	c := newCatEnv(t)
	hat := c.newProduct("po hat", c.skuPrefix("POH"))
	c.generate(hat, []string{"M", "L"}, nil)
	ids, _ := c.variantIDs(hat)
	belt := c.newProduct("po belt", c.skuPrefix("POB"))
	c.generate(belt, []string{"32"}, nil)
	beltIDs, _ := c.variantIDs(belt)

	vendor := c.finance.b.post("/v1/vendors", map[string]any{"name": c.name("PO Tannery"), "makes": "Hats"})
	mustCode(t, "vendor", vendor, 201, "")
	vid := vendor.str("id")
	off := c.finance.b.post("/v1/vendors", map[string]any{"name": c.name("PO Closed")})
	mustCode(t, "vendor", off, 201, "")
	mustCode(t, "switch it off", c.finance.b.put("/v1/vendors/"+off.str("id"), map[string]any{"version": int(off.num("version")), "name": c.name("PO Closed"), "active": false}), 200, "")
	// Registered after the catalog cleanup, so it runs first: POs and costs go, then the vendors they name. A PO's lines
	// go only while it is a draft, so each is put back to a draft first.
	t.Cleanup(func() {
		bg := context.Background()
		for _, q := range []string{
			`UPDATE finance.purchase_orders SET state = 'draft', end_reason = NULL, ended_at = NULL WHERE vendor_id IN (SELECT id FROM finance.vendors WHERE name LIKE $1)`,
			`DELETE FROM finance.purchase_order_lines WHERE po_id IN (SELECT p.id FROM finance.purchase_orders p JOIN finance.vendors v ON v.id = p.vendor_id WHERE v.name LIKE $1)`,
			`DELETE FROM finance.purchase_orders WHERE vendor_id IN (SELECT id FROM finance.vendors WHERE name LIKE $1)`,
			`DELETE FROM finance.variant_costs WHERE vendor_id IN (SELECT id FROM finance.vendors WHERE name LIKE $1)`,
			`DELETE FROM finance.vendors WHERE name LIKE $1`,
		} {
			if _, err := c.e.mig.Exec(bg, q, c.e.prefix+"%"); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	})

	// Who may.
	for _, p := range []*person{c.editor, c.viewer} {
		mustCode(t, "list as "+p.role, p.b.get("/v1/purchase-orders"), 403, "")
	}
	mustCode(t, "operations make none", c.ops.b.post("/v1/purchase-orders", map[string]any{"vendor_id": vid}), 403, "")
	mustCode(t, "operations read no form", c.ops.b.get("/v1/purchase-orders/form"), 403, "")

	// A new line starts at the size's purchase cost when it has no earlier PO.
	mustCode(t, "a cost for M", c.finance.b.post("/v1/products/"+hat+"/costs", map[string]any{"variant_ids": ids[:1], "cost_paise": 52000, "vendor_id": vid}), 200, "")
	start := func(variant string) any {
		for _, z := range c.finance.b.get("/v1/purchase-orders/form").arr("sizes") {
			if m := z.(map[string]any); m["variant_id"] == variant {
				return m["start_price_paise"]
			}
		}
		t.Fatalf("size %s not offered", variant)
		return nil
	}
	if start(ids[0]) != 52000.0 || start(ids[1]) != nil {
		t.Errorf("start prices: M %v (its cost), L %v (none)", start(ids[0]), start(ids[1]))
	}

	lines := func(qm, ql int) []map[string]any {
		return []map[string]any{{"variant_id": ids[0], "quantity": qm, "price_paise": 50000}, {"variant_id": ids[1], "quantity": ql, "price_paise": 48000}}
	}
	made := c.finance.b.post("/v1/purchase-orders", map[string]any{"version": 0, "vendor_id": vid, "expected_on": c.day(10), "note": " first run ", "lines": lines(24, 12)})
	mustCode(t, "finance makes a draft", made, 201, "")
	po := made.str("id")
	if made.json["state"] != "draft" || !strings.HasPrefix(made.str("number"), "PO-") || made.json["value_paise"] != float64(24*50000+12*48000) || made.json["pieces"] != 36.0 || made.json["note"] != "first run" {
		t.Fatalf("the draft: %s", made.body)
	}
	if start(ids[0]) != 50000.0 {
		t.Errorf("a new line now starts at the last PO price: %v", start(ids[0]))
	}
	asOps := c.ops.b.get("/v1/purchase-orders/" + po)
	mustCode(t, "operations read it", asOps, 200, "")
	if asOps.json["value_paise"] != nil || asOps.arr("lines")[0].(map[string]any)["price_paise"] != nil || asOps.json["can_manage"] != false {
		t.Errorf("operations see no prices: %s", asOps.body)
	}
	if l := c.ops.b.get("/v1/purchase-orders"); l.json["amounts"] != false || l.arr("items")[0].(map[string]any)["value_paise"] != nil {
		t.Errorf("operations' list has no amounts: %s", l.body)
	}

	// A draft changes at its version.
	changed := c.finance.b.put("/v1/purchase-orders/"+po, map[string]any{"version": 1, "vendor_id": vid, "expected_on": c.day(10), "lines": lines(30, 12)})
	mustCode(t, "change the draft", changed, 200, "")
	mustCode(t, "over an old version", c.finance.b.put("/v1/purchase-orders/"+po, map[string]any{"version": 1, "vendor_id": vid, "lines": lines(1, 1)}), 409, "STALE_VERSION")

	// Ordering needs the day the maker said; then the lines are fixed.
	noDay := c.finance.b.post("/v1/purchase-orders", map[string]any{"version": 0, "vendor_id": vid, "lines": lines(1, 1)[:1]})
	mustCode(t, "a draft with no day", noDay, 201, "")
	if r := c.finance.b.post("/v1/purchase-orders/"+noDay.str("id")+"/order", map[string]any{"version": 1}); r.code != 422 || r.field("expected_on") == "" {
		t.Errorf("ordering with no day is refused on the day: %d %s", r.code, r.body)
	}
	// A draft is checked again as it is sent: a size archived since it was saved is refused.
	c.e.exec(`UPDATE finance.purchase_orders SET expected_on = (now() AT TIME ZONE 'Asia/Kolkata')::date + 5 WHERE id = $1::uuid`, noDay.str("id"))
	c.e.exec(`UPDATE catalog.variants SET status = 'archived' WHERE id = $1::uuid`, ids[0])
	if r := c.finance.b.post("/v1/purchase-orders/"+noDay.str("id")+"/order", map[string]any{"version": 1}); r.code != 422 || r.field("lines.0") == "" {
		t.Errorf("ordering a draft whose size was archived is refused on that size: %d %s", r.code, r.body)
	}
	c.e.exec(`UPDATE catalog.variants SET status = 'active' WHERE id = $1::uuid`, ids[0])
	ordered := c.finance.b.post("/v1/purchase-orders/"+po+"/order", map[string]any{"version": 2})
	mustCode(t, "order it", ordered, 200, "")
	if ordered.json["state"] != "ordered" || ordered.json["ordered_by_name"] == "" {
		t.Errorf("ordered: %s", ordered.body)
	}
	mustCode(t, "an ordered PO does not change", c.finance.b.put("/v1/purchase-orders/"+po, map[string]any{"version": 3, "vendor_id": vid, "lines": lines(1, 1)}), 409, "NOT_DRAFT")
	if _, err := c.e.pool.Exec(context.Background(), `UPDATE finance.purchase_order_lines SET quantity = 1 WHERE po_id = $1::uuid`, po); err == nil || !strings.Contains(err.Error(), "PO_LINES_FIXED") {
		t.Errorf("the database refuses changing an ordered PO's lines: %v", err)
	}

	// A switched off vendor takes no new PO.
	if r := c.finance.b.post("/v1/purchase-orders", map[string]any{"version": 0, "vendor_id": off.str("id"), "lines": lines(1, 1)}); r.code != 422 || r.field("vendor_id") == "" {
		t.Errorf("a switched off vendor is refused on the vendor: %d %s", r.code, r.body)
	}

	// A PO fills one batch, of that product's sizes only.
	batch := c.planBatch(t, hat, 20).str("id")
	forBatch := c.finance.b.post("/v1/purchase-orders", map[string]any{"version": 0, "vendor_id": vid, "batch_id": batch, "lines": lines(10, 10)})
	mustCode(t, "a PO for the batch", forBatch, 201, "")
	if r := c.finance.b.post("/v1/purchase-orders", map[string]any{"version": 0, "vendor_id": vid, "batch_id": batch, "lines": lines(1, 1)}); r.code != 422 || !strings.Contains(r.field("batch_id"), forBatch.str("number")) {
		t.Errorf("a second PO for the batch names the first: %d %s", r.code, r.body)
	}
	if r := c.finance.b.post("/v1/purchase-orders", map[string]any{"version": 0, "vendor_id": vid, "batch_id": batch, "lines": []map[string]any{{"variant_id": beltIDs[0], "quantity": 1, "price_paise": 1}}}); r.code != 422 || r.field("lines.0") == "" {
		t.Errorf("another product's size on a batch PO is refused: %d %s", r.code, r.body)
	}
	if b := c.owner.b.get("/v1/batches/" + batch).json["purchase_order"].(map[string]any); b["id"] != forBatch.str("id") || b["number"] != forBatch.str("number") {
		t.Errorf("the batch names its PO: %v", b)
	}
	if b := c.viewer.b.get("/v1/batches/" + batch).json["purchase_order"].(map[string]any); b["id"] != "" || b["number"] != forBatch.str("number") {
		t.Errorf("a viewer sees the PO number only: %v", b)
	}

	// The vendor lists its POs, without amounts.
	if v := c.ops.b.get("/v1/vendors/" + vid); len(v.arr("purchase_orders")) != 3 {
		t.Errorf("the vendor lists its three POs: %s", v.body)
	}

	// Past its day it is late: a loud dot for operations (who joined before it, as the news shows only what came since).
	c.e.exec(`UPDATE admin.staff_users SET created_at = now() - interval '10 days' WHERE id = $1::uuid`, c.ops.id)
	c.e.exec(`UPDATE finance.purchase_orders SET expected_on = (now() AT TIME ZONE 'Asia/Kolkata')::date - 2 WHERE id = $1::uuid`, po)
	late := func() bool {
		for _, it := range c.ops.b.get("/v1/news").arr("items") {
			if m := it.(map[string]any); m["kind"] == "po_late" && m["row"] == po {
				return true
			}
		}
		return false
	}
	if !late() || c.ops.b.get("/v1/purchase-orders/" + po).json["late"] != true {
		t.Errorf("an ordered PO past its day is late, with a dot")
	}

	// The search bar finds it by number for operations; an editor never sees the kind.
	finds := func(p *person, q string) bool {
		for _, g := range p.b.get("/v1/search?q=" + q).json["groups"].([]any) {
			if m := g.(map[string]any); m["kind"] == "purchase_orders" {
				for _, h := range m["hits"].([]any) {
					if h.(map[string]any)["id"] == po {
						return true
					}
				}
			}
		}
		return false
	}
	if !finds(c.ops, ordered.str("number")) || finds(c.editor, ordered.str("number")) {
		t.Errorf("search: operations find it %v, an editor %v", finds(c.ops, ordered.str("number")), finds(c.editor, ordered.str("number")))
	}

	// Cancelling needs a reason and ends it; the dot goes.
	if r := c.finance.b.post("/v1/purchase-orders/"+po+"/cancel", map[string]any{"version": 3, "reason": " "}); r.code != 422 || r.field("reason") == "" {
		t.Errorf("cancel with no reason: %d %s", r.code, r.body)
	}
	mustCode(t, "operations cancel none", c.ops.b.post("/v1/purchase-orders/"+po+"/cancel", map[string]any{"version": 3, "reason": "no"}), 403, "")
	gone := c.finance.b.post("/v1/purchase-orders/"+po+"/cancel", map[string]any{"version": 3, "reason": "The maker stopped answering"})
	mustCode(t, "cancel it", gone, 200, "")
	if gone.json["state"] != "cancelled" || gone.json["end_reason"] != "The maker stopped answering" || late() {
		t.Errorf("cancelled with its reason, no longer late: %s", gone.body)
	}
	mustCode(t, "cancel again", c.finance.b.post("/v1/purchase-orders/"+po+"/cancel", map[string]any{"version": 4, "reason": "again"}), 409, "ENDED")

	if n := c.sqlCount(`SELECT count(*) FROM admin.audit_log WHERE entity = 'purchase_order' AND entity_id = $1`, po); n != 4 {
		t.Errorf("added, changed, ordered and cancelled are in the audit log: %d rows", n)
	}
}

// Phase 12b1: receiving. Operations bring an ordered PO's pieces into stock, part by part: stock grows, a retried save
// adds nothing twice, more than ordered asks first, and once every piece is in the PO is received. Finance and an editor
// bring nothing in; a PO with pieces in is closed short, not cancelled. A batch's PO goes to the maker with the batch's
// Go ahead and is received by its Arrived.
func TestPurchaseReceivingHTTP(t *testing.T) {
	c := newCatEnv(t)
	hat := c.newProduct("rcv hat", c.skuPrefix("RCV"))
	c.generate(hat, []string{"M", "L"}, nil)
	ids, _ := c.variantIDs(hat)
	vendor := c.finance.b.post("/v1/vendors", map[string]any{"name": c.name("Receiving Tannery")})
	mustCode(t, "vendor", vendor, 201, "")
	vid := vendor.str("id")
	t.Cleanup(func() {
		bg := context.Background()
		for _, q := range []string{
			`DELETE FROM finance.purchase_order_receipts WHERE po_id IN (SELECT p.id FROM finance.purchase_orders p JOIN finance.vendors v ON v.id = p.vendor_id WHERE v.name LIKE $1)`,
			`UPDATE finance.purchase_orders SET state = 'draft', end_reason = NULL, ended_at = NULL WHERE vendor_id IN (SELECT id FROM finance.vendors WHERE name LIKE $1)`,
			`DELETE FROM finance.purchase_order_lines WHERE po_id IN (SELECT p.id FROM finance.purchase_orders p JOIN finance.vendors v ON v.id = p.vendor_id WHERE v.name LIKE $1)`,
			`DELETE FROM finance.purchase_orders WHERE vendor_id IN (SELECT id FROM finance.vendors WHERE name LIKE $1)`,
			`DELETE FROM finance.vendors WHERE name LIKE $1`,
		} {
			if _, err := c.e.mig.Exec(bg, q, c.e.prefix+"%"); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	})
	ordered := func(lines []map[string]any, batch string) *resp {
		t.Helper()
		made := c.finance.b.post("/v1/purchase-orders", map[string]any{"version": 0, "vendor_id": vid, "batch_id": batch, "expected_on": c.day(10), "lines": lines})
		mustCode(t, "make", made, 201, "")
		if batch != "" {
			return made
		}
		o := c.finance.b.post("/v1/purchase-orders/"+made.str("id")+"/order", map[string]any{"version": 1})
		mustCode(t, "order", o, 200, "")
		return o
	}
	stock := func(v string) int {
		return c.sqlCount(`SELECT stock_on_hand FROM catalog.variants WHERE id = $1::uuid`, v)
	}
	po := ordered([]map[string]any{{"variant_id": ids[0], "quantity": 10, "price_paise": 40000}, {"variant_id": ids[1], "quantity": 5, "price_paise": 40000}}, "")
	id := po.str("id")
	receive := func(p *person, key string, over bool, lines ...map[string]any) *resp {
		return p.b.post("/v1/purchase-orders/"+id+"/receive", map[string]any{"key": key, "lines": lines, "over": over})
	}
	m := func(v string, n int) map[string]any { return map[string]any{"variant_id": v, "quantity": n} }
	k1, k2, k3, k4 := randUUID(), randUUID(), randUUID(), randUUID()

	mustCode(t, "finance brings nothing in", receive(c.finance, k1, false, m(ids[0], 4)), 403, "FORBIDDEN")
	mustCode(t, "an editor brings nothing in", receive(c.editor, k1, false, m(ids[0], 4)), 403, "")
	before := stock(ids[0])
	part := receive(c.ops, k1, false, m(ids[0], 4))
	mustCode(t, "operations bring 4 in", part, 200, "")
	if stock(ids[0]) != before+4 || part.json["state"] != "ordered" || part.json["received"] != 4.0 {
		t.Fatalf("4 in, still ordered: stock %d (was %d) %s", stock(ids[0]), before, part.body)
	}
	if n := c.sqlCount(`SELECT count(*) FROM catalog.stock_movements WHERE variant_id = $1::uuid AND note = $2`, ids[0], "Received on "+po.str("number")); n != 1 {
		t.Errorf("the movement names the PO: %d", n)
	}
	mustCode(t, "the same save again", receive(c.ops, k1, false, m(ids[0], 4)), 200, "")
	mustCode(t, "the same save with another count", receive(c.ops, k1, false, m(ids[0], 5)), 409, "COUNT_CHANGED")
	if stock(ids[0]) != before+4 {
		t.Errorf("a retried save adds nothing twice: stock %d", stock(ids[0]))
	}
	mustCode(t, "more than ordered asks first", receive(c.ops, k2, false, m(ids[1], 6)), 422, "OVER_ORDERED")
	mustCode(t, "taken in anyway", receive(c.ops, k2, true, m(ids[1], 6)), 200, "")
	mustCode(t, "a PO with pieces in is not cancelled", c.finance.b.post("/v1/purchase-orders/"+id+"/cancel", map[string]any{"version": int(c.finance.b.get("/v1/purchase-orders/" + id).num("version")), "reason": "no"}), 409, "RECEIVED")
	last := receive(c.ops, k3, false, m(ids[0], 6))
	mustCode(t, "the rest in", last, 200, "")
	if last.json["state"] != "received" {
		t.Errorf("every piece in, received: %s", last.body)
	}
	mustCode(t, "a received PO takes nothing more", receive(c.ops, k4, false, m(ids[0], 1)), 409, "NOT_ORDERED")

	// Closed short: the rest is not coming.
	short := ordered([]map[string]any{{"variant_id": ids[1], "quantity": 8, "price_paise": 40000}}, "")
	sid := short.str("id")
	// A count's key already used on another order never records pieces that did not come in.
	mustCode(t, "a key used on another order", c.ops.b.post("/v1/purchase-orders/"+sid+"/receive", map[string]any{"key": k2, "lines": []any{m(ids[1], 6)}}), 409, "KEY_USED")
	mustCode(t, "2 of 8 in", c.ops.b.post("/v1/purchase-orders/"+sid+"/receive", map[string]any{"key": randUUID(), "lines": []any{m(ids[1], 2)}}), 200, "")
	ver := int(c.finance.b.get("/v1/purchase-orders/" + sid).num("version"))
	mustCode(t, "operations close none", c.ops.b.post("/v1/purchase-orders/"+sid+"/close-short", map[string]any{"version": ver, "reason": "x"}), 403, "")
	closed := c.finance.b.post("/v1/purchase-orders/"+sid+"/close-short", map[string]any{"version": ver, "reason": "The maker ran out of leather"})
	mustCode(t, "closed short", closed, 200, "")
	if closed.json["state"] != "closed_short" || closed.json["received"] != 2.0 {
		t.Errorf("closed short with 2 in: %s", closed.body)
	}

	// A batch's PO goes with Go ahead and comes in with Arrived.
	batch := c.planBatch(t, hat, 20).str("id")
	bpo := ordered([]map[string]any{{"variant_id": ids[0], "quantity": 6, "price_paise": 40000}, {"variant_id": ids[1], "quantity": 6, "price_paise": 40000}}, batch)
	bid := bpo.str("id")
	mustCode(t, "a batch PO is not received by hand", c.ops.b.post("/v1/purchase-orders/"+bid+"/receive", map[string]any{"key": randUUID(), "lines": []any{m(ids[0], 1)}}), 409, "BATCH_PO")
	c.e.exec(`UPDATE catalog.batches SET state = 'closed', opened_at = now(), closed_at = now() WHERE id = $1::uuid`, batch)
	// Go ahead checks the order as Order does: a switched off vendor stops it.
	c.e.exec(`UPDATE finance.vendors SET active = false WHERE id = $1::uuid`, vid)
	mustCode(t, "go ahead with the order's vendor off", c.batchDo(t, batch, "go-ahead", map[string]any{"maker_name": c.name("Receiving Tannery")}), 409, "PO_NOT_READY")
	c.e.exec(`UPDATE finance.vendors SET active = true WHERE id = $1::uuid`, vid)
	mustCode(t, "go ahead", c.batchDo(t, batch, "go-ahead", map[string]any{"maker_name": c.name("Receiving Tannery")}), 200, "")
	mustCode(t, "a batch's order is not closed short", c.finance.b.post("/v1/purchase-orders/"+bid+"/close-short",
		map[string]any{"version": int(c.finance.b.get("/v1/purchase-orders/" + bid).num("version")), "reason": "no"}), 409, "BATCH_PO")
	if p := c.finance.b.get("/v1/purchase-orders/" + bid); p.json["state"] != "ordered" {
		t.Fatalf("the batch's PO went to the maker with it: %s", p.body)
	}
	c.e.stepUp(c.owner, c.owner.b)
	mustCode(t, "arrived", c.batchDo(t, batch, "arrive", map[string]any{"sizes": []map[string]any{{"variant_id": ids[0], "good": 6}, {"variant_id": ids[1], "good": 5}}}), 200, "")
	if p := c.finance.b.get("/v1/purchase-orders/" + bid); p.json["state"] != "received" || p.json["received"] != 11.0 {
		t.Errorf("the batch's arrival received its PO, 11 good: %s", p.body)
	}
	if n := c.sqlCount(`SELECT count(*) FROM admin.audit_log WHERE entity = 'purchase_order' AND entity_id = $1 AND action IN ('purchase_order.ordered', 'purchase_order.received')`, bid); n != 2 {
		t.Errorf("the batch's order has its own ordered and received rows in the audit log: %d", n)
	}
}
