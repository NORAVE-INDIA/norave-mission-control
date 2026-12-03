import { describe, expect, it } from "vitest";

import { eanBars, eanModules } from "./ean-bars";

// Bars from the encoder that drew the test barcodes a real camera read on staging (3 Dec 2026).
const KNOWN: Record<string, string> = {
  "4006381333931": "10100011010100111010111101111010001001011001101010100001010000101000010111010010000101100110101",
  "2009584254838": "10100011010001101001011101110010110111001110101010110110010011101011100100100010000101001000101",
};

describe("EAN-13 bars", () => {
  it("draws the same 95 modules as the printed sticker", () => {
    for (const [code, bits] of Object.entries(KNOWN)) {
      expect(eanModules(code)?.map((b) => (b ? "1" : "0")).join("")).toBe(bits);
    }
  });

  it("joins neighbouring black modules into one bar, and draws nothing for a bad code", () => {
    const bars = eanBars("4006381333931");
    expect(bars[0]).toEqual([0, 1]);
    expect(bars.reduce((n, [, w]) => n + w, 0)).toBe([...KNOWN["4006381333931"]].filter((b) => b === "1").length);
    expect(eanBars("12345")).toEqual([]);
    expect(eanModules("400638133393x")).toBeNull();
  });
});
