package mcp

import "testing"

// The confirm preview of a code with its own saving on each product names the products when the app sent their
// names (a code read back from get_discounts), and only the savings when it sent ids alone, never "a product".
func TestDiscountWordsForEachProduct(t *testing.T) {
	named := map[string]any{"code": "each10", "applies_to": "each", "targets": []any{
		map[string]any{"product_name": "Hat", "kind": "flat", "value": float64(300)},
		map[string]any{"product_name": "Belt", "kind": "percent", "value": float64(10)},
	}}
	if got, want := discountWords(named), "EACH10, its own saving on each of 2 products: Hat ₹300 off each piece, Belt 10% off"; got != want {
		t.Errorf("named: %q, want %q", got, want)
	}
	ids := map[string]any{"code": "each10", "applies_to": "each", "targets": []any{
		map[string]any{"product_id": "p1", "kind": "percent", "value": float64(15)},
	}}
	if got, want := discountWords(ids), "EACH10, its own saving on each of 1 product: 15% off"; got != want {
		t.Errorf("ids only: %q, want %q", got, want)
	}
}
