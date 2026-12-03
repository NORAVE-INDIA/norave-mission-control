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

const CHOICE_KEY = "norave.labels.choice";
const SHEETS = ["a4", "roll"] as const;
const SHOWS = ["full", "code", "bars"] as const;
export type LabelChoice = { sheet: (typeof SHEETS)[number]; show: (typeof SHOWS)[number] };

/**
 * The sheet and sticker layout last printed on this device (Phase 1, 1-4): a label printer sits beside one computer and
 * A4 sheets beside another, so each device opens Print labels on what it used last. A4 and the full label to start.
 */
export function rememberedLabelChoice(): LabelChoice {
  const start: LabelChoice = { sheet: "a4", show: "full" };
  try {
    const saved = JSON.parse(localStorage.getItem(CHOICE_KEY) ?? "null") as Partial<LabelChoice> | null;
    return {
      sheet: SHEETS.find((s) => s === saved?.sheet) ?? start.sheet,
      show: SHOWS.find((s) => s === saved?.show) ?? start.show,
    };
  } catch {
    return start;
  }
}

export function rememberLabelChoice(choice: LabelChoice) {
  try {
    localStorage.setItem(CHOICE_KEY, JSON.stringify(choice));
  } catch {
    // A private window keeps nothing; the choice simply lasts this visit.
  }
}
