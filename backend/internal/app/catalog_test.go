package app_test

import (
	"strings"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// TestCatalogHTTP runs the catalog editing endpoints through the real router and database, as every role.
// One person of each role joins once, and the subtests share them. Everything it makes starts with the run
// prefix and is removed at the end.
func TestCatalogHTTP(t *testing.T) {
	c := newCatEnv(t)
	t.Run("permissions", func(t *testing.T) { c.testPermissions(t) })
	t.Run("sub_brands", func(t *testing.T) { c.testSubBrands(t) })
	t.Run("product_basics", func(t *testing.T) { c.testProductBasics(t) })
	t.Run("slug_history", func(t *testing.T) { c.testSlugHistory(t) })
	t.Run("images", func(t *testing.T) { c.testImages(t) })
	t.Run("lookbook", func(t *testing.T) { c.testLookbook(t) })
	t.Run("looks", func(t *testing.T) { c.testLooks(t) })
	t.Run("scene looks", func(t *testing.T) { c.testSceneLooks(t) })
	t.Run("variants", func(t *testing.T) { c.testVariants(t) })
	t.Run("prices", func(t *testing.T) { c.testPrices(t) })
	t.Run("price_writes_in_parallel", func(t *testing.T) { c.testParallelPrices(t) })
	t.Run("stock", func(t *testing.T) { c.testStock(t) })
	t.Run("not_a_draft", func(t *testing.T) { c.testNotDraft(t) })
	t.Run("delete_restore_and_skus", func(t *testing.T) { c.testDeleteRestore(t) })
	t.Run("duplicate", func(t *testing.T) { c.testDuplicate(t) })
	t.Run("pairs", func(t *testing.T) { c.testPairs(t) })
	t.Run("list_filters", func(t *testing.T) { c.testList(t) })
	t.Run("collections", func(t *testing.T) { c.testCollections(t) })
	t.Run("no_category_news", func(t *testing.T) { c.testNoCategoryNews(t) })
	t.Run("publish_flow", func(t *testing.T) { c.testPublishFlow(t) })
	t.Run("publish_guards", func(t *testing.T) { c.testPublishGuards(t) })
	t.Run("sell_state", func(t *testing.T) { c.testSellState(t) })
	t.Run("batches", func(t *testing.T) { c.testBatches(t) })
	t.Run("price_switch", func(t *testing.T) { c.testPriceSwitch(t) })
	t.Run("outbox_edges", func(t *testing.T) { c.testOutboxEdges(t) })
	t.Run("review_fixes", func(t *testing.T) { c.testReviewFixes(t) })
	t.Run("campaigns", func(t *testing.T) { c.testCampaigns(t) })
	t.Run("every_write_has_an_audit_row", func(t *testing.T) { c.checkAudit(t) })
}

// call is one request of the permission table.
type call struct {
	label, method, path string
	body                any
	allowed             []string // the roles that may make it
}

var (
	everyone = []string{auth.RoleOwner, auth.RoleAdmin, auth.RoleEditor, auth.RoleOperations, auth.RoleFinance, auth.RoleViewer}
	managers = []string{auth.RoleOwner, auth.RoleAdmin, auth.RoleEditor}
	pricers  = []string{auth.RoleOwner, auth.RoleAdmin}
	stockers = []string{auth.RoleOwner, auth.RoleAdmin, auth.RoleOperations}
)

func (c *catEnv) testPermissions(t *testing.T) {
	product := c.newProduct("perm hat", c.skuPrefix("PERM"))
	c.generate(product, []string{"M"}, nil)
	ids, _ := c.variantIDs(product)
	v := ids[0]
	coll := c.owner.b.post("/v1/collections", map[string]string{"name": c.name("perm collection")})
	mustCode(t, "create collection", c.wrote("create collection", "collection.created", coll), 201, "")
	cid := coll.str("id")
	sb := c.owner.b.post("/v1/sub-brands", map[string]string{"name": c.name("perm")})
	mustCode(t, "create sub brand", c.wrote("create sub brand", "subbrand.created", sb), 201, "")
	zero := "00000000-0000-7000-8000-000000000000"

	// Allowed roles get an answer that is not 403, using bodies that are refused as invalid or stale, so nothing changes.
	table := []call{
		{"list products", "GET", "/v1/products", nil, everyone},
		{"read product", "GET", "/v1/products/" + product, nil, everyone},
		{"list sub brands", "GET", "/v1/sub-brands", nil, everyone},
		{"list collections", "GET", "/v1/collections", nil, everyone},
		{"read collection", "GET", "/v1/collections/" + cid, nil, everyone},
		{"price history", "GET", "/v1/variants/" + v + "/prices", nil, everyone},
		{"stock log", "GET", "/v1/variants/" + v + "/stock-movements", nil, everyone},
		{"create product", "POST", "/v1/products", map[string]string{"name": ""}, managers},
		{"edit product", "PATCH", "/v1/products/" + product, map[string]any{"version": 999}, managers},
		{"product images", "PUT", "/v1/products/" + product + "/images", map[string]any{"asset_ids": []string{"x"}}, managers},
		{"delete product", "DELETE", "/v1/products/" + zero, nil, managers},
		{"restore product", "POST", "/v1/products/" + zero + "/restore", nil, managers},
		{"duplicate product", "POST", "/v1/products/" + zero + "/duplicate", nil, managers},
		{"generate variants", "POST", "/v1/products/" + product + "/variants/generate", map[string]any{"sizes": []string{""}}, managers},
		{"variant order", "PUT", "/v1/products/" + product + "/variants/order", map[string]any{"ids": []string{}}, managers},
		{"edit variant", "PATCH", "/v1/variants/" + v, map[string]any{}, managers},
		{"new sub brand", "POST", "/v1/sub-brands", map[string]string{"name": ""}, managers},
		{"rename sub brand", "PATCH", "/v1/sub-brands/" + sb.str("id"), map[string]string{"name": ""}, managers},
		{"delete sub brand", "DELETE", "/v1/sub-brands/" + zero, nil, managers},
		{"new collection", "POST", "/v1/collections", map[string]string{"name": ""}, managers},
		{"edit collection", "PATCH", "/v1/collections/" + cid, map[string]any{"version": 999}, managers},
		{"collection products", "PUT", "/v1/collections/" + cid + "/products", map[string]any{"product_ids": []string{"x"}}, managers},
		{"collection order", "PUT", "/v1/collections/order", map[string]any{"ids": []string{zero}}, managers},
		{"delete collection", "DELETE", "/v1/collections/" + zero, nil, managers},
		{"restore collection", "POST", "/v1/collections/" + zero + "/restore", nil, managers},
		{"set price", "POST", "/v1/products/" + product + "/prices", map[string]any{"variant_ids": []string{}}, pricers},
		{"end sale", "POST", "/v1/prices/" + zero + "/end", nil, pricers},
		{"cancel price", "DELETE", "/v1/prices/" + zero, nil, pricers},
		{"adjust stock", "POST", "/v1/variants/" + v + "/stock/adjust", map[string]any{"mode": "x"}, stockers},
	}
	people := map[string]*person{auth.RoleOwner: c.owner, auth.RoleAdmin: c.admin, auth.RoleEditor: c.editor,
		auth.RoleOperations: c.ops, auth.RoleFinance: c.finance, auth.RoleViewer: c.viewer}
	for _, cl := range table {
		for role, p := range people {
			r := p.b.call(cl.method, cl.path, cl.body)
			may := false
			for _, a := range cl.allowed {
				may = may || a == role
			}
			if may && (r.code == 403 || r.code == 401) {
				t.Errorf("%s as %s: refused %d %s", cl.label, role, r.code, r.body)
			}
			if !may && (r.code != 403 || r.errCode() != "FORBIDDEN") {
				t.Errorf("%s as %s: want 403 FORBIDDEN, got %d %s", cl.label, role, r.code, r.body)
			}
		}
		// A signed out visitor is sent to sign in.
		if r := c.e.newBrowser().call(cl.method, cl.path, cl.body); r.code != 401 {
			t.Errorf("%s signed out: %d %s", cl.label, r.code, r.body)
		}
	}
	// A change needs the CSRF token.
	if r := c.owner.b.call("PATCH", "/v1/products/"+product, map[string]any{"version": 1, "name": "x"}, noHeader("X-CSRF-Token")); r.code != 403 || r.errCode() != "CSRF_FAILED" {
		t.Errorf("no CSRF: %d %s", r.code, r.body)
	}
	// The session lists the new permissions per role.
	for role, want := range map[string][]string{
		auth.RoleViewer: {"catalog.view"}, auth.RoleEditor: {"catalog.view", "catalog.manage"},
		auth.RoleOperations: {"catalog.view", "stock.adjust"}, auth.RoleAdmin: {"catalog.view", "catalog.manage", "stock.adjust", "price.change"},
	} {
		r := people[role].b.get("/v1/auth/session")
		have := strings.Join(toStrings(r.arr("permissions")), ",")
		for _, p := range want {
			if !strings.Contains(have, p) {
				t.Errorf("%s session lacks %s: %s", role, p, have)
			}
		}
		if role == auth.RoleEditor && strings.Contains(have, "price.change") {
			t.Error("an editor must not see price.change")
		}
	}
}

func toStrings(a []any) []string {
	out := make([]string, 0, len(a))
	for _, v := range a {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
