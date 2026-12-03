import { describe, expect, it } from "vitest";

import type { BarcodeLookup } from "../api/schemas";
import { addPiece, cannotCount, setCount, totalPieces } from "./stock-in";

const found = (over: Partial<BarcodeLookup> = {}): BarcodeLookup => ({
  code: "4006381333931", kind: "gs1", status: "active", retired_at: null, variant_id: "m", sku: "NRV-HAT-M", size: "M", colour: "Tan",
  variant_status: "active", product_id: "p", product_name: "Ranch Hat", product_deleted: false, ...over,
}) as BarcodeLookup;

describe("stock in by scanning", () => {
  it("counts each piece on its size, the latest size on top", () => {
    let list = addPiece([], found());
    list = addPiece(list, found({ variant_id: "l", size: "L" }));
    list = addPiece(list, found());
    expect(list.map((c) => [c.variantId, c.count])).toEqual([["m", 2], ["l", 1]]);
    expect(totalPieces(list)).toBe(3);
  });

  it("lets a count be corrected, and 0 takes the size off", () => {
    const list = addPiece(addPiece([], found()), found({ variant_id: "l", size: "L" }));
    expect(setCount(list, "m", 5).find((c) => c.variantId === "m")?.count).toBe(5);
    expect(setCount(list, "m", 0).map((c) => c.variantId)).toEqual(["l"]);
    expect(setCount(list, "m", Number.NaN).map((c) => c.variantId)).toEqual(["l"]);
  });

  it("never counts an old label, a size in the trash or an archived size, and says why", () => {
    expect(cannotCount(found())).toBe("");
    expect(cannotCount(found({ status: "retired" }))).toContain("old label");
    expect(cannotCount(found({ product_deleted: true }))).toContain("trash");
    expect(cannotCount(found({ variant_status: "archived" }))).toContain("archived");
  });
});
