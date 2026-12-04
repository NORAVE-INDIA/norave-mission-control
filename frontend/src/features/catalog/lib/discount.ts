import { formatDateIst } from "@/lib/format";
import { formatPaise } from "@/lib/money";

import type { DiscountCode } from "../api/discounts";

type CodeBits = Pick<DiscountCode, "kind" | "value">;

/** "15% off" or "₹200 off". */
export function codeGives(c: CodeBits): string {
  return c.kind === "percent" ? `${c.value}% off` : `${formatPaise(c.value * 100)} off`;
}

/** "Every product" or "3 products and sizes". */
export function codeCovers(c: Pick<DiscountCode, "applies_to" | "target_count">): string {
  if (c.applies_to === "all") return "Every product";
  return c.target_count === 1 ? "1 product or size" : `${c.target_count} products and sizes`;
}

/** "Up to 100 uses, 1 for each person" or "No limit, 2 for each person". */
export function codeLimits(c: Pick<DiscountCode, "max_uses" | "max_per_person">): string {
  return `${c.max_uses === null ? "No limit" : `Up to ${c.max_uses} uses`}, ${c.max_per_person} for each person`;
}

/** Where a code stands now: off, not started, ended or on. */
export function codeState(c: Pick<DiscountCode, "active" | "starts_at" | "ends_at">, now: Date): { label: string; on: boolean } {
  if (!c.active) return { label: "Off", on: false };
  if (c.starts_at && new Date(c.starts_at) > now) return { label: `Starts ${formatDateIst(new Date(c.starts_at))}`, on: false };
  if (c.ends_at && new Date(c.ends_at) <= now) return { label: `Ended ${formatDateIst(new Date(c.ends_at))}`, on: false };
  return { label: c.ends_at ? `On until ${formatDateIst(new Date(c.ends_at))}` : "On", on: true };
}

/**
 * What one piece costs with the code, as the store works it out (7b1): the saving in whole rupees, never below ₹1 a
 * piece. A flat code comes off the order once, so on one piece it is the whole amount.
 */
export function priceWithCode(c: CodeBits, pricePaise: number): number {
  const saving = c.kind === "percent" ? Math.floor((pricePaise * c.value) / 100 / 100) * 100 : c.value * 100;
  return Math.max(100, pricePaise - saving);
}

/** "A ₹2,499 piece becomes ₹2,125." */
export function exampleLine(c: CodeBits, pricePaise: number, name = "piece"): string {
  return `A ${formatPaise(pricePaise)} ${name} becomes ${formatPaise(priceWithCode(c, pricePaise))}.`;
}
