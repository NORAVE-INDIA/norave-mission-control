import type { DiffChange, DiffImage } from "../api/schemas";

/** Shows any value a diff can carry as plain text. */
export function textOf(v: unknown): string {
  if (v === null || v === undefined) return "";
  if (typeof v === "string") return v;
  if (typeof v === "number" || typeof v === "boolean") return String(v);
  return JSON.stringify(v);
}

/** The items of a list, whether it came as a list or as text with one item a line (the menu, the pages). */
export function listItems(v: unknown): string[] {
  if (typeof v === "string") return v.split("\n").filter((l) => l.trim() !== "");
  return Array.isArray(v) ? v.map(textOf) : [];
}

/**
 * The items a list gained and lost, matched by their text and counting repeats, so adding one page to a list of nine
 * shows that one page and not all nine struck out. Neither gained nor lost means only the order changed.
 */
export function listChanges(before: unknown, after: unknown): { added: string[]; removed: string[] } {
  const left = listItems(before);
  const now = listItems(after);
  const added = now.filter((t) => {
    const i = left.indexOf(t);
    if (i < 0) return true;
    left.splice(i, 1);
    return false;
  });
  return { added, removed: left };
}

/** The first `max` characters, cut at a space where there is one, with three dots. */
export function shortText(s: string, max: number): string {
  if (s.length <= max) return s;
  const cut = s.slice(0, max);
  const space = cut.lastIndexOf(" ");
  return `${(space > max * 0.6 ? cut.slice(0, space) : cut).trimEnd()}...`;
}

function images(v: unknown): DiffImage[] {
  if (!Array.isArray(v)) return [];
  return v.filter((i): i is DiffImage => !!i && typeof i === "object" && typeof (i as DiffImage).asset_id === "string");
}

/**
 * Added, removed and moved pictures of one image change. The server's own lists (images) are used when it
 * sends them, otherwise they are worked out from the before and after lists.
 */
export function imageChanges(c: DiffChange): { added: DiffImage[]; removed: DiffImage[]; moved: DiffImage[] } {
  if (c.images) return { added: c.images.added ?? [], removed: c.images.removed ?? [], moved: c.images.moved ?? [] };
  const before = images(c.before);
  const after = images(c.after);
  const was = new Map(before.map((i, n) => [i.asset_id, n]));
  const now = new Map(after.map((i, n) => [i.asset_id, n]));
  return {
    added: after.filter((i) => !was.has(i.asset_id)),
    removed: before.filter((i) => !now.has(i.asset_id)),
    moved: after.filter((i, n) => was.has(i.asset_id) && was.get(i.asset_id) !== n),
  };
}
