import { afterEach, describe, expect, it } from "vitest";

import { checkSticker, clampCopies, rememberLabelChoice, rememberedLabelChoice, sheetsFor, startCopies } from "./labels";

describe("barcode labels", () => {
  it("starts each size at one sticker per piece on hand, at least one and at most 500", () => {
    expect([0, 1, 12, 900].map(startCopies)).toEqual([1, 1, 12, 500]);
  });

  it("keeps a typed count whole, from 0 to 500", () => {
    expect([-3, 2.4, 2.6, 700, Number.NaN].map(clampCopies)).toEqual([0, 2, 3, 500, 0]);
  });

  it("counts the A4 sheets, starting part way down a used one", () => {
    expect(sheetsFor(0, 1)).toBe(0);
    expect(sheetsFor(65, 1)).toBe(1);
    expect(sheetsFor(66, 1)).toBe(2);
    expect(sheetsFor(10, 61)).toBe(2);
    expect(sheetsFor(5, 61)).toBe(1);
  });

  it("says which size a scanned sticker is, or that it is not one just printed", () => {
    const printed = [{ name: "M Tan", code: "2009584254838" }];
    expect(checkSticker("2009584254838", printed)).toEqual({ ok: true, said: "Reads as M Tan. The labels are good." });
    expect(checkSticker("4006381333931", printed).ok).toBe(false);
  });
});

describe("remembered label choice", () => {
  afterEach(() => localStorage.clear());

  it("starts on A4 with the full label", () => {
    expect(rememberedLabelChoice()).toEqual({ sheet: "a4", show: "full" });
  });

  it("opens on what this device printed last", () => {
    rememberLabelChoice({ sheet: "roll", show: "code" });
    expect(rememberedLabelChoice()).toEqual({ sheet: "roll", show: "code" });
  });

  it("ignores anything it does not know", () => {
    localStorage.setItem("norave.labels.choice", '{"sheet":"a3","show":"tiny"}');
    expect(rememberedLabelChoice()).toEqual({ sheet: "a4", show: "full" });
    localStorage.setItem("norave.labels.choice", "not json");
    expect(rememberedLabelChoice()).toEqual({ sheet: "a4", show: "full" });
  });
});
