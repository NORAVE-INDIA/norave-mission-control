package app_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
)

// The tool list is announced once per change in each environment: local runs and staging share the development
// database, so a local reload must not use up staging's announcement.
func TestMCPAnnouncePerEnvironment(t *testing.T) {
	e := newEnv(t)
	q, ctx := dbq.New(e.pool), context.Background()
	envs := []string{"test-" + e.run + "-local", "test-" + e.run + "-staging"}
	t.Cleanup(func() {
		_, _ = e.mig.Exec(context.Background(), `DELETE FROM admin.mcp_announced WHERE env = ANY($1)`, envs)
	})
	announce := func(env, fp string) int64 {
		n, err := q.AnnounceMCPTools(ctx, dbq.AnnounceMCPToolsParams{Env: env, Fingerprint: fp, Now: time.Now()})
		if err != nil {
			t.Fatalf("announce in %s: %v", env, err)
		}
		return n
	}
	if announce(envs[0], "a") != 1 || announce(envs[1], "a") != 1 {
		t.Fatal("each environment announces a new list once")
	}
	if announce(envs[1], "a") != 0 {
		t.Fatal("the same list is not announced twice in one environment")
	}
	if announce(envs[0], "b") != 1 || announce(envs[1], "b") != 1 {
		t.Fatal("a changed list is announced again in each environment")
	}
}

