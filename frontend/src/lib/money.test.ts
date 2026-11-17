import { describe, expect, it } from "vitest";

import { formatPaise, formatPaiseRange, paiseToInput, parseRupees } from "./money";

describe("formatPaise", () => {
  it("drops decimals when whole", () => {
    expect(formatPaise(49900)).toBe("₹499");
    expect(formatPaise(150000)).toBe("₹1,500");
  });
  it("keeps two decimals otherwise, with lakh and crore grouping", () => {
    expect(formatPaise(129950)).toBe("₹1,299.50");
    expect(formatPaise(100000000)).toBe("₹10,00,000");
    expect(formatPaise(5)).toBe("₹0.05");
  });
  it("writes a range, or one price when equal", () => {
    expect(formatPaiseRange(49900, 89900)).toBe("₹499 to ₹899");
    expect(formatPaiseRange(49900, 49900)).toBe("₹499");
  });
});

describe("parseRupees", () => {
  it("reads whole and decimal amounts", () => {
    expect(parseRupees("499")).toBe(49900);
    expect(parseRupees("1,299.50")).toBe(129950);
    expect(parseRupees("1299.5")).toBe(129950);
    expect(parseRupees("₹499")).toBe(49900);
    expect(parseRupees("₹499")).toBe(49900);
    expect(parseRupees(" 0.05 ")).toBe(5);
  });
  it("rejects more than two decimals and anything that is not a number", () => {
    expect(parseRupees("1.234")).toBeNull();
    expect(parseRupees("")).toBeNull();
    expect(parseRupees("abc")).toBeNull();
    expect(parseRupees("-5")).toBeNull();
    expect(parseRupees("1.")).toBeNull();
  });
});

describe("paiseToInput", () => {
  it("round trips", () => {
    expect(paiseToInput(129950)).toBe("1299.50");
    expect(paiseToInput(49900)).toBe("499");
    expect(paiseToInput(null)).toBe("");
  });
});
