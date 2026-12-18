import { Coffee, Package, Receipt } from "lucide-react";
import { describe, expect, it } from "vitest";

import { amountWeights, byShares, categoryIcon, monthLabel, shiftMonth, splitPreview, thisMonth } from "./expense";

const three = [
  { id: "a", name: "Simran", weight: 1 },
  { id: "b", name: "Harman", weight: 1 },
  { id: "c", name: "Akash", weight: 1 },
];

describe("categoryIcon (E10d)", () => {
  it("knows the starting categories by name, whatever the case, and gives a new one the receipt", () => {
    expect(categoryIcon("Stock purchase")).toBe(Package);
    expect(categoryIcon(" food and refreshments ")).toBe(Coffee);
    expect(categoryIcon("Photo shoots")).toBe(Receipt);
  });
});

describe("byShares, the same split as the server", () => {
  it("gives the odd paisa to the first in order", () => {
    expect(byShares(295000, [1, 1, 1])).toEqual([98334, 98333, 98333]);
    expect(byShares(100, [5000, 3000, 2000])).toEqual([50, 30, 20]);
  });
  it("gives odd paise to the largest remainders first", () => {
    // 1001 by 3334, 3333, 3333: 333.73, 333.63, 333.63, so the first gets the paisa left.
    expect(byShares(1001, [3334, 3333, 3333])).toEqual([334, 334, 333]);
  });
  it("weighs huge amounts without losing paise", () => {
    const out = byShares(10_000_000_000, [9_999_999_999, 1]);
    expect(out?.reduce((a, b) => a + b, 0)).toBe(10_000_000_000);
  });
  it("refuses no weights or weights adding to nothing", () => {
    expect(byShares(100, [])).toBeNull();
    expect(byShares(100, [0, 0])).toBeNull();
  });
});

describe("splitPreview", () => {
  it("splits by shares", () => {
    expect(splitPreview(295000, "shares", three, {})).toEqual({ amounts: [98334, 98333, 98333], problem: "" });
  });
  it("needs percents adding to 100", () => {
    expect(splitPreview(10000, "percent", three, { a: 5000, b: 4000 }).problem).toBe("The percents must add to 100%.");
    expect(splitPreview(10000, "percent", three, { a: 5000, b: 5000 }).amounts).toEqual([5000, 5000, 0]);
  });
  it("needs amounts adding to the total, said in rupees", () => {
    expect(splitPreview(120000, "amount", three, { a: 100000 }).problem).toBe("The amounts add to ₹1,000, not ₹1,200.");
    expect(splitPreview(120000, "amount", three, { a: 120000 }).amounts).toEqual([120000, 0, 0]);
  });
  it("says when there are no partners", () => {
    expect(splitPreview(100, "shares", [], {}).problem).toBe("Choose the partners first, on Partners.");
  });
});

describe("months", () => {
  it("names and steps months across the year", () => {
    expect(monthLabel("2026-12")).toBe("December 2026");
    expect(shiftMonth("2026-12", 1)).toBe("2027-01");
    expect(shiftMonth("2026-01", -1)).toBe("2025-12");
  });
  it("reads this month in IST", () => {
    // 31 Dec 2026, 7 PM UTC is already 1 Jan 2027 in IST.
    expect(thisMonth(new Date("2026-12-31T19:00:00Z"))).toBe("2027-01");
  });
});

describe("amountWeights, as the server scales them", () => {
  it("keeps the proportions of a large split by amounts", () => {
    expect(amountWeights([1_500_000_000, 500_000_000])).toEqual([75_000_000, 25_000_000]);
    expect(amountWeights([0, 0])).toEqual([0, 0]);
  });
});
