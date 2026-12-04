import { describe, expect, it } from "vitest";

import type { Line } from "../api/schemas";
import { lineDone, scanIntoBox } from "./pack-scan";

const line = (over: Partial<Line>): Line =>
  ({ id: "l1", product_name: "Classic Leather Belt", sku: "CLB-32", size: "32", colour: "", unit_price_paise: 149900, quantity: 1, line_total_paise: 149900,
    batch_id: "", batch_number: 0, dispatch_by: "", piece_nos: [], arrived: true, barcode: "2000000000015", barcodes: ["2000000000015"], ...over }) as Line;

describe("packing by scanning", () => {
  const two = line({ id: "a", quantity: 2 });
  const other = line({ id: "b", sku: "CLB-34", size: "34", barcode: "2000000000022", barcodes: ["2000000000022"] });

  it("counts each scan on its line until the line is full", () => {
    let r = scanIntoBox([two, other], {}, "2000000000015");
    expect(r).toMatchObject({ ok: true, counts: { a: 1 }, said: "Classic Leather Belt, 32: 1 of 2 in the box." });
    r = scanIntoBox([two, other], r.counts, "2000000000015");
    expect(lineDone(two, r.counts)).toBe(true);
    expect(lineDone(other, r.counts)).toBe(false);
  });

  it("refuses a size the order does not have, and one piece too many", () => {
    const wrong = scanIntoBox([other], {}, "2000000000015");
    expect(wrong.ok).toBe(false);
    expect(wrong.said).toContain("is not in this order");
    const full = scanIntoBox([other], { b: 1 }, "2000000000022");
    expect(full).toMatchObject({ ok: false, counts: { b: 1 } });
    expect(full.said).toBe("Classic Leather Belt, 34: the piece is already in the box.");
  });

  it("never matches a line whose size has no barcode", () => {
    expect(scanIntoBox([line({ barcode: "" })], {}, "").ok).toBe(false);
  });

  it("accepts a piece still wearing a replaced label, and refuses a piece whose batch has not arrived", () => {
    const relabelled = line({ barcode: "2000000000039", barcodes: ["2000000000015", "2000000000039"] });
    expect(scanIntoBox([relabelled], {}, "2000000000015").ok).toBe(true);
    const waiting = scanIntoBox([line({ arrived: false })], {}, "2000000000015");
    expect(waiting.ok).toBe(false);
    expect(waiting.said).toContain("waits for its batch");
  });
});
