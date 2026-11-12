package app_test

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/amazon"
)

// fakeAmazonLister is the Amazon the "Check now" path reads in tests.
type fakeAmazonLister struct {
	mu       sync.Mutex
	listings map[string]amazon.Listing
	err      error
}

func (f *fakeAmazonLister) set(l map[string]amazon.Listing, err error) {
	f.mu.Lock()
	f.listings, f.err = l, err
	f.mu.Unlock()
}

func (f *fakeAmazonLister) Listings(_ context.Context, skus []string) (map[string]amazon.Listing, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	out := map[string]amazon.Listing{}
	for _, s := range skus {
		if l, ok := f.listings[s]; ok {
			out[s] = l
		}
	}
	return out, nil
}

// upload posts a file as the multipart field "file".
func upload(b *browser, path, name, content string) *resp {
	b.e.t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, _ := w.CreateFormFile("file", name)
	_, _ = io.WriteString(part, content)
	_ = w.Close()
	return b.call("POST", path, nil, func(r *http.Request) {
		r.Body = io.NopCloser(bytes.NewReader(buf.Bytes()))
		r.ContentLength = int64(buf.Len())
		r.Header.Set("Content-Type", w.FormDataContentType())
	})
}

func p64(v int64) *int64 { return &v }
func pb(v bool) *bool    { return &v }

// sizeOf finds a size of the product view by its SKU.
func sizeOf(t *testing.T, r *resp, sku string) map[string]any {
	t.Helper()
	for _, s := range r.json["sizes"].([]any) {
		if m := s.(map[string]any); m["sku"] == sku {
			return m
		}
	}
	t.Fatalf("size %s missing: %s", sku, r.body)
	return nil
}

func lineOf(size map[string]any, key string) map[string]any {
	for _, l := range size["lines"].([]any) {
		if m := l.(map[string]any); m["key"] == key {
			return m
		}
	}
	return nil
}

