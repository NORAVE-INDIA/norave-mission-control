import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { stubApi, type Reply } from "@/test/api-mock";

import { sessionFor } from "../test/fixtures";
import { LooksView } from "./looks-view";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }), usePathname: () => "/looks", useSearchParams: () => new URLSearchParams() }));

const look = (id: string, title: string, o: Record<string, unknown> = {}) => ({
  id, title, position: 0, visible: false, asset_id: `asset-${id}`, alt_text: "A model", image_url: null, thumb_url: null, piece_count: 2,
  on_store: false, can_show: true, reason: "", pins: [], updated_at: "2026-11-15T09:00:00Z", ...o,
});
const page = (looks: unknown[]): Reply => [200, { looks, max: 24, max_pins: 8 }];

function show() {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <LooksView />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  granted = ["catalog.view", "content.edit"];
});
afterEach(() => vi.unstubAllGlobals());

describe("LooksView", () => {
  it("shows a skeleton while loading", () => {
    stubApi([() => new Promise<Reply>(() => undefined)]);
    show();
    expect(screen.getByLabelText("Loading the lookbook")).toHaveAttribute("aria-busy", "true");
  });

  it("shows an empty state with a way to add a look", async () => {
    stubApi([() => page([])]);
    show();
    expect(await screen.findByText("No looks yet")).toBeInTheDocument();
    expect(screen.getAllByRole("button", { name: /Add a look/ }).length).toBeGreaterThan(0);
  });

  it("lists the looks in order with their product counts", async () => {
    stubApi([() => page([look("a", "Summer ride"), look("b", "", { piece_count: 1 })])]);
    show();
    const list = await screen.findByRole("list", { name: "Looks, in runway order" });
    const rows = within(list).getAllByRole("listitem");
    expect(rows[0]).toHaveTextContent("Summer ride");
    expect(rows[0]).toHaveTextContent("2 products tagged");
    expect(rows[1]).toHaveTextContent("Untitled look");
    expect(rows[1]).toHaveTextContent("1 product tagged");
    expect(within(rows[0]).getByRole("link")).toHaveAttribute("href", "/looks/a");
  });

  it("the switch shows a look and sends visible true", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([
      (u, init) => (u.endsWith("/v1/looks/a") && init.method === "PATCH" ? [200, look("a", "Summer ride", { visible: true, on_store: true })] : undefined),
      () => page([look("a", "Summer ride")]),
    ]);
    show();
    await user.click(await screen.findByRole("switch", { name: "Show Summer ride on the store" }));
    await waitFor(() => expect(calls.some((c) => c.init.method === "PATCH")).toBe(true));
    expect(JSON.parse(String(calls.find((c) => c.init.method === "PATCH")?.init.body))).toEqual({ visible: true });
  });

  it("a look that cannot be shown has its switch off", async () => {
    stubApi([() => page([look("a", "Bare", { piece_count: 0, can_show: false, reason: "Tag at least one product on the photo before showing this look." })])]);
    show();
    expect(await screen.findByRole("switch", { name: "Show Bare on the store" })).toHaveAttribute("aria-disabled", "true");
  });

  it("move down sends the new order", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(u, init) => (u.endsWith("/v1/looks/order") && init.method === "PUT" ? [204, null] : undefined), () => page([look("a", "One"), look("b", "Two")])]);
    show();
    await user.click(await screen.findByRole("button", { name: "Move One down" }));
    await waitFor(() => expect(calls.some((c) => c.url.endsWith("/v1/looks/order"))).toBe(true));
    expect(JSON.parse(String(calls.find((c) => c.url.endsWith("/v1/looks/order"))?.init.body))).toEqual({ ids: ["b", "a"] });
  });

  it("someone who can only view cannot add, show or move", async () => {
    granted = ["catalog.view"];
    stubApi([() => page([look("a", "One"), look("b", "Two")])]);
    show();
    expect(await screen.findByRole("switch", { name: "Show One on the store" })).toHaveAttribute("aria-disabled", "true");
    expect(screen.queryByRole("button", { name: /Add a look/ })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Move One down" })).not.toBeInTheDocument();
  });
});
