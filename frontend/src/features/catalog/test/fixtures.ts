import { productSchema, variantSchema, type Product, type Variant } from "../api/schemas";

/** A draft hat with two variants, for the component tests. */
export function variant(over: Record<string, unknown> = {}): Variant {
  return variantSchema.parse({
    id: "v1",
    sku: "NRV-HAT-M-TAN",
    size: "M",
    colour: "Tan",
    status: "active",
    low_stock_threshold: 5,
    stock_on_hand: 3,
    reserved: 0,
    available: 3,
    stock_state: "low",
    price: { price_paise: 149900, mrp_paise: 179900, kind: "regular", starts_at: "2026-11-01T10:00:00Z" },
    ...over,
  });
}

export function product(over: Record<string, unknown> = {}): Product {
  return productSchema.parse({
    id: "p1",
    name: "Classic felt hat",
    slug: "classic-felt-hat",
    status: "draft",
    sku_prefix: "NRV-HAT",
    uses_size: true,
    uses_colour: true,
    options: { sizes: ["M", "L"], colours: ["Tan"] },
    variants: [variant(), variant({ id: "v2", sku: "NRV-HAT-L-TAN", size: "L", stock_on_hand: 0, available: 0, stock_state: "none", price: null })],
    readiness: [
      { code: "NO_IMAGE", message: "Add at least one image.", section: "images", level: "required" },
      { code: "NO_STOCK", message: "Nothing is in stock.", section: "stock", level: "warning" },
    ],
    version: 3,
    can_edit: true,
    ...over,
  });
}

/** What the session says a person may do. */
export function sessionFor(...permissions: string[]) {
  const granted = new Set(permissions);
  return { session: { user: { id: "u1", full_name: "Test Person", email: "t@example.invalid", role: "editor" }, permissions, csrf_token: "x", expires_at: "", idle_expires_at: "", step_up_until: null }, can: (p: string) => granted.has(p) };
}
