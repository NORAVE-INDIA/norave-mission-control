import { describe, expect, it } from "vitest";

import type { Card } from "@/features/board/api/board";
import type { Standing } from "@/features/finance/api/expenses";
import type { NewsFeed, NewsItem } from "@/features/news/api/schemas";

import { myCards, navItemFor, newsLines, newsWords, partnerFigures } from "./needs-you";

const item = (tab: string, loud: boolean, key: string): NewsItem => ({ kind: "k", key, tab, row: key, part: "", line: key, loud, at: "2026-12-07T10:00:00Z" });

describe("Needs you", () => {
  it("names a news tab by its menu item, the closest one for a page under it", () => {
    expect(navItemFor("/orders")?.title).toBe("Orders");
    expect(navItemFor("/invoices/gst-returns")?.href).toMatch(/^\/invoices/);
    expect(navItemFor("/nowhere")).toBeUndefined();
  });

  it("says what waits and what is only new", () => {
    expect(newsWords(5, 2)).toBe("New, 2 waiting on us");
    expect(newsWords(1, 0)).toBe("New");
    expect(newsWords(3, 3)).toBe("Waiting on us");
  });

  it("groups news by page, pages that wait on us first", () => {
    const feed: NewsFeed = { items: [item("/expenses", false, "a"), item("/orders", false, "b"), item("/orders", true, "c")], looked: {} };
    const lines = newsLines(feed);
    expect(lines.map((l) => [l.tab, l.mark.count, l.words])).toEqual([
      ["/orders", 2, "New, 1 waiting on us"],
      ["/expenses", 1, "New"],
    ]);
    expect(newsLines(undefined)).toEqual([]);
  });

  it("counts only this person's cards not yet done", () => {
    const card = (for_id: string, lane: Card["lane"], late: boolean) => ({ for_id, lane, late }) as Card;
    const cards = [card("me", "todo", true), card("me", "doing", false), card("me", "done", true), card("other", "todo", true)];
    expect(myCards(cards, "me")).toEqual({ open: 2, late: 1 });
    expect(myCards(cards.slice(1, 2), "me")).toEqual({ open: 1, late: 0 });
    expect(myCards([], "me")).toBeNull();
  });

  it("says who owes whom, only for this partner", () => {
    const s = {
      balances: [{ partner_id: "p1", me: true }, { partner_id: "p2", me: false }],
      payments: [
        { from_id: "p1", from_name: "Simran", to_id: "p2", to_name: "Harman", amount_paise: 120000 },
        { from_id: "p3", from_name: "Akash", to_id: "p1", to_name: "Simran", amount_paise: 50000 },
        { from_id: "p3", from_name: "Akash", to_id: "p2", to_name: "Harman", amount_paise: 1000 },
      ],
    } as unknown as Standing;
    expect(partnerFigures(s)).toEqual([
      { value: "₹1,200", text: "You owe Harman" },
      { value: "₹500", text: "Akash owes you" },
    ]);
    expect(partnerFigures({ ...s, balances: [] } as Standing)).toEqual([]);
    expect(partnerFigures(undefined)).toEqual([]);
  });
});