// Phase 18, F2a: an editor's app makes a product, drafts its SEO and sizes, and never sees a price tool; asking how to
// change a price gets the steps. The owner's app previews a price (nothing changes), sets it with the key, and the
// shared verbs delete and bring back the product only after a yes.
func TestMCPCatalogHTTP(t *testing.T) {
	e := newEnv(t)
	editor, owner := e.join("editor"), e.join("owner")
	ea := newMCPApp(e)
	ea.connect(editor, true)

	made, isErr := ea.call(ea.access, "create_product", map[string]any{"name": e.prefix + "MCP belt", "sku_prefix": "TEST-" + strings.ToUpper(e.run) + "-MCP"})
	if isErr {
		t.Fatalf("create_product: %s", made)
	}
	var p struct {
		ID      string `json:"id"`
		Version int    `json:"version"`
	}
	if err := json.Unmarshal([]byte(made), &p); err != nil || p.ID == "" {
		t.Fatalf("the new product: %s", made)
	}

	seo := "A full grain leather belt, cut and finished by hand."
	if out, _ := ea.call(ea.access, "check_words", map[string]any{"text": seo, "kind": "seo_description"}); !strings.Contains(out, `"fine":true`) {
		t.Fatalf("check_words on the SEO: %s", out)
	}
	saved, isErr := ea.call(ea.access, "update_product", map[string]any{"id": p.ID, "version": p.Version, "changes": map[string]any{"seo_description": seo}})
	if isErr || !strings.Contains(saved, seo) {
		t.Fatalf("update_product: %s", saved)
	}
	if stale, isErr := ea.call(ea.access, "update_product", map[string]any{"id": p.ID, "version": p.Version, "changes": map[string]any{"fit_note": "Runs true."}}); !isErr {
		t.Fatalf("a change on an old read is refused: %s", stale)
	}
	if out, isErr := ea.call(ea.access, "update_sizes", map[string]any{"id": p.ID, "action": "make", "sizes": []any{"32", "34"}}); isErr {
		t.Fatalf("update_sizes: %s", out)
	}
	got, _ := ea.call(ea.access, "get_product", map[string]any{"id": p.ID, "include": []any{"prices", "changes"}})
	var full struct {
		Product struct {
			Variants []struct {
				ID string `json:"id"`
			} `json:"variants"`
		} `json:"product"`
		Prices map[string]json.RawMessage `json:"prices"`
	}
	if err := json.Unmarshal([]byte(got), &full); err != nil || len(full.Product.Variants) != 2 || len(full.Prices) != 2 {
		t.Fatalf("get_product with prices: %s", got)
	}
	vids := []string{full.Product.Variants[0].ID, full.Product.Variants[1].ID}

	// An editor never sees a price tool, and how_to gives the steps with who can.
	list := ea.rpc(ea.access, "tools/list", "", nil)
	for _, name := range []string{"schedule_price", "end_price", "save_discount", "set_discount_active"} {
		if strings.Contains(string(list.body), `"name":"`+name+`"`) {
			t.Errorf("an editor's app sees %s", name)
		}
	}
	how, _ := ea.call(ea.access, "how_to_in_mission_control", map[string]any{"task": "change the belt's price"})
	if !strings.Contains(how, "Schedule a price") || !strings.Contains(how, "cannot") || !strings.Contains(how, "Owners and admins") {
		t.Fatalf("how_to for a price, as an editor: %s", how)
	}

	// The owner's app: a price preview changes nothing; the key sets it once.
	oa := newMCPApp(e)
	oa.connect(owner, true)
	args := map[string]any{"product_id": p.ID, "size_ids": []any{vids[0], vids[1]}, "kind": "regular", "price_rupees": 1499, "mrp_rupees": 1999}
	prices := `SELECT count(*) FROM catalog.variant_prices WHERE variant_id = ANY($1::uuid[])`
	before := e.queryInt(prices, vids)
	prev, _ := oa.call(oa.access, "schedule_price", args)
	if !strings.Contains(prev, "₹1,499") || !strings.Contains(prev, "32 and 34") || !strings.Contains(prev, "confirm_key") {
		t.Fatalf("price preview: %s", prev)
	}
	if e.queryInt(prices, vids) != before {
		t.Fatal("a price preview changes nothing")
	}
	args["confirm_key"] = between(prev, `"confirm_key":"`, `"`)
	if out, isErr := oa.call(oa.access, "schedule_price", args); isErr {
		t.Fatalf("schedule_price with the key: %s", out)
	}
	if e.queryInt(prices, vids) != before+2 {
		t.Fatal("the price is set for both sizes")
	}

	// The shared verbs: delete asks first, then the product is in the bin; restore_deleted brings it back.
	del := map[string]any{"kind": "product", "id": p.ID}
	dprev, _ := oa.call(oa.access, "delete", del)
	if !strings.Contains(dprev, "MCP belt") || !strings.Contains(dprev, "bin") {
		t.Fatalf("delete preview: %s", dprev)
	}
	del["confirm_key"] = between(dprev, `"confirm_key":"`, `"`)
	if out, isErr := oa.call(oa.access, "delete", del); isErr {
		t.Fatalf("delete: %s", out)
	}
	if e.queryInt(`SELECT count(*) FROM catalog.products WHERE id = $1 AND deleted_at IS NOT NULL`, p.ID) != 1 {
		t.Fatal("the product is in the bin")
	}
	back := map[string]any{"kind": "product", "id": p.ID}
	bprev, isErr := oa.call(oa.access, "restore_deleted", back)
	if isErr {
		t.Fatalf("restore_deleted preview: %s", bprev)
	}
	back["confirm_key"] = between(bprev, `"confirm_key":"`, `"`)
	if out, isErr := oa.call(oa.access, "restore_deleted", back); isErr {
		t.Fatalf("restore_deleted: %s", out)
	}
	if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE via = 'Claude Test' AND entity_id = $1`, p.ID); n < 4 {
		t.Fatalf("every change is audited through the app: %d", n)
	}

	// A discount code and a size chart, each made only after a yes; the chart is then deleted the same way.
	code := "MCP" + strings.ToUpper(e.run)
	t.Cleanup(func() {
		_, _ = e.mig.Exec(context.Background(), `DELETE FROM catalog.discount_codes WHERE code = $1`, code)
		_, _ = e.mig.Exec(context.Background(), `DELETE FROM catalog.size_charts WHERE name = $1`, e.prefix+"MCP belts")
	})
	disc := map[string]any{"discount": map[string]any{"code": code, "kind": "percent", "value": 10, "applies_to": "all", "max_per_person": 1}}
	cprev, _ := oa.call(oa.access, "save_discount", disc)
	if !strings.Contains(cprev, code+", 10% off every product") {
		t.Fatalf("discount preview: %s", cprev)
	}
	disc["confirm_key"] = between(cprev, `"confirm_key":"`, `"`)
	if out, isErr := oa.call(oa.access, "save_discount", disc); isErr || e.queryInt(`SELECT count(*) FROM catalog.discount_codes WHERE code = $1`, code) != 1 {
		t.Fatalf("save_discount: %s", out)
	}
	chart := map[string]any{"chart": map[string]any{"name": e.prefix + "MCP belts", "kind": "belts", "columns": []any{"Size", "Waist"}, "rows": []any{[]any{"32", "81 cm"}}, "version": 0}}
	sprev, _ := oa.call(oa.access, "save_size_chart", chart)
	chart["confirm_key"] = between(sprev, `"confirm_key":"`, `"`)
	saved, isErr = oa.call(oa.access, "save_size_chart", chart)
	var c struct {
		ID string `json:"id"`
	}
	if isErr || json.Unmarshal([]byte(saved), &c) != nil || c.ID == "" {
		t.Fatalf("save_size_chart: %s", saved)
	}
	gone := map[string]any{"kind": "size_chart", "id": c.ID}
	gprev, _ := oa.call(oa.access, "delete", gone)
	if !strings.Contains(gprev, "MCP belts") {
		t.Fatalf("a size chart's delete preview names it from its list: %s", gprev)
	}
	gone["confirm_key"] = between(gprev, `"confirm_key":"`, `"`)
	if out, isErr := oa.call(oa.access, "delete", gone); isErr {
		t.Fatalf("delete size chart: %s", out)
	}
}
