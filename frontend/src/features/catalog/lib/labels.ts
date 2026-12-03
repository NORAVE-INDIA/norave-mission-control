/**
 * Barcode labels (S17c): how many stickers each size starts with, what a print adds up to, and whether a scanned
 * sticker is one just printed. Pure, so it is tested without a printer.
 */

export const STICKERS_PER_A4 = 65;
export const MAX_COPIES = 500;
export const MAX_STICKERS = 1000;

/** A size starts with one sticker per piece on hand, at least one. */
export function startCopies(stockOnHand: number): number {
  return Math.min(MAX_COPIES, Math.max(1, stockOnHand));
}

/** Keeps a typed or stepped count between 0 (leave this size out) and the most one size may print. */
export function clampCopies(n: number): number {
  if (!Number.isFinite(n)) return 0;
  return Math.min(MAX_COPIES, Math.max(0, Math.round(n)));
}

/** How many A4 sheets a print needs when it starts at sticker `startAt` (1 to 65) of the first one. */
export function sheetsFor(total: number, startAt: number): number {
  if (total <= 0) return 0;
  return Math.ceil((total + startAt - 1) / STICKERS_PER_A4);
}

export type PrintedSize = { name: string; code: string };

/** What a scanned sticker says: which size it is, or that it is not one of those just printed. */
export function checkSticker(code: string, printed: readonly PrintedSize[]): { ok: boolean; said: string } {
  const hit = printed.find((p) => p.code === code);
  if (hit) return { ok: true, said: `Reads as ${hit.name}. The labels are good.` };
  return { ok: false, said: `This sticker reads ${code}, which is not one of the sizes just printed. Check the sheet before sticking them on.` };
}
