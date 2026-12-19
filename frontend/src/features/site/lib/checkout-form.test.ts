import { describe, expect, it } from "vitest";

import { CHECKOUT_TITLE_MAX, sameCheckout, toCheckoutBody, validateCheckout, type CheckoutValues } from "./checkout-form";

const KEYS = ["lede", "note1_title", "note1_line", "note2_title", "note2_line", "note3_title", "note3_line", "pay_line", "gift_line", "closing"];
const empty = Object.fromEntries(KEYS.map((k) => [k, ""])) as CheckoutValues;

describe("checkout words", () => {
  it("leaves every box empty for the store's own words", () => {
    expect(validateCheckout(empty)).toEqual({});
  });

  it("refuses a title that is too long and a link that runs code, keyed as the server keys them", () => {
    const e = validateCheckout({ ...empty, note2_title: "a".repeat(CHECKOUT_TITLE_MAX + 1), lede: "[x](javascript:alert(1))" });
    expect(e["checkout.note2_title"]).toContain(String(CHECKOUT_TITLE_MAX));
    expect(e["checkout.lede"]).toBeTruthy();
  });

  it("saves trimmed words and treats spaces as no change", () => {
    const typed = { ...empty, closing: "  Each piece is numbered.  " };
    expect(toCheckoutBody(typed).closing).toBe("Each piece is numbered.");
    expect(sameCheckout(typed, { ...empty, closing: "Each piece is numbered." })).toBe(true);
  });
});
