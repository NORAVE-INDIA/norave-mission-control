import { describe, expect, it } from "vitest";

import type { Card } from "../api/board";
import { ANYONE, filterCards, lanesOf, personOptions, sortCards } from "./board-filters";

const card = (over: Partial<Card>): Card => ({
  id: "c", title: "Card", note: "", lane: "todo", for_id: "", for_name: "", due_on: "", late: false, link: "", version: 1,
  created_by_name: "QA", created_at: "2026-12-01T00:00:00Z", updated_by_name: "QA", updated_at: "2026-12-01T00:00:00Z",
  moved_at: "2026-12-01T00:00:00Z", can_change: true, ...over,
});

const cards = [
  card({ id: "a", title: "Call the tannery", note: "ask about the 34s", for_id: "p1", for_name: "Harman", due_on: "2026-12-10", moved_at: "2026-12-02T00:00:00Z" }),
  card({ id: "b", title: "Shoot the boots", for_id: "p2", for_name: "Akash", due_on: "2026-12-08", moved_at: "2026-12-01T00:00:00Z" }),
  card({ id: "c", title: "Book a courier", for_id: "p1", for_name: "Harman", moved_at: "2026-12-05T00:00:00Z" }),
  card({ id: "d", title: "Anyone may take this", moved_at: "2026-12-04T00:00:00Z" }),
];

describe("board filters", () => {
  it("finds cards by a word in the title or the note, and by who they are for", () => {
    expect(filterCards(cards, { q: "34S", forId: "" }).map((c) => c.id)).toEqual(["a"]);
    expect(filterCards(cards, { q: "", forId: "p1" }).map((c) => c.id)).toEqual(["a", "c"]);
    expect(filterCards(cards, { q: "", forId: ANYONE }).map((c) => c.id)).toEqual(["d"]);
  });

  it("orders by due day (no day last), newest moved, or A to Z", () => {
    expect(sortCards(cards, "due").map((c) => c.id)).toEqual(["b", "a", "c", "d"]);
    expect(sortCards(cards, "newest").map((c) => c.id)).toEqual(["c", "d", "a", "b"]);
    expect(sortCards(cards, "alpha").map((c) => c.id)).toEqual(["d", "c", "a", "b"]);
  });

  it("lists people by how many cards they hold, with anyone last", () => {
    expect(personOptions(cards)).toEqual([
      { id: "p1", name: "Harman", count: 2 },
      { id: "p2", name: "Akash", count: 1 },
      { id: ANYONE, name: "Anyone", count: 1 },
    ]);
  });

  it("folds Done cards moved more than 30 days ago", () => {
    const now = Date.parse("2026-12-06T00:00:00Z");
    const done = [card({ id: "new", lane: "done", moved_at: "2026-12-01T00:00:00Z" }), card({ id: "old", lane: "done", moved_at: "2026-10-01T00:00:00Z" })];
    const lanes = lanesOf(done, "due", now);
    expect(lanes.done.cards.map((c) => c.id)).toEqual(["new"]);
    expect(lanes.done.older.map((c) => c.id)).toEqual(["old"]);
  });
});
