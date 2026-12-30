import { describe, expect, it } from "vitest";

import { ApiError } from "@/lib/api/client";

import { addDays, funnelRows, isDay, lengthText, nowText, parseRange, pickOf, placeText, presetOf, presetRange, rangeError, sideHref, sideLabel, sourceLabel, todayIst, visitsQuery, DEVICES, SIDES, SOURCES } from "./visits";

const NOON = new Date("2026-11-15T06:30:00Z");

describe("words", () => {
  it("names sources and falls back to tidy words", () => {
    expect(sideLabel("women")).toBe("Women's side");
    expect(sideLabel("")).toBe("Neither side");
    expect(sourceLabel("instagram")).toBe("Instagram");
    expect(sourceLabel("direct")).toBe("Typed address");
    expect(sourceLabel("ai")).toBe("AI assistants");
    expect(sourceLabel("bing")).toBe("Bing");
    expect(sourceLabel("duckduckgo")).toBe("DuckDuckGo");
    expect(sourceLabel("yahoo")).toBe("Yahoo");
    expect(sourceLabel("pinterest")).toBe("Pinterest");
    expect(sourceLabel("news_letter")).toBe("News letter");
    expect(sourceLabel("")).toBe("Not known");
  });
  it("joins the place and says when it is not known", () => {
    expect(placeText({ city: "Mumbai", region: "Maharashtra" })).toBe("Mumbai, Maharashtra");
    expect(placeText({ city: "", region: "Goa" })).toBe("Goa");
    expect(placeText({ city: "", region: "" })).toBe("Not known");
  });
  it("writes lengths of time plainly", () => {
    expect(lengthText(0)).toBe("Just arrived");
    expect(lengthText(40)).toBe("40 sec");
    expect(lengthText(260)).toBe("4 min");
    expect(lengthText(3900)).toBe("1 hr 5 min");
    expect(lengthText(7200)).toBe("2 hr");
  });
  it("says how many are on the store", () => {
    expect(nowText(0)).toBe("Nobody is on the store right now.");
    expect(nowText(1)).toBe("1 person is on the store.");
    expect(nowText(4)).toBe("4 people are on the store.");
  });
});

describe("funnelRows", () => {
  it("measures bars against the first step and the share kept from the step before", () => {
    const rows = funnelRows([
      { key: "visit", label: "Visited", count: 200 },
      { key: "product", label: "Opened a product", count: 100 },
      { key: "size", label: "Chose a size", count: 25 },
      { key: "bag", label: "Added to bag", count: 5 },
    ]);
    expect(rows.map((r) => r.bar)).toEqual([100, 50, 13, 3]);
    expect(rows.map((r) => r.kept)).toEqual([null, 50, 25, 20]);
  });
  it("never shows a step above 100% of the one before: it shows the share of all visits instead", () => {
    const rows = funnelRows([
      { key: "visit", label: "Visited", count: 200 },
      { key: "product", label: "Opened a product", count: 100 },
      { key: "size", label: "Chose a size", count: 10 },
      { key: "bag", label: "Joined a list or added to the bag", count: 24 },
    ]);
    expect(rows.map((r) => r.kept)).toEqual([null, 50, 10, 12]);
    expect(rows.map((r) => r.keptOf)).toEqual(["step", "step", "step", "visits"]);
    expect(rows.every((r) => (r.kept ?? 0) <= 100)).toBe(true);
    expect(funnelRows([{ key: "a", label: "A", count: 10 }, { key: "b", label: "B", count: 25 }])[1]).toMatchObject({ kept: 100, keptOf: "visits" });
  });
  it("copes with no visits and an empty list", () => {
    expect(funnelRows([])).toEqual([]);
    const rows = funnelRows([{ key: "a", label: "A", count: 0 }, { key: "b", label: "B", count: 0 }]);
    expect(rows.map((r) => [r.bar, r.kept])).toEqual([[0, null], [0, 0]]);
  });
});

describe("days and the range in the address", () => {
  it("reads today in IST, even when UTC is still the day before", () => {
    expect(todayIst(new Date("2026-11-14T19:00:00Z"))).toBe("2026-11-15");
    expect(addDays("2026-11-01", -1)).toBe("2026-10-31");
  });
  it("accepts only real days", () => {
    expect(isDay("2026-02-30")).toBe(false);
    expect(isDay("12 Nov 2026")).toBe(false);
    expect(isDay("2026-11-12")).toBe(true);
  });
  it("falls back to the last 7 days and puts a backwards range right", () => {
    expect(parseRange(new URLSearchParams(""), NOON)).toEqual({ from: "2026-11-09", to: "2026-11-15" });
    expect(parseRange(new URLSearchParams("from=nope&to=bad"), NOON)).toEqual({ from: "2026-11-09", to: "2026-11-15" });
    expect(parseRange(new URLSearchParams("from=2026-11-10&to=2026-11-05"), NOON)).toEqual({ from: "2026-11-05", to: "2026-11-10" });
    expect(parseRange(new URLSearchParams("from=2026-11-10"), NOON)).toEqual({ from: "2026-11-10", to: "2026-11-10" });
  });
  it("tells a quick choice from picked dates", () => {
    expect(presetOf(presetRange("30", NOON) as { from: string; to: string }, NOON)).toBe("30");
    expect(presetOf({ from: "2026-10-01", to: "2026-10-03" }, NOON)).toBe("custom");
  });
});

describe("the query", () => {
  it("keeps only known filter values", () => {
    expect(pickOf("instagram", SOURCES)).toBe("instagram");
    expect(pickOf("fax", DEVICES)).toBe("");
    expect(pickOf(null, DEVICES)).toBe("");
  });
  it("builds the visits address with filters only when set", () => {
    expect(visitsQuery({ from: "2026-11-01", to: "2026-11-15", source: "", device: "", page: 1, size: 20 })).toBe("from=2026-11-01&to=2026-11-15&page=1&size=20");
    expect(visitsQuery({ from: "2026-11-01", to: "2026-11-15", source: "google", device: "phone", page: 2, size: 50 })).toContain("source=google&device=phone");
    expect(visitsQuery({ from: "2026-11-01", to: "2026-11-15", source: "", device: "", side: "none", page: 1, size: 20 })).toContain("side=none");
    expect(pickOf("kids", SIDES)).toBe("");
    expect(sideHref({ from: "2026-11-01", to: "2026-11-15" }, "women")).toBe("/visitors?from=2026-11-01&to=2026-11-15&side=women#visits");
  });
});

describe("rangeError", () => {
  it("says the server's own words for a refused range", () => {
    const e = new ApiError(400, "VALIDATION", "Please check the filters.", undefined, { to: "Choose 6 months or less. The steps are kept for 6 months." });
    expect(rangeError(e)).toBe("Choose 6 months or less. The steps are kept for 6 months.");
    expect(rangeError(new ApiError(400, "VALIDATION", "Please check the filters.", undefined, { from: "Use a day like 2026-11-15." }))).toBe("Use a day like 2026-11-15.");
  });
  it("falls back to the plain message", () => {
    expect(rangeError(new ApiError(500, "INTERNAL", "Something broke on our side."))).toBe("Something broke on our side.");
    expect(rangeError(new Error("x"))).toBe("Something went wrong. Please try again.");
  });
});
