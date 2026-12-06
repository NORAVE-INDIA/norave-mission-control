import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { pagePath } from "../api/board";
import { BoardView } from "./board-view";

const params = new URLSearchParams();
vi.mock("@/features/amazon/lib/use-list-params", () => ({ useListParams: () => ({ params, page: 1, size: 20, go: vi.fn() }) }));

const card = (over: Record<string, unknown> = {}) => ({
  id: "c1", title: "Call the tannery", note: "Ask about the 34s", lane: "todo", for_id: "s2", for_name: "QA Operations", due_on: "2026-12-05",
  late: true, link: "/purchase-orders?view=low", version: 1, created_by_name: "QA Editor", created_at: "2026-12-06T06:00:00Z",
  updated_by_name: "QA Editor", updated_at: "2026-12-06T06:00:00Z", moved_at: new Date().toISOString(), can_change: true, ...over,
});
const board = (over: Record<string, unknown> = {}) => ({
  cards: [card(), card({ id: "c2", title: "Old shoot", lane: "done", moved_at: "2026-09-01T06:00:00Z", can_change: false, late: false, due_on: "" })],
  people: [{ id: "s1", name: "QA Editor", role: "editor" }, { id: "s2", name: "QA Operations", role: "operations" }],
  can_add: true,
  me: "s1",
  ...over,
});

function show() {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <BoardView />
    </QueryClientProvider>,
  );
}

describe("Board", () => {
  it("shows the three columns, folds old Done cards, and moves a card from its menu", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([
      (url) => (url.includes("/v1/news") ? [200, { items: [], looked: {} }] : undefined),
      (url) => (url.endsWith("/move") ? [200, board({ cards: [card({ lane: "doing", version: 2 })] })] : undefined),
      () => [200, board()],
    ]);
    show();
    const todo = await screen.findByRole("region", { name: "To do, 1 card" });
    const c = within(todo).getByRole("article", { name: "Call the tannery" });
    expect(within(c).getByText("For QA Operations")).toBeInTheDocument();
    expect(within(c).getByText("Late")).toBeInTheDocument();
    expect(within(c).getByRole("link", { name: /Open the page/ })).toHaveAttribute("href", "/purchase-orders?view=low");
    const done = screen.getByRole("region", { name: "Done, 1 card" });
    expect(within(done).queryByText("Old shoot")).toBeNull();
    await user.click(within(done).getByRole("button", { name: "Done before, 1 more" }));
    expect(within(done).getByText("Old shoot")).toBeInTheDocument();
    expect(within(done).queryByRole("button", { name: /Move or change/ })).toBeNull();

    await user.click(within(c).getByRole("button", { name: "Move or change: Call the tannery" }));
    await user.click(await screen.findByRole("menuitem", { name: "Move to Doing" }));
    expect(await screen.findByText("Moved to Doing.")).toBeInTheDocument();
    const sent = calls.find((x) => x.url.endsWith("/v1/board/cards/c1/move"));
    expect(JSON.parse(String(sent?.init.body))).toEqual({ version: 1, lane: "doing" });
    expect(within(screen.getByRole("region", { name: /^Doing/ })).getByText("Call the tannery")).toBeInTheDocument();
  });

  it("tells a viewer the board is read only", async () => {
    stubApi([
      (url) => (url.includes("/v1/news") ? [200, { items: [], looked: {} }] : undefined),
      () => [200, board({ can_add: false, cards: [card({ can_change: false })] })],
    ]);
    show();
    expect(await screen.findByText("Viewers read the board; everyone else adds and moves cards.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Add a card" })).toBeNull();
    expect(screen.queryByRole("button", { name: /Move or change/ })).toBeNull();
  });

  it("keeps a pasted address of this Mission Control as its page, and leaves anything else for the server to refuse", () => {
    expect(pagePath("http://localhost:3200/vendors?vendor=1", "http://localhost:3200")).toBe("/vendors?vendor=1");
    expect(pagePath(" /board ", "http://localhost:3200")).toBe("/board");
    expect(pagePath("https://www.example.com/steal", "http://localhost:3200")).toBe("https://www.example.com/steal");
  });
});
