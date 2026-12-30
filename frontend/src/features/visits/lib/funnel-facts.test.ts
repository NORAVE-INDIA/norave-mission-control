import { describe, expect, it } from "vitest";

import { funnelFacts } from "./funnel-facts";
import { funnelRows } from "./visits";

const RANGE = { from: "2026-12-01", to: "2026-12-07" };

describe("funnelFacts", () => {
  it("writes the days, every step with its share, and only the top five collections", () => {
    const rows = funnelRows([
      { key: "visit", label: "Visited", count: 200 },
      { key: "product", label: "Opened a product", count: 100 },
      { key: "size", label: "Chose a size", count: 25 },
    ]);
    const collections = Array.from({ length: 7 }, (_, i) => ({ slug: `c${i}`, name: `Hats ${i}`, visits: 70 - i, products: 10, sizes: 2 }));
    const text = funnelFacts(RANGE, rows, collections).split("\n");
    expect(text[0]).toBe("Days: 2026-12-01 to 2026-12-07");
    expect(text[1]).toBe("Visited: 200");
    expect(text[2]).toBe("Opened a product: 100 (50% of the step before carried on)");
    expect(text[3]).toBe("Chose a size: 25 (25% of the step before carried on)");
    expect(text[4]).toBe("Collections most visited:");
    expect(text.slice(5)).toHaveLength(5);
    expect(text[5]).toBe("Hats 0: 70 visits, 10 opened a product, 2 chose a size");
    expect(text.join("\n")).not.toContain("Hats 5");
  });

  it("says a step bigger than the one before is a share of visits, and leaves out an empty collection list", () => {
    const rows = funnelRows([
      { key: "visit", label: "Visited", count: 100 },
      { key: "product", label: "Opened a product", count: 10 },
      { key: "list", label: "Joined a list", count: 20 },
    ]);
    const text = funnelFacts(RANGE, rows, []);
    expect(text).toContain("Joined a list: 20 (20% of visits)");
    expect(text).not.toContain("Collections");
    expect(text).not.toContain("Only visits");
    expect(funnelFacts(RANGE, rows, [], "Women's side").split("\n")[1]).toBe("Only visits that opened: Women's side");
  });
});
