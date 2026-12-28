import { formatDateIst } from "@/lib/format";
import { formatPaise } from "@/lib/money";

import type { CodeTarget, DiscountCode } from "../api/discounts";

type CodeBits = Pick<DiscountCode, "kind" | "value">;

/** "15% off" or "₹200 off"; a code with its own saving on each product says so. */
export function codeGives(c: CodeBits & Partial<Pick<DiscountCode, "applies_to">>): string {
  if (c.applies_to === "each") return "Its own saving on each";
  return c.kind === "percent" ? `${c.value}% off` : `${formatPaise(c.value * 100)} off`;
}

/** One product's own saving: "10% off" or "₹300 off each piece". */
export function savingWords(t: Pick<CodeTarget, "kind" | "value">): string {
  return t.kind === "percent" ? `${t.value ?? 0}% off` : `${formatPaise((t.value ?? 0) * 100)} off each piece`;
}

/** What one piece costs with its own saving: whole rupees off, never below ₹1, as the store works it out. */
export function priceWithSaving(t: Pick<CodeTarget, "kind" | "value">, pricePaise: number): number {
  return priceWithCode({ kind: t.kind ?? "percent", value: t.value ?? 0 }, pricePaise);
}

/** Who a code is kept for, in words: "" for everyone. A role that may not see People reads only that it is kept. */
export function codeFor(c: Pick<DiscountCode, "for_person">): string {
  const p = c.for_person;
  if (!p) return "";
  if (p.hidden) return "Kept for one shopper";
  if (p.gone) return "Kept for a shopper no longer in People";
  return `Only for ${p.name || p.email}`;
}

/** Who a code is for, as the list says it, and whether the bag shows it: "New shoppers, shown in the bag". */
export function codeWho(c: Pick<DiscountCode, "for_person" | "first_order_only" | "offered" | "batch_size">): string {
  if (c.for_person) return codeFor(c);
  if (c.batch_size) return c.first_order_only ? "One each, for new shoppers" : "One code each";
  return `${c.first_order_only ? "New shoppers" : "Everyone"}${c.offered ? ", shown in the bag" : ""}`;
}

/** "Every product", "3 products and sizes", or "4 products" for a code with its own saving on each. */
export function codeCovers(c: Pick<DiscountCode, "applies_to" | "target_count">): string {
  if (c.applies_to === "all") return "Every product";
  if (c.applies_to === "each") return c.target_count === 1 ? "1 product" : `${c.target_count} products`;
  return c.target_count === 1 ? "1 product or size" : `${c.target_count} products and sizes`;
}

/** "Up to 100 uses, 1 for each person" or "No limit, 2 for each person". */
export function codeLimits(c: Pick<DiscountCode, "max_uses" | "max_per_person"> & Partial<Pick<DiscountCode, "batch_size">>): string {
  if (c.batch_size) return `A batch of ${c.batch_size} codes, ${c.max_uses === null ? "no limit" : `up to ${c.max_uses}`} for each code`;
  return `${c.max_uses === null ? "No limit" : `Up to ${c.max_uses} uses`}, ${c.max_per_person} for each person`;
}

/** How often a code was used (paid orders, not cancelled or refunded), against its limit when it has one. */
export function codeUses(c: Pick<DiscountCode, "uses" | "max_uses"> & Partial<Pick<DiscountCode, "batch_size" | "codes_used">>): string {
  if (c.batch_size) return `${c.codes_used ?? 0} of ${c.batch_size} codes used`;
  if (c.uses === 0) return c.max_uses === null ? "Not used yet" : `Not used yet, ${c.max_uses} allowed`;
  const times = c.uses === 1 ? "once" : `${c.uses} times`;
  return c.max_uses === null ? `Used ${times}` : `Used ${c.uses} of ${c.max_uses}`;
}

/** One creator with their codes, however their name was typed on each, and what the codes brought in. */
export type Creator = { name: string; codes: DiscountCode[]; uses: number; salesPaise: number | null };

/** The creators named on codes, most used first; sales only when the list carries money (roles that see it). */
export function creatorsOf(codes: DiscountCode[]): Creator[] {
  const by = new Map<string, Creator>();
  for (const c of codes) {
    const name = c.creator.trim();
    if (!name) continue;
    const key = name.toLowerCase();
    const row = by.get(key) ?? { name, codes: [], uses: 0, salesPaise: null };
    row.codes.push(c);
    row.uses += c.uses;
    if (typeof c.sales_paise === "number") row.salesPaise = (row.salesPaise ?? 0) + c.sales_paise;
    by.set(key, row);
  }
  return [...by.values()].sort((a, b) => b.uses - a.uses || a.name.localeCompare(b.name));
}

/** Where a code stands now: off, not started, ended or on. */
export function codeState(c: Pick<DiscountCode, "active" | "starts_at" | "ends_at">, now: Date): { label: string; on: boolean; kind: "off" | "soon" | "ended" | "on" } {
  if (!c.active) return { label: "Off", on: false, kind: "off" };
  if (c.starts_at && new Date(c.starts_at) > now) return { label: `Starts ${formatDateIst(new Date(c.starts_at))}`, on: false, kind: "soon" };
  if (c.ends_at && new Date(c.ends_at) <= now) return { label: `Ended ${formatDateIst(new Date(c.ends_at))}`, on: false, kind: "ended" };
  return { label: c.ends_at ? `On until ${formatDateIst(new Date(c.ends_at))}` : "On", on: true, kind: "on" };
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

/** The Discounts page's note after a save that kept a code for a shopper, naming the code and the shopper so it reads on its own. */
export function mailWords(c: Pick<DiscountCode, "code" | "for_person" | "emailed_to" | "email_problem">): string {
  const who = c.for_person?.name || c.for_person?.email || "them";
  if (c.email_problem) return `${c.code} is saved, but the email to ${who} did not go. Let them know yourself.`;
  return `${c.code} is emailed to ${who} at ${c.emailed_to}, so they know it is waiting for them.`;
}
