import { describe, expect, it } from "vitest";

import type { CodeTarget } from "../api/discounts";
import { codeText, draftBody, BLANK, MAX, sameForAll, setEach, toggleEach, toggleTarget, whole, whoPatch } from "./discount-draft";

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

describe("who a code is for", () => {
  it("is for a first order, once, and shown in the bag when it is for new shoppers", () => {
    expect({ ...BLANK, max_per_person: 3, ...whoPatch("new", "anyone") }).toMatchObject({ first_order_only: true, offered: true, max_per_person: 1, for_person: null, batch_size: null });
  });
  it("is never shown in the bag by itself for anyone else", () => {
    const fresh = { ...BLANK, ...whoPatch("new", "anyone") };
    for (const w of ["anyone", "one", "batch"] as const) expect({ ...fresh, ...whoPatch(w, "new") }).toMatchObject({ first_order_only: false, offered: false });
  });
  it("gives a batch one use for each code, and takes that off again", () => {
    expect(whoPatch("batch", "new")).toMatchObject({ batch_size: 50, max_uses: 1 });
    expect(whoPatch("anyone", "batch")).toMatchObject({ batch_size: null, max_uses: null });
    expect(whoPatch("new", "anyone")).not.toHaveProperty("max_uses");
  });
});

describe("the product board", () => {
  const hat = { product_id: "hat", product_name: "Hat" };
  const belt = { product_id: "belt", product_name: "Belt" };
  it("puts a tapped product on with the last saving, and takes it off on a second tap", () => {
    let ts = toggleEach([], hat, { kind: "flat", value: 300 });
    ts = toggleEach(ts, belt, { kind: "percent", value: 10 });
    expect(ts.map((t) => [t.product_id, t.variant_id, t.kind, t.value])).toEqual([["hat", "", "flat", 300], ["belt", "", "percent", 10]]);
    expect(toggleEach(ts, hat, { kind: "percent", value: 5 }).map((t) => t.product_id)).toEqual(["belt"]);
  });
  it("changes one product's saving, and a new kind starts at its usual amount", () => {
    const ts = toggleEach(toggleEach([], hat, { kind: "percent", value: 15 }), belt, { kind: "percent", value: 15 });
    expect(setEach(ts, "hat", { value: 20 })[0]).toMatchObject({ kind: "percent", value: 20 });
    expect(setEach(ts, "hat", { kind: "flat" })[0]).toMatchObject({ kind: "flat", value: 200 });
    expect(setEach(ts, "hat", { kind: "percent" })[0]).toMatchObject({ kind: "percent", value: 15 });
    expect(setEach(ts, "hat", { value: 20 })[1]).toMatchObject({ kind: "percent", value: 15 });
    expect(sameForAll(ts, { kind: "flat", value: 500 }).every((t) => t.kind === "flat" && t.value === 500)).toBe(true);
  });
  it("sends each product's saving only on a code with one on each", () => {
    const targets = toggleEach([], hat, { kind: "flat", value: 300 });
    expect(draftBody({ ...BLANK, code: "simran", applies_to: "each", targets }, null).targets).toEqual([{ product_id: "hat", variant_id: "", kind: "flat", value: 300 }]);
    expect(draftBody({ ...BLANK, code: "simran", applies_to: "chosen", targets }, null).targets).toEqual([{ product_id: "hat", variant_id: "" }]);
  });
});
