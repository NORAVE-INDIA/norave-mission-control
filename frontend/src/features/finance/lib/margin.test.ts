import { describe, expect, it } from "vitest";

import { marginHref, percent, rangeDays } from "./margin";

describe("margin ranges", () => {
  const now = new Date(2026, 11, 6, 15, 0); // 6 Dec 2026

  it("covers this month, last month and the last days with today in", () => {
    expect(rangeDays("month", now)).toEqual({ from: "2026-12-01", to: "2026-12-06" });
    expect(rangeDays("last_month", now)).toEqual({ from: "2026-11-01", to: "2026-11-30" });
    expect(rangeDays("30", now)).toEqual({ from: "2026-11-07", to: "2026-12-06" });
    expect(rangeDays("last_month", new Date(2026, 0, 5))).toEqual({ from: "2025-12-01", to: "2025-12-31" });
  });

  it("gives margin as a share, and no share of nothing", () => {
    expect(percent(32000, 100000)).toBe("32%");
    expect(percent(-5000, 100000)).toBe("-5%");
    expect(percent(0, 0)).toBe("No sales");
  });

  it("links to one order, product or batch over 12 months", () => {
    expect(marginHref({ order: "o1" })).toBe("/margin?range=365&order=o1");
    expect(marginHref({ product: "p1" }, "sizes")).toBe("/margin?range=365&by=sizes&product=p1");
  });
});

describe("profit and loss money", () => {
  it("puts the sign before the ₹ and never shows -0", async () => {
    const { signed } = await import("../components/pnl-view");
    expect(signed(-989800)).toBe("-₹9,898");
    expect(signed(-0)).toBe("₹0");
    expect(signed(142875)).toBe("₹1,428.75");
  });
});
