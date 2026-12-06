package app_test

import (
	"context"
	"strings"
	"testing"
)

// Phase 12d: BIS licences on a vendor. Finance adds one with a photo (checked and kept privately), the number is kept
// once, the days must make sense; operations read licences and open the file but change nothing; an editor sees no
// vendor. A licence in its last 30 days is ending on the vendor, its purchase order and the Blinking Dot. Ordering
// footwear from a maker with none in force asks first, and goes with bis_ok; removing a licence keeps it in the record.
func TestVendorLicencesHTTP(t *testing.T) {
	c := newCatEnv(t)
	boot := c.newProduct("bis boot", c.skuPrefix("BIS"))
	c.generate(boot, []string{"UK 8"}, nil)
	ids, _ := c.variantIDs(boot)
	made := c.finance.b.post("/v1/vendors", map[string]any{"name": c.name("Bis Bootmaker")})
	mustCode(t, "vendor", made, 201, "")
	vid := made.str("id")
	bare := c.finance.b.post("/v1/vendors", map[string]any{"name": c.name("Bis Unlicensed")})
	mustCode(t, "vendor without a licence", bare, 201, "")
	t.Cleanup(func() {
		bg := context.Background()
		for _, q := range []string{
			`UPDATE finance.purchase_orders SET state = 'draft' WHERE vendor_id IN (SELECT id FROM finance.vendors WHERE name LIKE $1)`,
			`DELETE FROM finance.purchase_order_lines WHERE po_id IN (SELECT p.id FROM finance.purchase_orders p JOIN finance.vendors v ON v.id = p.vendor_id WHERE v.name LIKE $1)`,
			`DELETE FROM finance.purchase_orders WHERE vendor_id IN (SELECT id FROM finance.vendors WHERE name LIKE $1)`,
			`DELETE FROM finance.vendor_licences WHERE vendor_id IN (SELECT id FROM finance.vendors WHERE name LIKE $1)`,
			`DELETE FROM finance.vendors WHERE name LIKE $1`,
		} {
			if _, err := c.e.mig.Exec(bg, q, c.e.prefix+"%"); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	})
	day := func(n int) string { return c.day(n) }

	// Who may do what.
	if v := c.ops.b.get("/v1/vendors/" + vid); v.code != 200 || len(v.arr("licences")) != 0 || v.json["can_change_licences"] != false {
		t.Errorf("operations read licences and change none: %d %s", v.code, v.body)
	}
	body := map[string]any{"version": 0, "number": " cm/l 1234567 ", "standard": "IS 17043", "covers": "Leather boots", "valid_from": day(-300), "valid_until": day(10)}
	mustCode(t, "operations add none", c.ops.b.post("/v1/vendors/"+vid+"/licences", body), 403, "")
	mustCode(t, "an editor sees no vendor", c.editor.b.get("/v1/vendors/"+vid), 403, "")

	// A licence with a photo of it.
	photo := pngBytes(t, 3, 60, 40)
	ticket := c.finance.b.post("/v1/vendors/licence-files", map[string]any{"content_type": "image/png", "size_bytes": len(photo)})
	mustCode(t, "announce the file", ticket, 201, "")
	res := c.e.send(ticket, photo)
	_ = res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("send the file: %d", res.StatusCode)
	}
	with := map[string]any{}
	for k, v := range body {
		with[k] = v
	}
	with["file_token"], with["file_name"] = ticket.str("id"), "../licence scan.png"
	saved := c.finance.b.post("/v1/vendors/"+vid+"/licences", with)
	mustCode(t, "add a licence", saved, 201, "")
	lic := saved.arr("licences")[0].(map[string]any)
	if lic["number"] != "CM/L 1234567" || lic["state"] != "ending" || lic["file_kind"] != "photo" || lic["file_name"] != "licence scan.png" {
		t.Errorf("the licence: %v", lic)
	}
	if b := saved.json["bis"].(map[string]any); b["state"] != "ending" || b["until"] != day(10) {
		t.Errorf("the vendor's BIS line: %v", b)
	}
	lid := lic["id"].(string)

	// Operations open the file; it is a JPEG now, read only through Mission Control.
	f := c.ops.b.get("/v1/vendors/" + vid + "/licences/" + lid + "/file")
	if f.code != 200 || !strings.HasPrefix(f.header.Get("Content-Type"), "image/jpeg") || f.header.Get("Cache-Control") != "private, no-store" {
		t.Errorf("open the licence file: %d %v", f.code, f.header)
	}

	// The number once; the days in order.
	if r := c.finance.b.post("/v1/vendors/"+bare.str("id")+"/licences", body); r.code != 422 || !strings.Contains(r.field("number"), "Bis Bootmaker") {
		t.Errorf("a number already kept: %d %s", r.code, r.body)
	}
	back := map[string]any{"version": 0, "number": "CM/L 7654321", "standard": "IS 17043", "valid_from": day(5), "valid_until": day(1)}
	if r := c.finance.b.post("/v1/vendors/"+vid+"/licences", back); r.code != 422 || r.field("valid_until") == "" {
		t.Errorf("the last day before the first: %d %s", r.code, r.body)
	}

	// The Blinking Dot for the people who change vendors (who joined before it began).
	c.e.exec(`UPDATE admin.staff_users SET created_at = now() - interval '60 days' WHERE id = ANY($1::uuid[])`, []string{c.finance.id, c.ops.id})
	dot := func(p *person) bool {
		for _, it := range p.b.get("/v1/news").arr("items") {
			if m := it.(map[string]any); m["kind"] == "bis_expiry" && m["row"] == vid {
				return true
			}
		}
		return false
	}
	if !dot(c.finance) {
		t.Errorf("finance sees the ending licence as news")
	}
	if dot(c.ops) {
		t.Errorf("operations get no licence news")
	}

	// Footwear (no HSN) from a maker with no licence asks first; from the licensed maker it goes straight.
	po := func(vendor string) string {
		r := c.finance.b.post("/v1/purchase-orders", map[string]any{"version": 0, "vendor_id": vendor, "expected_on": day(20),
			"lines": []map[string]any{{"variant_id": ids[0], "quantity": 2, "price_paise": 90000}}})
		mustCode(t, "make a PO", r, 201, "")
		return r.str("id")
	}
	unlicensed := po(bare.str("id"))
	if r := c.finance.b.post("/v1/purchase-orders/"+unlicensed+"/order", map[string]any{"version": 1}); r.code != 409 || r.str("error", "code") != "BIS_ASK" {
		t.Errorf("footwear from a maker with no licence asks first: %d %s", r.code, r.body)
	}
	mustCode(t, "ordered after asking", c.finance.b.post("/v1/purchase-orders/"+unlicensed+"/order", map[string]any{"version": 1, "bis_ok": true}), 200, "")
	if n := c.e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE entity_id = $1 AND action = 'purchase_order.ordered' AND after->>'without_bis' = 'true'`, unlicensed); n != 1 {
		t.Errorf("the order's audit row says it went without a licence: %d", n)
	}
	licensed := po(vid)
	ordered := c.finance.b.post("/v1/purchase-orders/"+licensed+"/order", map[string]any{"version": 1})
	mustCode(t, "a licensed maker orders straight", ordered, 200, "")
	if b := ordered.json["bis"].(map[string]any); b["state"] != "ending" {
		t.Errorf("the PO shows its maker's licence ending: %v", b)
	}

	// A batch's Go ahead asks the same, after its other checks, and changes nothing until the person says yes.
	batch := c.planBatch(t, boot, 10).str("id")
	mustCode(t, "a batch's order", c.finance.b.post("/v1/purchase-orders", map[string]any{"version": 0, "vendor_id": bare.str("id"), "batch_id": batch,
		"lines": []map[string]any{{"variant_id": ids[0], "quantity": 4, "price_paise": 90000}}}), 201, "")
	c.e.exec(`UPDATE catalog.batches SET state = 'closed', opened_at = now(), closed_at = now() WHERE id = $1::uuid`, batch)
	if r := c.batchDo(t, batch, "go-ahead", map[string]any{"maker_name": c.name("Bis Unlicensed")}); r.code != 409 || r.str("error", "code") != "BIS_ASK" {
		t.Errorf("Go ahead on footwear from a maker with no licence asks first: %d %s", r.code, r.body)
	}
	if st := c.owner.b.get("/v1/batches/" + batch).json["state"]; st != "closed" {
		t.Errorf("the batch is unchanged until the yes: %v", st)
	}
	mustCode(t, "Go ahead anyway", c.batchDo(t, batch, "go-ahead", map[string]any{"maker_name": c.name("Bis Unlicensed"), "bis_ok": true}), 200, "")
	if n := c.e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'batch.went_ahead' AND entity_id = $1 AND after->>'without_bis' = 'true'`, batch); n != 1 {
		t.Errorf("the batch's audit row says it went with no licence: %d", n)
	}

	// Removing it keeps it in the record; the vendor then has none.
	mustCode(t, "an old version", c.finance.b.post("/v1/vendors/"+vid+"/licences/"+lid+"/remove", map[string]any{"version": 0}), 409, "STALE_VERSION")
	gone := c.finance.b.post("/v1/vendors/"+vid+"/licences/"+lid+"/remove", map[string]any{"version": 1})
	mustCode(t, "remove", gone, 200, "")
	if len(gone.arr("licences")) != 0 || gone.json["bis"].(map[string]any)["state"] != "none" {
		t.Errorf("after removing: %s", gone.body)
	}
	if n := c.e.queryInt(`SELECT count(*) FROM finance.vendor_licences WHERE id = $1::uuid AND removed_at IS NOT NULL`, lid); n != 1 {
		t.Errorf("a removed licence stays in the record")
	}
	if _, err := c.e.pool.Exec(context.Background(), `DELETE FROM finance.vendor_licences WHERE id = $1::uuid`, lid); err == nil {
		t.Errorf("Mission Control's role deleted a licence")
	}
}
