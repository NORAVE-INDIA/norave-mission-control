package app_test

import (
	"context"
	"crypto/rand"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/catalog"
)

func (e *env) queryStr(sql string, args ...any) string {
	e.t.Helper()
	var s string
	if err := e.mig.QueryRow(context.Background(), sql, args...).Scan(&s); err != nil {
		e.t.Fatalf("query failed: %v\n%s", err, sql)
	}
	return s
}

// newKey is a fresh Idempotency-Key.
// imageSeed gives every picture of the publish tests its own seed, so no two share the same bytes.
var imageSeed atomic.Int32

func newKey() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// readyFields are the product fields a product needs before it can be published.
func readyFields(version int, description string) map[string]any {
	return map[string]any{
		"version": version, "description": description, "seo_description": "A felt hat for the ranch", "hsn_code": "6505",
		"gst_rate_percent": 12, "maker_kind": "manufacturer", "maker_name": "Test Maker", "maker_address": "1 Test Road, Ludhiana",
		"net_quantity_count": 1, "net_quantity_unit": "unit", "made_month": "2026-03", "made_kind": "manufacture",
		"care_phone": "+91 9876543210",
	}
}

// readyProduct makes a product that can be published: details, two sizes with a price, one picture.
func (c *catEnv) readyProduct(tail string) (id string, variants []string) {
	c.e.t.Helper()
	id = c.newProduct(tail+" hat", c.skuPrefix(strings.ToUpper(tail)))
	c.generate(id, []string{"M", "L"}, nil)
	variants, _ = c.variantIDs(id)
	c.setPrice(id, variants, 149900, 179900)
	r := c.owner.b.patch("/v1/products/"+id, readyFields(int(c.product(id).num("version")), "A felt hat, first description."))
	mustCode(c.e.t, "fill product", r, 200, "")
	img := c.image(500+int(imageSeed.Add(1)), "A felt hat "+tail)
	mustCode(c.e.t, "add picture", c.owner.b.put("/v1/products/"+id+"/images", map[string]any{"asset_ids": []string{img}}), 200, "")
	return id, variants
}

// publishAs publishes with the current version of the product.
func (c *catEnv) publishAs(b *browser, id, note string) *resp {
	c.e.t.Helper()
	v := int(c.product(id).num("version"))
	return b.call("POST", "/v1/products/"+id+"/publish", map[string]any{"version": v, "note": note}, idem(newKey()))
}

// inView counts the rows of a public view for a product.
func (c *catEnv) inView(view, column, id string) int {
	return c.e.queryInt(fmt.Sprintf(`SELECT count(*) FROM catalog_public.%s WHERE %s = $1::uuid`, view, column), id)
}

// outboxRows counts the outbox rows about an entity, by status ("" for any).
func (c *catEnv) outboxRows(entityID, status string) int {
	if status == "" {
		return c.e.queryInt(`SELECT count(*) FROM ops.outbox WHERE entity_id = $1::text`, entityID)
	}
	return c.e.queryInt(`SELECT count(*) FROM ops.outbox WHERE entity_id = $1::text AND status = $2::text`, entityID, status)
}

// catalogServiceAt is the catalog service for the tick jobs, with the clock moved ahead. It has its own clock,
// so the people signed in to the router keep their sessions.
func (c *catEnv) catalogServiceAt(ahead time.Duration) *catalog.Service {
	return catalog.NewService(c.e.pool, "https://media.test", func() time.Time { return c.e.clk.Now().Add(ahead) }).WithOutbox(c.e.disp)
}

func (c *catEnv) eventsOf(id string) []string {
	var out []string
	for _, call := range c.e.fake.told(id) {
		out = append(out, call.Event)
	}
	return out
}

func hasItem(r *resp, code string) bool {
	items, _ := r.json["error"].(map[string]any)["fields"].(map[string]any)["items"].([]any)
	for _, it := range items {
		if m, ok := it.(map[string]any); ok && m["code"] == code {
			return true
		}
	}
	return false
}

func itemMessage(r *resp, code string) string {
	items, _ := r.json["error"].(map[string]any)["fields"].(map[string]any)["items"].([]any)
	for _, it := range items {
		if m, ok := it.(map[string]any); ok && m["code"] == code {
			s, _ := m["message"].(string)
			return s
		}
	}
	return ""
}

func eventually(t *testing.T, what string, fn func() bool) {
	t.Helper()
	for i := 0; i < 20; i++ {
		if fn() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}
