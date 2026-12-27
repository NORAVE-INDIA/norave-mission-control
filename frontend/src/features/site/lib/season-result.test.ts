import { describe, expect, it } from "vitest";

import { besideWords, daysWords, inHundred, perDay, spanWords } from "./season-result";

const span = { from: "2026-12-24", to: "2026-12-26", days: 3, visits: 40, products: 14, bags: 1 };

describe("the season's numbers in words (W6)", () => {
  it("names a run of days once per month, and one day as itself", () => {
    expect(daysWords("2026-12-24", "2026-12-26")).toBe("24 to 26 Dec");
    expect(daysWords("2026-12-28", "2027-01-03")).toBe("28 Dec to 3 Jan");
    expect(daysWords("2027-01-01", "2027-01-01")).toBe("1 Jan");
  });

  it("counts a day and a hundred visits, with a small number kept true", () => {
    expect(perDay(span)).toBe("13");
    expect(perDay({ ...span, visits: 4 })).toBe("1.3");
    expect(perDay({ ...span, visits: 3 })).toBe("1");
    expect(inHundred(14, 40)).toBe("35");
    expect(inHundred(1, 40)).toBe("2.5");
    expect(inHundred(1, 3000)).toBe("under 0.1");
    expect(inHundred(0, 40)).toBe("0");
    expect(inHundred(0, 0)).toBeNull();
  });

  it("puts the days before beside them, and says so when there is nothing to compare", () => {
    const before = { ...span, visits: 20, products: 5, bags: 0 };
    expect(besideWords("visits", span, before)).toBe("13 a day, 6.7 a day before");
    expect(besideWords("products", span, before)).toBe("35 in 100 visits, 25 before");
    expect(besideWords("bags", span, null)).toBe("2.5 in 100 visits");
    expect(besideWords("products", span, { ...before, visits: 0 })).toBe("35 in 100 visits");
    expect(besideWords("products", { ...span, visits: 0, products: 0 }, before)).toBe("No visits yet, 25 in 100 before");
  });

  it("says which days stand beside which, once, and when nobody had come before", () => {
    const before = { ...span, from: "2026-12-21", to: "2026-12-23" };
    expect(spanWords({ ...span, running: false, before })).toBe("24 to 26 Dec, beside 21 to 23 Dec");
    expect(spanWords({ ...span, running: true, before })).toBe("24 to 26 Dec so far, beside 21 to 23 Dec");
    expect(spanWords({ ...span, running: true, before: null })).toBe("24 to 26 Dec so far. Nobody came in the days before, so there is nothing to compare yet.");
    expect(spanWords({ ...span, running: false, before: { ...before, visits: 0 } })).toBe("24 to 26 Dec. Nobody came in the days before, so there is nothing to compare yet.");
  });
});
