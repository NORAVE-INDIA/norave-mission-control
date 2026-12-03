import { markdownError } from "@/lib/markdown";

import type { Site } from "../api/schemas";

/**
 * The checkout words (checkout redesign): the line under the Checkout title, the three reassurances beside Pay (a
 * title and a line each), the line under Pay and the closing line under the order. Empty means the store's own words. The same limits as
 * the server; errors are keyed by the server's field names.
 */

export const CHECKOUT_LEDE_MAX = 200;
export const CHECKOUT_TITLE_MAX = 40;
export const CHECKOUT_LINE_MAX = 160;
export const CHECKOUT_CLOSING_MAX = 120;

export const CHECKOUT_DEFAULTS = {
  lede: "Three short steps, then your pieces are reserved in your name.",
  note1_title: "Paid in full, safely",
  note1_line: "Your card details never touch our site.",
  note2_title: "Complimentary delivery",
  note2_line: "Packed by hand and sent to your door. [How delivery works](/pages/shipping)",
  note3_title: "Full refund",
  note3_line: "Cancel any time until your order leaves us. [How refunds work](/pages/refunds)",
  pay_line: "UPI, cards and netbanking, secured by Razorpay.",
  closing: "Made in small batches. Each piece is numbered.",
} as const;

export type CheckoutKey = keyof typeof CHECKOUT_DEFAULTS;
export type CheckoutValues = Record<CheckoutKey, string>;
export type CheckoutErrors = Record<string, string>;

const KEYS = Object.keys(CHECKOUT_DEFAULTS) as CheckoutKey[];
/** The parts written as Markdown; the rest are plain text. */
const MARKDOWN: ReadonlySet<CheckoutKey> = new Set(["lede", "note1_line", "note2_line", "note3_line"]);

export function checkoutMax(k: CheckoutKey): number {
  if (k === "lede") return CHECKOUT_LEDE_MAX;
  if (k === "closing" || k === "pay_line") return CHECKOUT_CLOSING_MAX;
  return k.endsWith("_title") ? CHECKOUT_TITLE_MAX : CHECKOUT_LINE_MAX;
}

export function isCheckoutMarkdown(k: CheckoutKey): boolean {
  return MARKDOWN.has(k);
}

export function toCheckoutForm(site: Site): CheckoutValues {
  return Object.fromEntries(KEYS.map((k) => [k, site.checkout[k]])) as CheckoutValues;
}

export function sameCheckout(a: CheckoutValues, b: CheckoutValues): boolean {
  return KEYS.every((k) => a[k].trim() === b[k].trim());
}

const CONTROL = /[\u0000-\u001f\u007f]/;

export function validateCheckout(v: CheckoutValues): CheckoutErrors {
  const e: CheckoutErrors = {};
  for (const k of KEYS) {
    const text = v[k].trim();
    const max = checkoutMax(k);
    if (CONTROL.test(v[k])) e[`checkout.${k}`] = "Remove the special characters.";
    else if (!text) continue;
    else if (MARKDOWN.has(k)) {
      const msg = markdownError(text, "text", "line", max);
      if (msg) e[`checkout.${k}`] = msg;
    } else if (text.length > max) e[`checkout.${k}`] = `Use ${max} letters or fewer.`;
  }
  return e;
}

/** The checkout part of the draft save. */
export function toCheckoutBody(v: CheckoutValues): CheckoutValues {
  return Object.fromEntries(KEYS.map((k) => [k, v[k].trim()])) as CheckoutValues;
}
