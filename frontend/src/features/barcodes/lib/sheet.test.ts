import { describe, expect, it } from "vitest";

import { readSheet } from "./sheet";

describe("readSheet", () => {
  it("reads a CSV with a header in either order", () => {
    expect(readSheet("Barcode,SKU\n0012345678905,NRV-HAT-M\n").lines).toEqual([{ sku: "NRV-HAT-M", code: "0012345678905" }]);
    expect(readSheet("SKU,GTIN\r\nNRV-HAT-L,4006381333931").lines).toEqual([{ sku: "NRV-HAT-L", code: "4006381333931" }]);
  });

  it("reads rows pasted from a spreadsheet without a header", () => {
    expect(readSheet("NRV-HAT-M\t4006381333931\n4006381333948\tNRV-HAT-L").lines).toEqual([
      { sku: "NRV-HAT-M", code: "4006381333931" },
      { sku: "NRV-HAT-L", code: "4006381333948" },
    ]);
  });

  it("tells a numeric SKU from the barcode, and reads semicolons", () => {
    expect(readSheet("12345678\t4006381333931").lines).toEqual([{ sku: "12345678", code: "4006381333931" }]);
    expect(readSheet("SKU;EAN\nNRV-HAT-M;4006381333931").lines).toEqual([{ sku: "NRV-HAT-M", code: "4006381333931" }]);
  });

  it("does not take a word that only contains ean for the barcode column", () => {
    expect(readSheet("sku,mean price\nNRV-HAT-M,4006381333931").lines).toEqual([{ sku: "NRV-HAT-M", code: "4006381333931" }]);
  });

  it("keeps a leading 0 and a quoted comma", () => {
    expect(readSheet('sku,barcode\n"NRV, special",0036000291452').lines).toEqual([{ sku: "NRV, special", code: "0036000291452" }]);
  });

  it("says what is wrong with an empty or oversized sheet", () => {
    expect(readSheet("  \n").problem).toBe("The sheet is empty.");
    expect(readSheet("sku,barcode\n").problem).toMatch(/no lines/);
    expect(readSheet(Array.from({ length: 501 }, (_, i) => `S${i},4006381333931`).join("\n")).problem).toMatch(/up to 500/);
  });
});
