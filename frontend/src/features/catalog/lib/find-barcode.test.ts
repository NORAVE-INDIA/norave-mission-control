import { describe, expect, it } from "vitest";

import type { BarcodeLookup } from "../api/schemas";
import { findResult } from "./find-barcode";

const found = (over: Partial<BarcodeLookup> = {}): BarcodeLookup => ({
  code: "2000000000015", kind: "inhouse", status: "active", retired_at: null, replaced_by: null, variant_id: "v1", sku: "NRV-HAT-M",
  size: "M", colour: "Tan", variant_status: "active", product_id: "p1", product_name: "Ranch Felt Cowboy Hat", product_deleted: false, ...over,
});

describe("findResult", () => {
  it("opens the product a code belongs to", () => {
    expect(findResult(found())).toEqual({ open: "/products/p1" });
  });

  it("says a replaced label is old, with the day it was replaced and what to reprint", () => {
    expect(findResult(found({ status: "retired", retired_at: "2026-11-14T10:00:00Z" }))).toEqual({
      say: "This label was replaced on 14 Nov 2026. Reprint the label for Ranch Felt Cowboy Hat, M Tan.",
    });
  });

  it("says when the product is in the trash, and names a product with no sizes plainly", () => {
    expect(findResult(found({ product_deleted: true, size: "", colour: "" }))).toEqual({ say: "This barcode is on Ranch Felt Cowboy Hat, its only size, which is in the trash." });
  });
});
