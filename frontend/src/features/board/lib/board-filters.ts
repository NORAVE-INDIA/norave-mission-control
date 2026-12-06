// Pure helpers for the board's toolbar: which cards show, in what order, and the rows per person. No React.
// After Velocity's board-filters (the same shape: options with counts built live from the cards on the board).

import type { Card, Lane } from "../api/board";

export type SortKey = "due" | "newest" | "alpha";
export type GroupBy = "none" | "person";

/** Stands in for cards for anyone, so they can be filtered and grouped too. */
export const ANYONE = "anyone";

export type BoardFilters = { q: string; forId: string; sort: SortKey; group: GroupBy };

/** One choice in the For menu, with how many cards carry it. */
export type PersonOption = { id: string; name: string; count: number };

/** The cards the toolbar keeps: matching the words (what or the note) and the For choice ("" everyone, "anyone" none set). */
export function filterCards(cards: Card[], f: Pick<BoardFilters, "q" | "forId">): Card[] {
  const q = f.q.trim().toLowerCase();
  return cards.filter((c) => {
    if (f.forId === ANYONE ? c.for_id !== "" : f.forId !== "" && c.for_id !== f.forId) return false;
    return q === "" || c.title.toLowerCase().includes(q) || c.note.toLowerCase().includes(q);
  });
}

/** Due first (the soonest on top, cards with no day after), newest moved first, or A to Z. */
export function sortCards(cards: Card[], sort: SortKey): Card[] {
  const out = [...cards];
  if (sort === "alpha") return out.sort((a, b) => a.title.localeCompare(b.title));
  if (sort === "newest") return out.sort((a, b) => b.moved_at.localeCompare(a.moved_at));
  return out.sort((a, b) => (a.due_on || "9999").localeCompare(b.due_on || "9999") || b.moved_at.localeCompare(a.moved_at));
}

/** Everyone a card is for on the board, with a count, the most cards first; cards for anyone last. */
export function personOptions(cards: Card[]): PersonOption[] {
  const by = new Map<string, PersonOption>();
  for (const c of cards) {
    const id = c.for_id || ANYONE;
    const o = by.get(id) ?? { id, name: c.for_name || "Anyone", count: 0 };
    o.count += 1;
    by.set(id, o);
  }
  return [...by.values()].sort((a, b) => (a.id === ANYONE ? 1 : b.id === ANYONE ? -1 : b.count - a.count || a.name.localeCompare(b.name)));
}

/** Done cards older than this fold under "Done before". */
export const FOLD_DAYS = 30;

/** Cards per column, Done split into the recent ones and those folded away. */
export function lanesOf(cards: Card[], sort: SortKey, now: number): Record<Lane, { cards: Card[]; older: Card[] }> {
  const cut = now - FOLD_DAYS * 86_400_000;
  const by: Record<Lane, { cards: Card[]; older: Card[] }> = { todo: { cards: [], older: [] }, doing: { cards: [], older: [] }, done: { cards: [], older: [] } };
  for (const c of sortCards(cards, sort)) {
    if (c.lane === "done" && Date.parse(c.moved_at) < cut) by.done.older.push(c);
    else by[c.lane].cards.push(c);
  }
  return by;
}
