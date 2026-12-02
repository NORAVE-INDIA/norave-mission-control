package app_test

import (
	"strings"
	"testing"
)

// Blinking Dot's low stock rule (BD-3): news comes only for the movement that takes a size to its low stock line, and
// for the one that sells it out; the sales in between are not news.
func TestNewsStockLowCrossesTheLineOnce(t *testing.T) {
	c := newCatEnv(t)
	product := c.newProduct("low belt", c.skuPrefix("LOW"))
	c.generate(product, []string{"M"}, nil)
	ids, _ := c.variantIDs(product)
	c.e.exec(`UPDATE catalog.variants SET low_stock_threshold = 2 WHERE id = $1::uuid`, ids[0])
	for _, step := range []struct {
		mode string
		qty  int
	}{{"add", 5}, {"remove", 2}, {"remove", 1}, {"remove", 2}} { // 5, 3, 2 (low), 0 (sold out)
		reason := "adjustment"
		if step.mode == "add" {
			reason = "restock"
		}
		mustCode(t, "stock "+step.mode, c.adjust(ids[0], step.mode, step.qty, reason, "Low stock news test"), 200, "")
	}

	r := c.owner.b.get("/v1/news")
	mustCode(t, "news", r, 200, "")
	var lines []string
	for _, it := range r.arr("items") {
		m := it.(map[string]any)
		if m["kind"] == "stock_low" && m["row"] == product {
			lines = append(lines, m["line"].(string))
			if m["tab"] != "/products" || m["part"] != "sizes" {
				t.Errorf("leads to %v %v, want /products sizes", m["tab"], m["part"])
			}
		}
	}
	want := []string{"Sold out: " + c.name("low belt") + ", size M", "Low stock: " + c.name("low belt") + ", size M, 2 left"}
	if strings.Join(lines, " | ") != strings.Join(want, " | ") {
		t.Errorf("stock news %q, want %q (newest first)", lines, want)
	}
}
