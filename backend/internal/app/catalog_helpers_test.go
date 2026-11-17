package app_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/auth"
)

// catEnv is one run's catalog test setup: a person of every role who has really joined.
type catEnv struct {
	e                                          *env
	owner, admin, editor, ops, finance, viewer *person

	mu     sync.Mutex
	writes []write // every write the tests made, checked at the end for an audit row
}

type write struct {
	label, action string
	requestID     string
}

func newCatEnv(t *testing.T) *catEnv {
	t.Helper()
	e := newEnv(t)
	return &catEnv{
		e: e, owner: e.join(auth.RoleOwner), admin: e.join(auth.RoleAdmin), editor: e.join(auth.RoleEditor),
		ops: e.join(auth.RoleOperations), finance: e.join(auth.RoleFinance), viewer: e.join(auth.RoleViewer),
	}
}

// name is a product, collection or sub brand name that cleanup will find: it starts with the run prefix.
func (c *catEnv) name(s string) string { return c.e.prefix + s }

// wrote remembers a write so the final check can look for its audit row.
func (c *catEnv) wrote(label, action string, r *resp) *resp {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.writes = append(c.writes, write{label: label, action: action, requestID: r.header.Get("X-Request-ID")})
	return r
}

func (b *browser) put(path string, body any) *resp { b.e.t.Helper(); return b.call("PUT", path, body) }

func idem(key string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set("Idempotency-Key", key) }
}

func (r *resp) arr(path ...string) []any {
	var cur any = r.json
	for _, p := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[p]
	}
	a, _ := cur.([]any)
	return a
}

func (r *resp) num(path ...string) float64 {
	var cur any = r.json
	for _, p := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			return -1
		}
		cur = m[p]
	}
	n, ok := cur.(float64)
	if !ok {
		return -1
	}
	return n
}

func (r *resp) field(name string) string { return r.str("error", "fields", name) }

// mustCode fails unless the answer has the status and, for an error, the code.
func mustCode(t *testing.T, label string, r *resp, status int, code string) {
	t.Helper()
	if r.code != status || (code != "" && r.errCode() != code) {
		t.Fatalf("%s: got %d %s, want %d %s\n%s", label, r.code, r.errCode(), status, code, r.body)
	}
}

// newProduct creates a draft through the API as the owner and returns its id.
func (c *catEnv) newProduct(name, prefix string) string {
	c.e.t.Helper()
	body := map[string]any{"name": c.name(name)}
	if prefix != "" {
		body["sku_prefix"] = prefix
	}
	r := c.owner.b.post("/v1/products", body)
	mustCode(c.e.t, "create product "+name, c.wrote("create product", "product.created", r), 201, "")
	return r.str("id")
}

// skuPrefix is a SKU prefix unique to this run, like TEST-1A2B3C4D-HAT.
func (c *catEnv) skuPrefix(tail string) string {
	return "TEST-" + strings.ToUpper(c.e.run) + "-" + tail
}

// variantsOf generates variants and returns the product's variants by SKU.
func (c *catEnv) generate(product string, sizes, colours []string) *resp {
	c.e.t.Helper()
	r := c.owner.b.post("/v1/products/"+product+"/variants/generate", map[string]any{"sizes": sizes, "colours": colours})
	mustCode(c.e.t, "generate variants", c.wrote("generate variants", "variant.generated", r), 200, "")
	return r
}

// variantIDs returns the active variant ids and SKUs of a product in display order.
func (c *catEnv) variantIDs(product string) (ids, skus []string) {
	c.e.t.Helper()
	r := c.owner.b.get("/v1/products/" + product)
	for _, v := range r.arr("variants") {
		m := v.(map[string]any)
		if m["status"] == "active" {
			ids = append(ids, m["id"].(string))
			skus = append(skus, m["sku"].(string))
		}
	}
	return ids, skus
}

// product reads a product as the owner.
func (c *catEnv) product(id string) *resp {
	c.e.t.Helper()
	r := c.owner.b.get("/v1/products/" + id)
	mustCode(c.e.t, "read product", r, 200, "")
	return r
}

// setPrice sets a regular price for every variant of the product, as the owner.
func (c *catEnv) setPrice(product string, ids []string, price, mrp int) *resp {
	c.e.t.Helper()
	r := c.owner.b.post("/v1/products/"+product+"/prices", map[string]any{"variant_ids": ids, "kind": "regular", "price_paise": price, "mrp_paise": mrp})
	mustCode(c.e.t, "set price", c.wrote("set price", "price.set", r), 201, "")
	return r
}

// adjust changes stock as the owner.
func (c *catEnv) adjust(variant, mode string, qty int, reason, note string) *resp {
	c.e.t.Helper()
	return c.owner.b.post("/v1/variants/"+variant+"/stock/adjust", map[string]any{"mode": mode, "quantity": qty, "reason": reason, "note": note})
}

// sqlCount runs a count through the migrator.
func (c *catEnv) sqlCount(sql string, args ...any) int { return c.e.queryInt(sql, args...) }

// setStatus moves a product out of draft the way S5b will, through the migrator, to test NOT_DRAFT.
func (c *catEnv) setStatus(product, status string) {
	c.e.t.Helper()
	c.e.exec(`UPDATE catalog.products SET status = $2::text WHERE id = $1::uuid`, product, status)
}

// holdStock puts a live reservation on a variant, as a cart would.
func (c *catEnv) holdStock(variant string, qty int) {
	c.e.t.Helper()
	c.e.exec(`INSERT INTO catalog.stock_reservations (variant_id, order_id, session_key, quantity, expires_at)
		VALUES ($1::uuid, gen_random_uuid(), $2::text, $3::int, now() + interval '10 minutes')`, variant, c.e.prefix+"cart", qty)
}

// auditCount counts the audit rows a request wrote.
func (c *catEnv) auditCount(requestID, action string) int {
	return c.e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE request_id = $1::text AND action = $2::text`, requestID, action)
}

func (c *catEnv) checkAudit(t *testing.T) {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	seen := map[string]bool{}
	for _, w := range c.writes {
		if w.requestID == "" {
			t.Errorf("%s: no request id on the answer", w.label)
			continue
		}
		if n := c.auditCount(w.requestID, w.action); n < 1 {
			t.Errorf("%s: no %s audit row for request %s", w.label, w.action, w.requestID)
		}
		seen[w.action] = true
	}
	t.Logf("audit rows found for %d writes covering actions: %s", len(c.writes), fmt.Sprint(len(seen)))
}

func ctxBackground() context.Context { return context.Background() }
