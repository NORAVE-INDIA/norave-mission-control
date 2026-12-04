/**
 * Stock in by scanning (S17): each piece scanned adds one to its size's count, shown newest size first. Pure, so it is
 * tested without a camera. Nothing changes stock until Save.
 */

import type { BarcodeLookup } from "../api/schemas";

export type Counted = { variantId: string; productId: string; product: string; size: string; sku: string; count: number };

/** Why a found code cannot be counted, or "" when it can. */
export function cannotCount(b: BarcodeLookup): string {
  const what = `${b.product_name}, ${[b.size, b.colour].filter(Boolean).join(" ") || "its only size"}`;
  if (b.status === "retired") return `This is an old label for ${what}. Reprint its label, then scan the new one.`;
  if (b.product_deleted) return `This barcode is on ${what}, which is in the trash.`;
  if (b.variant_status !== "active") return `This barcode is on ${what}, a size that is archived.`;
  return "";
}

/** The most pieces of one size one Stock in takes, the same as the server. */
export const MAX_PER_SIZE = 1000;
/** A stock count may find many more pieces of a size than one delivery brings (the server's own limit). */
export const MAX_COUNTED = 100000;

/** Adds one piece of the found size: a new size goes to the top, one seen before moves up with its count. */
export function addPiece(list: readonly Counted[], b: BarcodeLookup, max = MAX_PER_SIZE): Counted[] {
  const had = list.find((c) => c.variantId === b.variant_id);
  const next: Counted = had
    ? { ...had, count: Math.min(max, had.count + 1) }
    : { variantId: b.variant_id, productId: b.product_id, product: b.product_name, size: [b.size, b.colour].filter(Boolean).join(" ") || "One size", sku: b.sku, count: 1 };
  return [next, ...list.filter((c) => c.variantId !== b.variant_id)];
}

/**
 * Sets a size's count by hand. In Stock in 0 takes it off the list; in a stock count (keepZero) 0 stays, because
 * "none on the shelf" is a count.
 */
export function setCount(list: readonly Counted[], variantId: string, count: number, keepZero = false, max = MAX_PER_SIZE): Counted[] {
  const n = Math.max(0, Math.min(max, Math.round(Number.isFinite(count) ? count : 0)));
  return n === 0 && !keepZero ? list.filter((c) => c.variantId !== variantId) : list.map((c) => (c.variantId === variantId ? { ...c, count: n } : c));
}

/** Adds a size with none on the shelf to a stock count (from the sizes the comparison found not scanned). */
export function addNone(list: readonly Counted[], size: Omit<Counted, "count">): Counted[] {
  return list.some((c) => c.variantId === size.variantId) ? [...list] : [...list, { ...size, count: 0 }];
}

export function totalPieces(list: readonly Counted[]): number {
  return list.reduce((n, c) => n + c.count, 0);
}
