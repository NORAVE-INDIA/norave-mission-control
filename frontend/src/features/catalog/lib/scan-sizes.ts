/**
 * Scan sizes in order (S17a): each good read fills the next size with no barcode, top to bottom. Pure, so it is
 * tested without a camera. Nothing here saves; Save barcodes sends every read in one go.
 */

export type ScanSize = { id: string; name: string };
export type ScanRead = { id: string; name: string; code: string };

/** The size the next read fills, or null when every size has one. */
export function nextSize(sizes: readonly ScanSize[], reads: readonly ScanRead[]): ScanSize | null {
  return sizes.find((s) => !reads.some((r) => r.id === s.id)) ?? null;
}

export type ReadOutcome = { reads: ScanRead[]; said: string; filled: boolean };

/**
 * Adds one read. A code already read for another size is refused with its name (a maker sometimes prints one code
 * for a whole style), and a read after the last size changes nothing.
 */
export function addRead(sizes: readonly ScanSize[], reads: readonly ScanRead[], code: string): ReadOutcome {
  const twice = reads.find((r) => r.code === code);
  if (twice) return { reads: [...reads], said: `This barcode was just read for ${twice.name}. Each size needs its own.`, filled: false };
  const size = nextSize(sizes, reads);
  if (!size) return { reads: [...reads], said: "Every size has a barcode now. Save them.", filled: false };
  return { reads: [...reads, { ...size, code }], said: `${size.name}: ${code}`, filled: true };
}
