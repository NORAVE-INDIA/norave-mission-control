/** Suggesting and checking SKUs while the person is still choosing, before the server is asked. */

export const SKU_MAX = 40;
const SKU_FORMAT = /^[A-Z0-9][A-Z0-9-]{1,39}$/;

export type Combo = { size: string; colour: string };

/** The key the server uses for a combination in the `skus` map, for example "M|Tan". A missing part is empty. */
export function comboKey(c: Combo): string {
  return `${c.size}|${c.colour}`;
}

const clean = (s: string) =>
  s
    .toUpperCase()
    .replace(/[^A-Z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "");

/** `<prefix>-<SIZE>-<COLOUR>`, capital letters, odd characters turned into single hyphens, at most 40. Too long: the colour is cut first, then the size. null when it still does not fit or there is no prefix. */
export function suggestSku(prefix: string, size: string, colour: string): string | null {
  const parts = [clean(prefix), clean(size), clean(colour)];
  const joined = () => parts.filter(Boolean).join("-");
  for (const i of [2, 1]) {
    while (joined().length > SKU_MAX && parts[i].length > 0) parts[i] = parts[i].slice(0, -1).replace(/-+$/, "");
  }
  const sku = joined();
  return parts[0] !== "" && SKU_FORMAT.test(sku) ? sku : null;
}

/** Every size and colour pairing, sizes first. With neither there is one plain variant (a wallet). */
export function combinations(sizes: readonly string[], colours: readonly string[]): Combo[] {
  if (sizes.length === 0 && colours.length === 0) return [{ size: "", colour: "" }];
  if (colours.length === 0) return sizes.map((size) => ({ size, colour: "" }));
  if (sizes.length === 0) return colours.map((colour) => ({ size: "", colour }));
  return sizes.flatMap((size) => colours.map((colour) => ({ size, colour })));
}

/** A plain problem with one SKU in the preview, or null. `others` are the other SKUs in the same preview and the ones already used by this product. */
export function skuProblem(sku: string, others: readonly string[]): string | null {
  if (sku.trim() === "") return "Enter a SKU.";
  if (!SKU_FORMAT.test(sku)) return `Use capital letters, numbers and hyphens, up to ${SKU_MAX} characters.`;
  if (others.some((o) => o.toUpperCase() === sku.toUpperCase())) return "Another variant already has this SKU.";
  return null;
}

/** What the person typed in a SKU box: upper case, and only the characters a SKU allows. */
export function typedSku(raw: string): string {
  return raw.toUpperCase().replace(/[^A-Z0-9-]/g, "");
}
