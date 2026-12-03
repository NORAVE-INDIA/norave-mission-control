import { groupedBarcode } from "@/lib/barcode";

import type { Line } from "../api/schemas";

/** Pieces counted into the box, by order line. */
export type Counts = Record<string, number>;

export type ScanResult = { counts: Counts; said: string; ok: boolean };

const sizeOf = (l: Line) => [l.size, l.colour].filter(Boolean).join(" ") || "one size";

/**
 * One scan while packing (Phase 3): the piece counts on the first line of its size with room left. A size the order
 * does not have, one more piece than the order wants, or a piece whose batch has not arrived is refused in plain words
 * and nothing changes. A packing aid on the screen, not a lock on the server: Count by hand is there for a torn label.
 */
export function scanIntoBox(lines: Line[], counts: Counts, code: string): ScanResult {
  const mine = lines.filter((l) => l.barcode && (l.barcode === code || l.barcodes.includes(code)));
  if (mine.length === 0) {
    return { counts, ok: false, said: `${groupedBarcode(code)} is not in this order. Check the size before it goes in the box.` };
  }
  if (mine.every((l) => !l.arrived)) {
    return { counts, ok: false, said: `${mine[0].product_name}, ${sizeOf(mine[0])} waits for its batch to arrive, so it cannot be packed yet.` };
  }
  const open = mine.find((l) => l.arrived && (counts[l.id] ?? 0) < l.quantity);
  if (!open) {
    const l = mine[0];
    const all = mine.reduce((n, x) => n + x.quantity, 0);
    return { counts, ok: false, said: `${l.product_name}, ${sizeOf(l)}: ${all === 1 ? "the piece is" : `all ${all} pieces are`} already in the box.` };
  }
  const next = { ...counts, [open.id]: (counts[open.id] ?? 0) + 1 };
  return { counts: next, ok: true, said: `${open.product_name}, ${sizeOf(open)}: ${next[open.id]} of ${open.quantity} in the box.` };
}

/** True when a line has every piece in: by scanning, or ticked by hand. */
export function lineDone(l: Line, counts: Counts): boolean {
  return (counts[l.id] ?? 0) >= l.quantity;
}
