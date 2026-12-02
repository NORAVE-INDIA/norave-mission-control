import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { NewsFeed } from "../api/schemas";
import { NewsPart } from "./news-bits";

let data: NewsFeed | undefined;
vi.mock("../api/hooks", () => ({ useNews: () => ({ data }), useMarkSeen: () => ({ mutate: vi.fn() }), useSeenAll: () => ({}) }));

const request = { kind: "cancel_requested", key: "r1", tab: "/orders", row: "o1", part: "cancel-request", line: "Request to cancel NRV-1001", loud: true, at: "2026-12-02T11:00:00Z" };

beforeEach(() => {
  data = { items: [request], looked: {} };
  vi.stubGlobal("IntersectionObserver", class { observe() {} disconnect() {} });
});

const part = (row = "o1") => <NewsPart row={row} part="cancel-request">The shopper asked to cancel</NewsPart>;

describe("NewsPart", () => {
  it("keeps the dot, steady, until the sheet closes once the news is seen", () => {
    const { rerender } = render(part());
    expect(screen.getByRole("img", { name: /Request to cancel NRV-1001/ })).toHaveAttribute("data-blinking");
    data = { items: [], looked: {} }; // seen: the feed no longer has it
    rerender(part());
    expect(screen.getByRole("img", { name: /Request to cancel NRV-1001/ })).not.toHaveAttribute("data-blinking");
  });

  it("drops the held dot when the sheet moves to another row", () => {
    const { rerender } = render(part());
    data = { items: [], looked: {} };
    rerender(part("o2"));
    expect(screen.queryByRole("img")).toBeNull();
  });
});
