import { describe, expect, it } from "vitest";

import type { CodeTarget } from "../api/discounts";
import { codeText, MAX, toggleTarget, whole } from "./discount-draft";

const size = (v: string): CodeTarget => ({ product_id: "p1", variant_id: v, product_name: "Gift set", variant_label: v });
const all: CodeTarget = { product_id: "p1", variant_id: "", product_name: "Gift set", variant_label: "" };
const other: CodeTarget = { product_id: "p2", variant_id: "", product_name: "Belt", variant_label: "" };
const sizes = [size("s"), size("m"), size("l")];
const ids = (ts: CodeTarget[]) => ts.map((t) => `${t.product_id}:${t.variant_id}`);

describe("toggleTarget", () => {
  it("adds and takes off a single size, leaving other products alone", () => {
    const one = toggleTarget([other], size("m"), sizes);
    expect(ids(one)).toEqual(["p2:", "p1:m"]);
    expect(ids(toggleTarget(one, size("m"), sizes))).toEqual(["p2:"]);
  });

  it("the whole product replaces its single sizes, and a second tap takes it off", () => {
    const whole = toggleTarget([size("s"), size("m")], all, sizes);
    expect(ids(whole)).toEqual(["p1:"]);
    expect(toggleTarget(whole, all, sizes)).toEqual([]);
  });

  it("a size taken off a whole product leaves every other size on", () => {
    expect(ids(toggleTarget([all], size("m"), sizes))).toEqual(["p1:s", "p1:l"]);
  });
});

describe("typing a code and its numbers", () => {
  it("keeps a code in capitals with no space", () => {
    expect(codeText(" welcome 10\t")).toBe("WELCOME10");
  });

  it("stops a number at the most the server takes", () => {
    expect(whole("1000", MAX.percent)).toBe(100);
    expect(whole("99", MAX.percent)).toBe(99);
    expect(whole("", MAX.percent)).toBe(0);
    expect(whole("12a")).toBe(12);
  });
});