// TestAmazonCheckHTTP runs the Amazon vs store check through the real router and database: a report upload,
// the product view and history, the API path against a fake Amazon, a failed read, roles and the Amazon SKU.
func TestAmazonCheckHTTP(t *testing.T) {
	c := newCatEnv(t)
	e := c.e
	id, variants := c.readyProduct("amz")
	mustCode(t, "publish", c.publishAs(c.owner.b, id, "for the Amazon check"), 200, "")
	sku0 := e.queryStr(`SELECT sku FROM catalog.variants WHERE id = $1::uuid`, variants[0])
	sku1 := e.queryStr(`SELECT sku FROM catalog.variants WHERE id = $1::uuid`, variants[1])
	var checks []string
	t.Cleanup(func() {
		for _, ch := range checks {
			e.exec(`DELETE FROM catalog.amazon_checks WHERE id = $1::uuid`, ch)
		}
	})

	// 1. An editor uploads a report: size 0 is cheaper on Amazon, size 1 is not there at all.
	report := "seller-sku\tprice\tquantity\tasin1\tstatus\tmaximum-retail-price\n" + sku0 + "\t1449.00\t3\tB0TEST0001\tActive\t1799\n"
	r := upload(c.editor.b, "/v1/amazon/checks/report", "All Listings Report.txt", report)
	mustCode(t, "upload", r, 201, "")
	checks = append(checks, r.str("id"))
	if r.str("status") != "done" || r.str("source") != "report" || r.str("file_name") != "All Listings Report.txt" {
		t.Fatalf("check: %s", r.body)
	}

	// 2. A viewer may look but not run.
	mustCode(t, "viewer upload", upload(c.viewer.b, "/v1/amazon/checks/report", "x.txt", report), 403, "")
	mustCode(t, "viewer run", c.viewer.b.post("/v1/amazon/checks/run", nil), 403, "")
	mustCode(t, "viewer summary", c.viewer.b.get("/v1/amazon/summary"), 200, "")
	mustCode(t, "bad report", upload(c.editor.b, "/v1/amazon/checks/report", "x.txt", "name\tprice\nBelt\t1\n"), 422, "BAD_REPORT")

	// 3. The product view: the price differs, the MRP matches, size 1 is missing on Amazon.
	pv := c.viewer.b.get("/v1/amazon/products/" + id)
	mustCode(t, "product view", pv, 200, "")
	s0 := sizeOf(t, pv, sku0)
	if s0["state"] != "differs" {
		t.Fatalf("size 0: %v", s0)
	}
	if l := lineOf(s0, "price"); l == nil || l["differs"] != true || l["store"] != "Rs 1,499" || l["amazon"] != "Rs 1,449" {
		t.Fatalf("price line: %v", l)
	}
	if l := lineOf(s0, "mrp"); l == nil || l["differs"] != false || l["amazon"] != "Rs 1,799" {
		t.Fatalf("mrp line: %v", l)
	}
	if s1 := sizeOf(t, pv, sku1); s1["state"] != "not_on_amazon" {
		t.Fatalf("size 1: %v", s1)
	}
	list := c.viewer.b.get("/v1/amazon/products?state=differs&size=100")
	mustCode(t, "differs list", list, 200, "")
	if !strings.Contains(string(list.body), id) {
		t.Fatalf("the product must be in the differs list: %s", list.body)
	}
	mustCode(t, "bad filter", c.viewer.b.get("/v1/amazon/products?state=nope"), 400, "VALIDATION")

	// 4. "Check now" through the API path: both sizes now match.
	same := amazon.Listing{OurPrice: p64(149900), MRP: p64(179900), Listed: pb(true)}
	l0, l1 := same, same
	l0.SKU, l1.SKU = sku0, sku1
	e.amz.set(map[string]amazon.Listing{sku0: l0, sku1: l1}, nil)
	r = c.editor.b.post("/v1/amazon/checks/run", nil)
	mustCode(t, "run", r, 201, "")
	checks = append(checks, r.str("id"))
	pv = c.viewer.b.get("/v1/amazon/products/" + id)
	if sizeOf(t, pv, sku0)["state"] != "match" || sizeOf(t, pv, sku1)["state"] != "match" {
		t.Fatalf("after the API check both sizes match: %s", pv.body)
	}
	if h := pv.json["history"].([]any); len(h) < 2 || h[0].(map[string]any)["check_id"] != checks[1] {
		t.Fatalf("history must list the newest check first: %v", h)
	}
	old := c.viewer.b.get("/v1/amazon/products/" + id + "?check=" + checks[0])
	if sizeOf(t, old, sku0)["state"] != "differs" {
		t.Fatal("an older check must show what it found then, like a commit")
	}

	// 5. A failed read is kept in the log with a plain reason.
	e.amz.set(nil, amazon.ErrRateLimited)
	r = c.editor.b.post("/v1/amazon/checks/run", nil)
	mustCode(t, "failed run", r, 502, "AMAZON_FAILED")
	failed := e.queryStr(`SELECT id::text FROM catalog.amazon_checks WHERE status = 'failed' AND created_by_name = $1 ORDER BY created_at DESC LIMIT 1`, c.editor.name)
	checks = append(checks, failed)
	if e.queryStr(`SELECT error FROM catalog.amazon_checks WHERE id = $1::uuid`, failed) != amazon.ErrRateLimited.Error() {
		t.Fatal("the failed check must keep the reason")
	}
	log := c.viewer.b.get("/v1/amazon/checks?size=10")
	mustCode(t, "check log", log, 200, "")
	if !strings.Contains(string(log.body), failed) {
		t.Fatalf("the failed check must be in the log: %s", log.body)
	}

	// 6. Amazon SKU per size: an editor sets it, a viewer cannot, two sizes cannot share one.
	amzSKU := "AMZ-" + strings.ToUpper(randHex(4))
	mustCode(t, "set amazon sku", c.editor.b.call("PUT", "/v1/amazon/sizes/"+variants[1]+"/sku", map[string]any{"amazon_sku": amzSKU}), 200, "")
	if e.queryStr(`SELECT amazon_sku FROM catalog.variants WHERE id = $1::uuid`, variants[1]) != amzSKU {
		t.Fatal("amazon sku not saved")
	}
	mustCode(t, "viewer sku", c.viewer.b.call("PUT", "/v1/amazon/sizes/"+variants[0]+"/sku", map[string]any{"amazon_sku": "X-1"}), 403, "")
	mustCode(t, "taken sku", c.editor.b.call("PUT", "/v1/amazon/sizes/"+variants[0]+"/sku", map[string]any{"amazon_sku": amzSKU}), 409, "AMAZON_SKU_TAKEN")
	mustCode(t, "bad sku", c.editor.b.call("PUT", "/v1/amazon/sizes/"+variants[0]+"/sku", map[string]any{"amazon_sku": "no spaces allowed"}), 422, "VALIDATION")
	mustCode(t, "clear sku", c.editor.b.call("PUT", "/v1/amazon/sizes/"+variants[1]+"/sku", map[string]any{"amazon_sku": ""}), 200, "")

	// 7. Every check and change has its audit row.
	for _, ch := range checks {
		if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'amazon.checked' AND entity_id = $1`, ch); n != 1 {
			t.Errorf("check %s has %d audit rows", ch, n)
		}
	}
	if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE action = 'variant.amazon_sku_set' AND entity_id = $1`, variants[1]); n != 2 {
		t.Errorf("amazon sku audit rows: %d", n)
	}
}
