import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import { CHECKOUT_DEFAULTS, CHECKOUT_TITLE_MAX, sameCheckout, toCheckoutBody, validateCheckout, type CheckoutValues } from "./checkout-form";

const empty = Object.fromEntries(Object.keys(CHECKOUT_DEFAULTS).map((k) => [k, ""])) as CheckoutValues;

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

// The faint words in the checkout card are the store's own defaults, kept in the store's repo beside this one.
const STORE_WORDS = join(__dirname, "../../../../../../norave-store/frontend/src/lib/checkout-words.ts");

describe.skipIf(!existsSync(STORE_WORDS))("checkout defaults", () => {
  it("match the words the store shows when none are published", () => {
    const src = readFileSync(STORE_WORDS, "utf8");
    const store = Object.fromEntries([...src.matchAll(/^\s+(\w+): "(.*)",$/gm)].map((m) => [m[1], m[2]]));
    expect(store).toEqual(CHECKOUT_DEFAULTS);
  });
});
