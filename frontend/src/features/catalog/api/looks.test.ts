import { describe, expect, it } from "vitest";

import { lookListSchema, lookSchema, productLookSchema } from "./looks";

const base = { id: "l1", title: "", position: 0, visible: false, asset_id: "a", alt_text: "", image_url: null, thumb_url: null, piece_count: 0, on_store: false, can_show: false, reason: "Tag at least one product on the photo before showing this look.", updated_at: "2026-11-15T09:00:00Z" };

describe("look schemas", () => {
  it("reads a look from the list, with no pins", () => {
    expect(lookSchema.parse(base).pins).toEqual([]);
  });
  it("reads a look with pins and prices", () => {
    const l = lookSchema.parse({ ...base, pins: [{ product_id: "p", name: "Hat", slug: "hat", status: "active", x: 0.5, y: 0.4, price_paise: 149900, mrp_paise: null, image_url: null, on_store: true }] });
    expect(l.pins[0]).toMatchObject({ x: 0.5, price_paise: 149900, mrp_paise: null });
  });
  it("the list carries its limits", () => {
    expect(lookListSchema.parse({ looks: [base] })).toMatchObject({ max: 24, max_pins: 8 });
  });
  it("refuses a pin with no place on the photo", () => {
    expect(() => lookSchema.parse({ ...base, pins: [{ product_id: "p", name: "Hat", slug: "hat", status: "active", price_paise: null, mrp_paise: null, image_url: null, on_store: true }] })).toThrow();
  });
  it("reads a look of a product", () => {
    expect(productLookSchema.parse({ id: "l", title: "T", visible: true, alt_text: "", thumb_url: null }).visible).toBe(true);
  });
});
