import { describe, expect, it } from "vitest";

import type { DemandProduct } from "../api/schemas";
import { audienceEmptyText, countOf, DEMAND_RANGES, heatLevel, hourText, isThin, optionGrid, optionText, pageRows, pillOf, pillRange, rankProducts, rankText, secondsText, sellStateLabel, stepsLine, thinNote } from "./demand";

const p = (name: string, over: Partial<DemandProduct> = {}): DemandProduct => ({ id: name, slug: name, name, sell_state: "ready", visits: 0, seconds: 0, sizes: 0, joins: 0, bag_adds: 0, wanted: 0, reserved: 0, paid: 0, saved: 0, reviews: 0, stars: null, ...over });
const now = new Date("2026-11-15T06:00:00Z");

describe("pillRange", () => {
  it("ends today and counts back the days", () => {
    expect(pillRange(1, now)).toEqual({ from: "2026-11-15", to: "2026-11-15" });
    expect(pillRange(7, now)).toEqual({ from: "2026-11-09", to: "2026-11-15" });
    expect(pillRange(183, now)).toEqual({ from: "2026-05-17", to: "2026-11-15" });
  });
  it("finds the pill for a range, or none", () => {
    expect(pillOf(pillRange(30, now), now)).toBe("30");
    expect(pillOf({ from: "2026-11-01", to: "2026-11-02" }, now)).toBe("");
  });
});

describe("rankProducts", () => {
  const list = [p("B", { visits: 5, sizes: 9 }), p("A", { visits: 5, sizes: 1 }), p("C", { visits: 20, seconds: 5 }), p("Z")];
  it("ranks by the chosen number, ties by visits then name, and keeps zeros", () => {
    expect(rankProducts(list, "visits").map((x) => x.name)).toEqual(["C", "A", "B", "Z"]);
    expect(rankProducts(list, "sizes").map((x) => x.name)).toEqual(["B", "A", "C", "Z"]);
    expect(rankProducts(list, "seconds")[0].name).toBe("C");
    expect(rankProducts(list, "paid")).toHaveLength(4);
  });
  it("does not change the list it was given", () => {
    const copy = [...list];
    rankProducts(list, "sizes");
    expect(list).toEqual(copy);
  });
});

describe("words", () => {
  it("writes time as minutes and seconds", () => {
    expect(secondsText(45)).toBe("45s");
    expect(secondsText(80)).toBe("1m 20s");
    expect(secondsText(120)).toBe("2m");
    expect(secondsText(0)).toBe("0s");
    expect(secondsText(44.6)).toBe("45s");
  });
  it("says the selling state in words", () => {
    expect(sellStateLabel("notify")).toBe("Notify me");
    expect(sellStateLabel("preorder")).toBe("Pre-order");
    expect(sellStateLabel("ready")).toBe("Ready to ship");
  });
  it("writes options", () => {
    expect(optionText("size", "M")).toBe("Size M");
    expect(optionText("colour", "Tan")).toBe("Colour Tan");
  });
  it("writes hours with uppercase AM and PM", () => {
    expect(hourText("19", "7 PM")).toBe("7 PM");
    expect(hourText("19", "7 pm")).toBe("7 PM");
    expect(hourText("0", "00:00")).toBe("12 AM");
    expect(hourText("12", "12:00")).toBe("12 PM");
    expect(hourText("7", "07:00")).toBe("7 AM");
  });
  it("explains an empty city split", () => {
    expect(audienceEmptyText("city")).toContain("Cloudflare");
    expect(audienceEmptyText("source")).not.toContain("Cloudflare");
  });
});

describe("the small number rule", () => {
  it("greys rows under the threshold only", () => {
    expect(isThin(99, 100)).toBe(true);
    expect(isThin(100, 100)).toBe(false);
    expect(isThin(0, 100)).toBe(true);
  });
  it("says the plain note", () => {
    expect(thinNote(100)).toBe("Fewer than 100 visits. Too few to say yet.");
  });
});

describe("countOf", () => {
  it("says one visit and many visits", () => {
    expect(countOf(1, "visit", "visits")).toBe("1 visit");
    expect(countOf(0, "join", "joins")).toBe("0 joins");
    expect(countOf(1204, "visit", "visits")).toBe("1,204 visits");
  });
});

describe("the ranked charts", () => {
  it("offers today, a week, a month and six months", () => {
    expect(DEMAND_RANGES.map((r) => r.label)).toEqual(["Today", "Week", "Month", "6 months"]);
  });
  it("writes a ranked number and the rest of the path", () => {
    expect(rankText("visits", 1200)).toBe("1,200");
    expect(rankText("seconds", 80)).toBe("1m 20s");
    expect(stepsLine(p("A", { sizes: 1, wanted: 3, paid: 2 }))).toBe("1 size · 3 wanted it · 2 paid");
  });
  it("lays options out as products by sizes then colours, most picked first", () => {
    const o = (slug: string, kind: string, value: string, visits: number) => ({ slug, name: slug.toUpperCase(), kind, value, visits, thumb_url: null });
    const g = optionGrid([o("belt", "size", "34", 21), o("belt", "colour", "Tan", 2), o("hat", "size", "M", 8), o("hat", "size", "34", 1)]);
    expect(g.columns.map((c) => c.key)).toEqual(["size:34", "size:M", "colour:Tan"]);
    expect(g.rows.map((r) => r.slug)).toEqual(["belt", "hat"]);
    expect(g.rows[1].cells).toEqual({ "size:M": 8, "size:34": 1 });
    expect(g.max).toBe(21);
  });
  it("shades a cell from none to the darkest", () => {
    expect(heatLevel(0, 21)).toBe(0);
    expect(heatLevel(1, 21)).toBe(1);
    expect(heatLevel(21, 21)).toBe(5);
    expect(heatLevel(9, 21)).toBe(3);
  });
  it("cuts a list into pages of 8", () => {
    const list = Array.from({ length: 11 }, (_, i) => i);
    expect(pageRows(list, 1)).toHaveLength(8);
    expect(pageRows(list, 2)).toEqual([8, 9, 10]);
    expect(pageRows(list, 3)).toEqual([]);
  });
});
