import { describe, expect, it } from "vitest";

import { DEFAULT_FILTERS, parseFilters, toApiQuery, toSearch } from "./filters";

const read = (q: string) => parseFilters(new URLSearchParams(q));
const ID = "0197a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b";

describe("parseFilters", () => {
  it("falls back to the defaults for an empty address", () => {
    expect(read("")).toEqual(DEFAULT_FILTERS);
  });
  it("reads every value", () => {
    expect(read(`page=3&size=48&q=felt+hat&sort=name&view=trash&asset=${ID}`)).toEqual({ page: 3, size: 48, q: "felt hat", sort: "name", view: "trash", asset: ID });
  });
  it("ignores odd values", () => {
    expect(read("page=0&size=25&sort=random&view=archive&asset=../etc")).toEqual(DEFAULT_FILTERS);
    expect(read("page=abc&size=10").page).toBe(1);
    expect(read("size=10").size).toBe(24);
  });
  it("accepts only 24, 48 and 96 as sizes", () => {
    for (const n of [24, 48, 96]) expect(read(`size=${n}`).size).toBe(n);
    expect(read("size=100").size).toBe(24);
  });
  it("trims and caps the search", () => {
    expect(read("q=++hat++").q).toBe("hat");
    expect(read(`q=${"a".repeat(300)}`).q).toHaveLength(100);
  });
});

describe("toSearch", () => {
  it("leaves defaults out so the address stays short", () => {
    expect(toSearch(DEFAULT_FILTERS)).toBe("");
  });
  it("writes only what differs", () => {
    expect(toSearch({ ...DEFAULT_FILTERS, page: 2, q: "belt", view: "trash" })).toBe("page=2&q=belt&view=trash");
  });
  it("round trips", () => {
    const f = { page: 4, size: 96 as const, q: "brown leather", sort: "oldest" as const, view: "trash" as const, asset: ID };
    expect(read(toSearch(f))).toEqual(f);
  });
});

describe("toApiQuery", () => {
  it("always sends page, size, sort and view, and keeps the open image out", () => {
    const q = new URLSearchParams(toApiQuery({ ...DEFAULT_FILTERS, asset: ID, q: "hat" }));
    expect(Object.fromEntries(q)).toEqual({ page: "1", size: "24", sort: "newest", view: "library", q: "hat" });
  });
});
