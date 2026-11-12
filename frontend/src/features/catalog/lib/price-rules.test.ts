import { describe, expect, it } from "vitest";

import { discountPercent, inBandEdge, priceFormSchema, type PriceFormValues } from "./price-rules";

const NOW = new Date("2026-11-12T10:00:00Z");
const BASE: PriceFormValues = { price: 149900, mrp: 179900, startsNow: true, startsAt: "", endsAt: "", note: "", variantIds: ["v1"] };

function problems(kind: "regular" | "sale", over: Partial<PriceFormValues>): Record<string, string> {
  const r = priceFormSchema(kind, NOW).safeParse({ ...BASE, ...over });
  return r.success ? {} : Object.fromEntries(r.error.issues.map((i) => [String(i.path[0]), i.message]));
}

describe("regular price form", () => {
  it("accepts price equal to MRP and refuses above", () => {
    expect(problems("regular", { price: 179900 })).toEqual({});
    expect(problems("regular", { price: 179901 }).price).toContain("MRP");
  });
  it("holds the top at Rs 10,00,000 and not one paise more", () => {
    expect(problems("regular", { price: 100000000, mrp: 100000000 })).toEqual({});
    expect(problems("regular", { price: 100000001, mrp: 100000001 }).price).toContain("10,00,000");
  });
  it("needs a price, an MRP and a variant", () => {
    expect(problems("regular", { price: null }).price).toBeDefined();
    expect(problems("regular", { mrp: null }).mrp).toBeDefined();
    expect(problems("regular", { variantIds: [] }).variantIds).toBeDefined();
  });
  it("allows a start 59 seconds ago and refuses 61", () => {
    const at = (ms: number) => new Date(NOW.getTime() - ms).toISOString();
    expect(problems("regular", { startsNow: false, startsAt: at(59_000) })).toEqual({});
    expect(problems("regular", { startsNow: false, startsAt: at(61_000) }).startsAt).toContain("past");
    expect(problems("regular", { startsNow: false, startsAt: "" }).startsAt).toBeDefined();
  });
});

describe("sale form", () => {
  const later = new Date(NOW.getTime() + 86_400_000).toISOString();
  it("needs an end in the future after the start", () => {
    expect(problems("sale", { endsAt: later })).toEqual({});
    expect(problems("sale", { endsAt: "" }).endsAt).toBeDefined();
    expect(problems("sale", { endsAt: new Date(NOW.getTime() - 1000).toISOString() }).endsAt).toContain("future");
    expect(problems("sale", { startsNow: false, startsAt: later, endsAt: later }).endsAt).toContain("after");
  });
  it("does not ask for an MRP", () => {
    expect(problems("sale", { endsAt: later, mrp: null })).toEqual({});
  });
});

describe("helpers", () => {
  it("works out the discount", () => {
    expect(discountPercent(119900, 149900)).toBe(20);
    expect(discountPercent(149900, 149900)).toBeNull();
    expect(discountPercent(null, 149900)).toBeNull();
  });
  it("spots the GST band edge, Rs 2,625 to Rs 2,950 for 5 and 18 percent over Rs 2,500", () => {
    expect(inBandEdge(262500, 250000, 5, 18)).toBe(true);
    expect(inBandEdge(295000, 250000, 5, 18)).toBe(true);
    expect(inBandEdge(262499, 250000, 5, 18)).toBe(false);
    expect(inBandEdge(295001, 250000, 5, 18)).toBe(false);
    expect(inBandEdge(270000, null, 5, 18)).toBe(false);
  });
});
