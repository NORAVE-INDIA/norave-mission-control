import { readFileSync } from "node:fs";
import { resolve } from "node:path";

import { describe, expect, it } from "vitest";

import { groupedBarcode, readBarcode } from "./barcode";

describe("readBarcode", () => {
  it("agrees with Go and the database on the shared list", () => {
    // Tests run from frontend/, so the shared list is one folder over.
    const file = resolve(process.cwd(), "../backend/internal/catalog/testdata/barcodes.json");
    const vectors = JSON.parse(readFileSync(file, "utf8")) as { in: string; code: string }[];
    expect(vectors.length).toBeGreaterThan(1000);
    for (const v of vectors) expect(readBarcode(v.in).code, v.in).toBe(v.code);
  });

  it("says why a number is refused, in plain words", () => {
    expect(readBarcode("4006381333932").problem).toBe("This number has a typo. Check the label again.");
    expect(readBarcode("40063813339").problem).toMatch(/13 digits/);
    expect(readBarcode("4006A").problem).toBe("A barcode has only digits.");
    expect(readBarcode(" ").problem).toBe("Enter the number under the stripes.");
    expect(readBarcode("036000291452").code).toBe("0036000291452");
  });

  it("groups the digits as printed", () => {
    expect(groupedBarcode("4006381333931")).toBe("4 006381 333931");
  });
});
