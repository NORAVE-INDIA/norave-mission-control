import { describe, expect, it } from "vitest";

import { DEFAULT_FILTERS, dateRangeBackwards, hasFilters, parseFilters, toApiQuery, toSearch } from "./filters";

const read = (q: string) => parseFilters(new URLSearchParams(q));

describe("audit filters in the address", () => {
  it("uses defaults for an empty address", () => {
    expect(read("")).toEqual(DEFAULT_FILTERS);
  });
  it("reads every filter", () => {
    expect(read("page=3&size=50&actor=akash&action=team.role_changed&from=2026-11-01&to=2026-11-12")).toEqual({
      page: 3,
      size: 50,
      actor: "akash",
      action: "team.role_changed",
      from: "2026-11-01",
      to: "2026-11-12",
    });
  });
  it("ignores nonsense instead of breaking", () => {
    const f = read("page=-2&size=7&from=yesterday&to=2026-13");
    expect(f.page).toBe(1);
    expect(f.size).toBe(20);
    expect(f.from).toBe("");
    expect(f.to).toBe("");
    expect(read("page=abc").page).toBe(1);
    expect(read("page=2.5").page).toBe(1);
  });
  it("writes only what differs from the default, and reads it back", () => {
    expect(toSearch(DEFAULT_FILTERS)).toBe("");
    const f = { ...DEFAULT_FILTERS, page: 2, size: 100 as const, actor: "akash boparai" };
    expect(read(toSearch(f))).toEqual(f);
  });
  it("always sends page and size to the API", () => {
    expect(toApiQuery(DEFAULT_FILTERS)).toBe("page=1&size=20");
    expect(toApiQuery({ ...DEFAULT_FILTERS, action: "auth.locked", from: "2026-11-01" })).toBe("page=1&size=20&action=auth.locked&from=2026-11-01");
  });
  it("knows when filters are set and when the dates are backwards", () => {
    expect(hasFilters(DEFAULT_FILTERS)).toBe(false);
    expect(hasFilters({ ...DEFAULT_FILTERS, actor: "x" })).toBe(true);
    expect(dateRangeBackwards({ ...DEFAULT_FILTERS, from: "2026-11-12", to: "2026-11-01" })).toBe(true);
    expect(dateRangeBackwards({ ...DEFAULT_FILTERS, from: "2026-11-01", to: "2026-11-12" })).toBe(false);
  });
});
