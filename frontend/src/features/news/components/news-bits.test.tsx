import { fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { NewsFeed } from "../api/schemas";
import { NewsElsewhere, NewsPart } from "./news-bits";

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

describe("NewsElsewhere", () => {
  const sold = (n: number) => ({ ...request, kind: "stock_low", key: `s${n}`, tab: "/products", row: `p${n}`, part: "sizes", line: `Sold out: belt ${n}`, loud: false });

  it("names the news on other pages only, three at most, and opens one", () => {
    data = { items: [sold(1), sold(2), sold(3), sold(4), sold(5)], looked: {} };
    const opened: string[] = [];
    render(<NewsElsewhere tab="/products" shown={["p1"]} onOpen={(r) => opened.push(r)} />);
    expect(screen.queryByText("Sold out: belt 1")).toBeNull();
    expect(screen.getAllByRole("button")).toHaveLength(3);
    expect(screen.getByText("And 1 more. Mark all seen clears them.")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: /belt 2/ }));
    expect(opened).toEqual(["p2"]);
  });

  it("keeps to its own rows when the tab holds other lists too", () => {
    data = { items: [sold(1), { ...sold(2), row: "job_a", line: "A job did not finish: Job A" }], looked: {} };
    render(<NewsElsewhere tab="/products" shown={[]} within={["job_a"]} onOpen={() => {}} />);
    expect(screen.getByText("A job did not finish: Job A")).toBeInTheDocument();
    expect(screen.queryByText("Sold out: belt 1")).toBeNull();
  });

  it("says nothing when every row with news is on this page", () => {
    data = { items: [sold(1)], looked: {} };
    const { container } = render(<NewsElsewhere tab="/products" shown={["p1"]} onOpen={() => {}} />);
    expect(container).toBeEmptyDOMElement();
  });
});
