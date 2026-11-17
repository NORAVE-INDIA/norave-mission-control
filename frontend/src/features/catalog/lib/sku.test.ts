import { describe, expect, it } from "vitest";

import { combinations, comboKey, skuProblem, suggestSku, typedSku } from "./sku";

describe("suggestSku", () => {
  it("joins prefix, size and colour in capitals", () => {
    expect(suggestSku("NRV-HAT", "M", "Tan")).toBe("NRV-HAT-M-TAN");
  });
  it("turns odd characters into single hyphens", () => {
    expect(suggestSku("NRV-BELT", "32 / 34", "Dark  Brown!")).toBe("NRV-BELT-32-34-DARK-BROWN");
  });
  it("leaves out a missing size or colour", () => {
    expect(suggestSku("NRV-WALLET", "", "")).toBe("NRV-WALLET");
    expect(suggestSku("NRV-HAT", "", "Tan")).toBe("NRV-HAT-TAN");
  });
  it("cuts the colour first, then the size, to fit 40", () => {
    const prefix = "ABCDEFGHIJKLMNOPQRST"; // 20 characters
    const out = suggestSku(prefix, "Medium", "Chocolate brown with a golden buckle");
    expect(out).toBe("ABCDEFGHIJKLMNOPQRST-MEDIUM-CHOCOLATE-BR");
    expect(out).toHaveLength(40);
    const tight = suggestSku(prefix, "Medium size really long", "x".repeat(30));
    expect(tight!.length).toBeLessThanOrEqual(40);
    expect(tight!.startsWith(prefix)).toBe(true);
  });
  it("gives nothing without a prefix", () => {
    expect(suggestSku("", "M", "Tan")).toBeNull();
  });
});

describe("combinations", () => {
  it("is sizes then colours", () => {
    expect(combinations(["S", "M"], ["Tan", "Black"]).map(comboKey)).toEqual(["S|Tan", "S|Black", "M|Tan", "M|Black"]);
  });
  it("handles one option only and neither", () => {
    expect(combinations(["S"], []).map(comboKey)).toEqual(["S|"]);
    expect(combinations([], ["Tan"]).map(comboKey)).toEqual(["|Tan"]);
    expect(combinations([], [])).toEqual([{ size: "", colour: "" }]);
  });
});

describe("skuProblem", () => {
  it("names each problem", () => {
    expect(skuProblem("", [])).toBe("Enter a SKU.");
    expect(skuProblem("a", [])).toContain("capital letters");
    expect(skuProblem("A".repeat(41), [])).toContain("40");
    expect(skuProblem("NRV-HAT", ["nrv-hat"])).toContain("already has");
    expect(skuProblem("NRV-HAT-M", ["NRV-HAT"])).toBeNull();
  });
  it("cleans what is typed", () => {
    expect(typedSku("nrv hat_m-1")).toBe("NRVHATM-1");
  });
});
