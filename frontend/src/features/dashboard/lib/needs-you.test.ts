import { describe, expect, it } from "vitest";

import type { Card } from "@/features/board/api/board";
import type { Standing } from "@/features/finance/api/expenses";
import type { NewsFeed, NewsItem } from "@/features/news/api/schemas";

import { cardsText, navItemFor, newsLines, newsText, partnerLines } from "./needs-you";

const item = (tab: string, loud: boolean, key: string): NewsItem => ({ kind: "k", key, tab, row: key, part: "", line: key, loud, at: "2026-12-07T10:00:00Z" });

describe("Needs you", () => {
  it("names a news tab by its menu item, the closest one for a page under it", () => {
    expect(navItemFor("/orders")?.title).toBe("Orders");
    expect(navItemFor("/invoices/gst-returns")?.href).toMatch(/^\/invoices/);
    expect(navItemFor("/nowhere")).toBeUndefined();
  });

  it("says what waits and what is only new", () => {
    expect(newsText(5, 2)).toBe("5 new, 2 waiting on us");
    expect(newsText(1, 0)).toBe("1 new");
    expect(newsText(3, 3)).toBe("3 waiting on us");
  });

  it("groups news by page, pages that wait on us first", () => {
    const feed: NewsFeed = { items: [item("/expenses", false, "a"), item("/orders", false, "b"), item("/orders", true, "c")], looked: {} };
    const lines = newsLines(feed);
    expect(lines.map((l) => [l.tab, l.text])).toEqual([
      ["/orders", "2 new, 1 waiting on us"],
      ["/expenses", "1 new"],
    ]);
    expect(newsLines(undefined)).toEqual([]);
  });

  it("counts only this person's cards not yet done", () => {
    const card = (for_id: string, lane: Card["lane"], late: boolean) => ({ for_id, lane, late }) as Card;
    const cards = [card("me", "todo", true), card("me", "doing", false), card("me", "done", true), card("other", "todo", true)];
    expect(cardsText(cards, "me")).toBe("2 open, 1 late");
    expect(cardsText(cards.slice(1, 2), "me")).toBe("1 open");
    expect(cardsText([], "me")).toBeNull();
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
    expect(partnerLines(s)).toEqual(["You owe Harman ₹1,200", "Akash owes you ₹500"]);
    expect(partnerLines({ ...s, balances: [] } as Standing)).toEqual([]);
    expect(partnerLines(undefined)).toEqual([]);
  });
});
