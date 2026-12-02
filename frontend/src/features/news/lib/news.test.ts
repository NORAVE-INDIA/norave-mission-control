import { describe, expect, it } from "vitest";

import type { NewsFeed, NewsItem } from "../api/schemas";
import { dotLabel, partItems, rowMark, tabMarks } from "./news";

const item = (over: Partial<NewsItem>): NewsItem => ({
  kind: "order_paid",
  key: "k1",
  tab: "/orders",
  row: "o1",
  part: "",
  line: "New order NRV-1001",
  loud: false,
  at: "2026-12-02T10:00:00Z",
  ...over,
});

describe("Blinking Dot grouping", () => {
  const feed: NewsFeed = {
    items: [
      item({ kind: "cancel_requested", key: "r1", part: "cancel-request", line: "Request to cancel NRV-1001", loud: true, at: "2026-12-02T11:00:00Z" }),
      item({}),
      item({ key: "k2", row: "o2", line: "New order NRV-1002", at: "2026-12-02T09:00:00Z" }),
      item({ kind: "ticket_opened", key: "t1", tab: "/complaints", row: "t1", part: "messages", line: "Help asked, T-1001 on NRV-1001", loud: true }),
    ],
    looked: { "/orders": "2026-12-02T10:30:00Z" },
  };

  it("marks each tab with its count, loudness and blinking until looked at after the newest", () => {
    const tabs = tabMarks(feed);
    expect([...tabs.keys()]).toEqual(["/orders", "/complaints"]);
    // Orders was looked at 10:30, but the request came at 11:00, so it still blinks.
    expect(tabs.get("/orders")).toMatchObject({ count: 3, loud: true, blinking: true });
    expect(tabs.get("/complaints")).toMatchObject({ count: 1, loud: true, blinking: true });
  });

  it("stays steady once the list was looked at after everything on it", () => {
    const later = { ...feed, looked: { "/orders": "2026-12-02T12:00:00Z" } };
    expect(tabMarks(later).get("/orders")?.blinking).toBe(false);
    expect(rowMark(later, "/orders", "o1")).toMatchObject({ count: 2, loud: true, blinking: false });
  });

  it("finds a row's and a part's news, and nothing elsewhere", () => {
    expect(rowMark(feed, "/orders", "o2").count).toBe(1);
    expect(rowMark(feed, "/orders", "nope").count).toBe(0);
    expect(partItems(feed, "o1", "cancel-request").map((i) => i.key)).toEqual(["r1"]);
    expect(partItems(feed, "o1", "").map((i) => i.key)).toEqual(["k1"]);
    expect(partItems(undefined, "o1", "")).toEqual([]);
  });

  it("says the first line, how many more, and when it waits on us", () => {
    expect(dotLabel(rowMark(feed, "/orders", "o1"))).toBe("New: Request to cancel NRV-1001, and 1 more, waiting on us");
    expect(dotLabel(rowMark(feed, "/orders", "o2"))).toBe("New: New order NRV-1002");
    expect(dotLabel(rowMark(feed, "/orders", "nope"))).toBe("");
  });
});
