import { describe, expect, it } from "vitest";

import { DEFAULT_FILTERS, hasFilters, parseFilters, tabOf, toApiQuery, toSearch } from "./product-filters";

const parse = (q: string) => parseFilters(new URLSearchParams(q));
const ID = "0197a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b";

describe("product list address", () => {
  it("falls back to the defaults for an empty address", () => {
    expect(parse("")).toEqual(DEFAULT_FILTERS);
  });
  it("reads every filter", () => {
    const f = parse(`page=3&size=50&q=%20hat%20&stock=low&for=women&sub_brand=${ID}&collection=${ID}&sort=stock&view=trash`);
    expect(f).toEqual({ page: 3, size: 50, q: "hat", stock: "low", sub_brand: ID, for: "women", collection: ID, sort: "stock", view: "trash", status: "all" });
  });
  it("ignores odd values", () => {
    expect(parse("page=-2&size=7&stock=lots&sort=sideways&sub_brand=x&for=girls&view=gone&collection=nothing")).toEqual(DEFAULT_FILTERS);
  });
  it("keeps In no category, for the category filter only", () => {
    expect(parse("collection=none").collection).toBe("none");
    expect(parse("sub_brand=none").sub_brand).toBe("");
    expect(toApiQuery(parse("collection=none"))).toContain("collection=none");
  });
  it("round trips and leaves defaults out", () => {
    expect(toSearch(DEFAULT_FILTERS)).toBe("");
    const f = parse(`page=2&q=belt&stock=none&sort=name`);
    expect(parse(toSearch(f))).toEqual(f);
    expect(toSearch(f)).toBe("page=2&q=belt&stock=none&sort=name");
  });
  it("keeps the side of the store in the address and sends it", () => {
    expect(toSearch(parse("for=women&status=active"))).toBe("for=women&status=active");
    expect(toApiQuery(parse("for=everyone"))).toContain("for=everyone");
    expect(hasFilters(parse("for=men"))).toBe(true);
  });
  it("sends everything to the server", () => {
    expect(toApiQuery(parse("q=hat"))).toBe("page=1&size=20&stock=all&sort=updated&view=live&status=all&q=hat");
  });
  it("reads the status tab and keeps it in the address", () => {
    expect(parse("status=active").status).toBe("active");
    expect(parse("status=sold").status).toBe("all");
    expect(toSearch(parse("status=archived"))).toBe("status=archived");
    expect(toApiQuery(parse("status=draft"))).toContain("status=draft");
    expect(tabOf(parse("status=active"))).toBe("active");
    expect(tabOf(parse("view=trash&status=active"))).toBe("trash");
    expect(toApiQuery(parse("view=trash&status=active"))).toContain("status=all");
  });
  it("knows when a filter is on", () => {
    expect(hasFilters(DEFAULT_FILTERS)).toBe(false);
    expect(hasFilters(parse("stock=low"))).toBe(true);
    expect(hasFilters(parse("view=trash"))).toBe(false);
  });
});
