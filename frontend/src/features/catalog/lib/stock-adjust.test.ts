import { describe, expect, it } from "vitest";

import { adjustFormSchema, noteRequired, reasonFor, resultingStock } from "./stock-adjust";

const problems = (v: Record<string, string>) => {
  const r = adjustFormSchema.safeParse({ mode: "add", quantity: "5", reason: "restock", note: "", ...v });
  return r.success ? {} : Object.fromEntries(r.error.issues.map((i) => [String(i.path[0]), i.message]));
};

describe("stock adjust", () => {
  it("works out the result for each mode", () => {
    expect(resultingStock("add", 20, 5)).toBe(25);
    expect(resultingStock("remove", 2, 5)).toBe(3);
    expect(resultingStock("remove", 9, 5)).toBe(-4);
    expect(resultingStock("set", 0, 5)).toBe(0);
    expect(resultingStock("add", null, 5)).toBeNull();
  });
  it("restock only for add", () => {
    expect(reasonFor("add", "restock")).toBe("restock");
    expect(reasonFor("remove", "restock")).toBe("adjustment");
    expect(reasonFor("set", "restock")).toBe("adjustment");
  });
  it("asks for a note except for add with restock", () => {
    expect(noteRequired("add", "restock")).toBe(false);
    expect(noteRequired("add", "adjustment")).toBe(true);
    expect(noteRequired("remove", "adjustment")).toBe(true);
  });
  it("checks quantity and note", () => {
    expect(problems({})).toEqual({});
    expect(problems({ quantity: "0" }).quantity).toBeDefined();
    expect(problems({ mode: "set", quantity: "0", note: "Counted" })).toEqual({});
    expect(problems({ quantity: "1.5" }).quantity).toBeDefined();
    expect(problems({ quantity: "100001" }).quantity).toBeDefined();
    expect(problems({ mode: "remove", note: "" }).note).toBeDefined();
    expect(problems({ mode: "remove", note: "ab" }).note).toBeDefined();
    expect(problems({ mode: "remove", note: "Damaged" })).toEqual({});
    expect(problems({ note: "x".repeat(201) }).note).toBeDefined();
  });
});
