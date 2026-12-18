import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { stubApi, type Reply } from "@/test/api-mock";

import { NeedsYou } from "./needs-you";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));

const quiet = { orders: 0, money_paise: null, month_paise: null, to_pack: 0, oldest_wait_days: 0, late: 0, on_road_long: 0, road_days: 7, refunds: 0, refunds_paise: null };
const card = { id: "c1", title: "Call the maker", note: "", lane: "todo", for_id: "me", for_name: "Test", due_on: "", late: true, link: "", version: 1, created_by_name: "A", created_at: "", updated_by_name: "A", updated_at: "", moved_at: "", can_change: true };
const assigned = { kind: "task_assigned", key: "c1", tab: "/board", row: "c1", part: "", line: "A card for you", loud: false, at: "2026-12-07T10:00:00Z" };

/** The API as Needs you reads it; news answers when newsReply settles (or never, to stay loading). */
function api(newsReply: Promise<Reply>, over: { today?: object; cards?: object[]; complaints?: object } = {}) {
  stubApi([
    (u) => (u.includes("/v1/news") ? newsReply : undefined),
    (u) => (u.includes("/v1/orders/today") ? [200, { ...quiet, ...over.today }] : undefined),
    (u) => (u.includes("/v1/complaints/counts") ? [200, { open: 0, amber: 0, red: 0, closed: 0, ...over.complaints }] : undefined),
    (u) => (u.includes("/v1/board") ? [200, { cards: over.cards ?? [], people: [], can_add: true, me: "me" }] : undefined),
  ]);
}

function show() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <NeedsYou />
    </QueryClientProvider>,
  );
}

afterEach(() => vi.unstubAllGlobals());

describe("NeedsYou", () => {
  it("shows the quick lines while the news is still loading, never All clear", async () => {
    granted = ["orders.view", "board.view"];
    api(new Promise(() => {}), { today: { to_pack: 3, oldest_wait_days: 2 } });
    show();
    const pack = await screen.findByRole("link", { name: /To pack/ });
    expect(pack).toHaveTextContent("3To packThe oldest paid 2 days ago");
    expect(pack).toHaveAttribute("href", "/orders?status=paid");
    expect(screen.getByLabelText("Loading your news")).toBeInTheDocument();
    expect(screen.queryByText(/All clear/)).toBeNull();
  });

  it("says All clear when nothing waits", async () => {
    granted = ["orders.view", "board.view"];
    api(Promise.resolve([200, { items: [], looked: {} }]));
    show();
    expect(await screen.findByText("All clear. Nothing waits on you right now.")).toBeInTheDocument();
  });

  it("says so when the news cannot load, and keeps the other lines", async () => {
    granted = ["orders.view", "board.view"];
    api(Promise.resolve([500, { error: { code: "X", message: "x" } }]), { today: { late: 2 } });
    show();
    expect(await screen.findByRole("alert")).toHaveTextContent("Your news could not load.");
    expect(await screen.findByRole("link", { name: /Late/ })).toHaveTextContent("2LatePast their leave-by day");
    expect(screen.queryByText(/All clear/)).toBeNull();
  });

  it("shows a card given to this person once, as Your cards with the news dot", async () => {
    granted = ["orders.view", "board.view"];
    api(Promise.resolve([200, { items: [assigned], looked: {} }]), { cards: [card] });
    show();
    const line = await screen.findByRole("link", { name: /Your cards/ });
    expect(line).toHaveTextContent("1Your cardsOpen, 1 late");
    expect(line.querySelector("[data-dot]")).not.toBeNull();
    expect(screen.getAllByRole("link", { name: /Board|Your cards/ })).toHaveLength(1);
  });
  it("shows open complaints to a role that cannot open them as a card with the reason, not a link", async () => {
    granted = ["orders.view"];
    api(Promise.resolve([200, { items: [], looked: {} }]), { complaints: { open: 4 } });
    show();
    expect(await screen.findByText("Open complaints")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: /Open complaints/ })).toBeNull();
    expect(screen.getByText("Owners, admins, operations and finance open complaints.")).toBeInTheDocument();
  });
  it("opens the complaints for a role that may", async () => {
    granted = ["orders.view", "support.view"];
    api(Promise.resolve([200, { items: [], looked: {} }]), { complaints: { open: 4 } });
    show();
    expect(await screen.findByRole("link", { name: /Open complaints/ })).toHaveAttribute("href", "/complaints");
    expect(screen.queryByText(/open complaints\./)).toBeNull();
  });
  it("shows the live products in no category to the people who can change categories, opening that list (E3c)", async () => {
    granted = ["catalog.manage"];
    const { calls } = stubApi([
      (u) => (u.includes("/v1/news") ? [200, { items: [], looked: {} }] : undefined),
      (u) => (u.includes("/v1/products?") ? [200, { items: [], total: 5, page: 1, size: 10 }] : undefined),
    ]);
    show();
    const line = await screen.findByRole("link", { name: /Live, in no category/ });
    expect(line).toHaveTextContent("5Live, in no categoryTo put in a category");
    expect(line).toHaveAttribute("href", "/products?collection=none&status=active");
    expect(calls.some((c) => c.url.includes("collection=none") && c.url.includes("status=active"))).toBe(true);
  });
});
