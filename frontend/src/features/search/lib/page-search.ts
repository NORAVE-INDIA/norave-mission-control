import type { Permission } from "@/features/auth/api/schemas";
import type { NavGroup } from "@/components/shell/nav";

import { MIN_SCORE, fuzzyScore } from "./fuzzy";

/** One row of the search bar: a page, a part of a page or a record, with the rows nested under it. */
export type SearchRow = { id: string; title: string; subtitle: string; href: string; children: SearchRow[] };

/** A part of the page open now, read from the page itself, so its cards are found without being listed anywhere. */
export type HerePart = { id: string; title: string };

const MAX_PAGES = 6;

/**
 * Pages the person may open, and the cards inside them, matched to what was typed. Every menu item is found by
 * itself: a new page in the menu needs nothing else. Cards come from each item's parts and, for the page open now, from
 * the page itself.
 */
export function searchPages(q: string, nav: readonly NavGroup[], can: (p: Permission) => boolean, here?: { path: string; parts: HerePart[] }): SearchRow[] {
  const scored: { row: SearchRow; score: number; own: number }[] = [];
  for (const group of nav) {
    for (const item of group.items) {
      if (!item.href || (item.permission && !can(item.permission))) continue;
      const path = item.href.split("#")[0];
      const listed = (item.parts ?? []).filter((p) => !p.permission || can(p.permission)).map((p) => ({ ...p, keywords: p.keywords ?? [] }));
      const live = here && here.path === path ? here.parts.filter((p) => !listed.some((l) => l.id === p.id)).map((p) => ({ ...p, keywords: [] as string[], href: undefined as string | undefined })) : [];
      const children = [...listed, ...live]
        .map((p) => ({ p, score: fuzzyScore(q, [p.title, ...p.keywords]) }))
        .filter((x) => x.score >= MIN_SCORE)
        .sort((a, b) => b.score - a.score)
        .map(({ p }) => ({ id: `${item.href}#${p.id}`, title: p.title, subtitle: item.title, href: p.href ?? `${path}#${p.id}`, children: [] }));
      const own = fuzzyScore(q, [item.title, ...(item.keywords ?? [])]);
      if (own < MIN_SCORE && children.length === 0) continue;
      scored.push({
        row: { id: item.href, title: item.title, subtitle: group.label, href: item.href, children },
        score: Math.max(own, children.length ? 0.9 : 0),
        own,
      });
    }
  }
  // The same card reached by two menu items (Navigation is the Menu card of Site content) shows once, under the
  // better match.
  const seen = new Set<string>();
  const out: SearchRow[] = [];
  for (const { row, own } of scored.sort((a, b) => b.score - a.score)) {
    const children = row.children.filter((c) => !seen.has(c.href));
    if (seen.has(row.href) && children.length === 0) continue;
    if (row.children.length > 0 && children.length === 0 && own < MIN_SCORE) continue;
    seen.add(row.href);
    children.forEach((c) => seen.add(c.href));
    out.push({ ...row, children });
  }
  return out.slice(0, MAX_PAGES);
}

/**
 * Every row in the order the keyboard moves through them (each record, then the rows nested under it), and each row's
 * number in that order, worked out once so the lit row and the row Enter opens are always the same.
 */
export function keyboardOrder(groups: readonly { rows: readonly SearchRow[] }[]) {
  const flat: SearchRow[] = [];
  const places = groups.map((g) => g.rows.map((r) => ({ at: flat.push(r) - 1, children: r.children.map((c) => flat.push(c) - 1) })));
  return { flat, places };
}
