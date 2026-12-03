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

/** Adds one piece of the found size: a new size goes to the top, one seen before moves up with its count. */
export function addPiece(list: readonly Counted[], b: BarcodeLookup): Counted[] {
  const had = list.find((c) => c.variantId === b.variant_id);
  const next: Counted = had
    ? { ...had, count: Math.min(MAX_PER_SIZE, had.count + 1) }
    : { variantId: b.variant_id, productId: b.product_id, product: b.product_name, size: [b.size, b.colour].filter(Boolean).join(" ") || "One size", sku: b.sku, count: 1 };
  return [next, ...list.filter((c) => c.variantId !== b.variant_id)];
}

/** Sets a size's count by hand (0 takes it off the list). */
export function setCount(list: readonly Counted[], variantId: string, count: number): Counted[] {
  const n = Math.max(0, Math.min(MAX_PER_SIZE, Math.round(Number.isFinite(count) ? count : 0)));
  return n === 0 ? list.filter((c) => c.variantId !== variantId) : list.map((c) => (c.variantId === variantId ? { ...c, count: n } : c));
}

export function totalPieces(list: readonly Counted[]): number {
  return list.reduce((n, c) => n + c.count, 0);
}
