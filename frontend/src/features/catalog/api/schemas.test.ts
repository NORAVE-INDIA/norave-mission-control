import { describe, expect, it } from "vitest";

import { collectionSchema } from "./collection-schemas";
import { movementListSchema, priceHistorySchema, productListSchema, productSchema, variantSchema } from "./schemas";

describe("catalog schemas", () => {
  it("accept a product with only what is needed and fill the rest", () => {
    const p = productSchema.parse({ id: "p", name: "Hat", slug: "hat", status: "draft", version: 1 });
    expect(p.variants).toEqual([]);
    expect(p.options).toEqual({ sizes: [], colours: [] });
    expect(p.can_edit).toBe(false);
  });
  it("reject a product without a version, or with a number for the name", () => {
    expect(productSchema.safeParse({ id: "p", name: "Hat", slug: "hat", status: "draft" }).success).toBe(false);
    expect(productSchema.safeParse({ id: "p", name: 5, slug: "hat", status: "draft", version: 1 }).success).toBe(false);
  });
  it("reject a variant with an unknown stock state or a text price", () => {
    const ok = { id: "v", sku: "A-1", status: "active", low_stock_threshold: 5, stock_on_hand: 1, available: 1, stock_state: "ok" };
    expect(variantSchema.safeParse(ok).success).toBe(true);
    expect(variantSchema.safeParse({ ...ok, stock_state: "plenty" }).success).toBe(false);
    expect(variantSchema.safeParse({ ...ok, price: { price_paise: "499", mrp_paise: 1, kind: "regular", starts_at: "x" } }).success).toBe(false);
  });
  it("reject a list whose total is missing", () => {
    expect(productListSchema.safeParse({ items: [], page: 1, size: 20 }).success).toBe(false);
  });
  it("reject an unknown price status and an unknown stock reason", () => {
    const row = { id: "r", kind: "regular", price_paise: 1, mrp_paise: 1, starts_at: "x", status: "maybe", created_at: "x" };
    expect(priceHistorySchema.safeParse({ items: [row], total: 1 }).success).toBe(false);
    expect(movementListSchema.safeParse({ items: [{ id: "m", delta: 1, reason: "theft", actor: "a", created_at: "x" }], total: 1, stock_on_hand: 1, available: 1 }).success).toBe(false);
  });
  it("read the stock log and price history exactly as the server sends them", () => {
    const log = { items: [{ id: 42, delta: -2, reason: "sale", actor: "system", note: "", order_id: null, created_at: "2026-11-01T10:00:00Z" }], total: 1, stock_on_hand: 5, reserved: 0, available: 5 };
    expect(movementListSchema.safeParse(log).success).toBe(true);
    const price = { id: "0b0b0b0b-0000-4000-8000-000000000000", kind: "sale", price_paise: 99900, mrp_paise: 149900, starts_at: "2026-11-01T00:00:00Z", ends_at: null, status: "current", note: "", created_by_name: "Asha", created_at: "2026-11-01T00:00:00Z", cancelled_at: null };
    expect(priceHistorySchema.safeParse({ items: [price], total: 1 }).success).toBe(true);
  });
  it("read a collection", () => {
    const c = collectionSchema.parse({ id: "c", name: "Hats", slug: "hats", status: "draft", version: 1, products: [{ id: "p", name: "Hat", slug: "hat", stock_state: "ok", position: 0 }] });
    expect(c.products).toHaveLength(1);
  });
});
