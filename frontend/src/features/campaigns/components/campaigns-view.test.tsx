import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { stubApi, type Reply } from "@/test/api-mock";

import { CampaignsView } from "./campaigns-view";

let granted: string[] = [];
let search = "";
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
const router = { push: vi.fn(), replace: vi.fn() };
vi.mock("next/navigation", () => ({ useRouter: () => router, usePathname: () => "/campaigns", useSearchParams: () => new URLSearchParams(search) }));

const campaign = (id: string, title: string, o: Record<string, unknown> = {}) => ({
  id, title, offer: "", code: id, starts_on: null, ends_on: null, state: "draft", thumb_asset_id: null, thumb_url: null, thumb_alt: "",
  piece_count: 0, pieces: [], image_prompt: "", discount: null, version: 1, updated_at: "2026-12-08T09:00:00Z", updated_by: "QA Owner", can_edit: true, ...o,
});
const news: Reply = [200, { items: [], looked: {} }];

function show(routes: ((url: string, init: RequestInit) => Reply | undefined)[]) {
  const api = stubApi([(url) => (url.includes("/v1/news") ? news : undefined), ...routes]);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <CampaignsView />
    </QueryClientProvider>,
  );
  return api;
}

beforeEach(() => {
  vi.clearAllMocks();
  granted = ["campaigns.view", "campaigns.edit"];
  search = "";
});
afterEach(() => vi.unstubAllGlobals());

describe("CampaignsView", () => {
  it("shows loading cards, then an empty state with a way to make one", async () => {
    show([(url) => (url.includes("/v1/campaigns") ? [200, { items: [], can_edit: true }] : undefined)]);
    expect(screen.getByLabelText("Loading")).toHaveAttribute("aria-busy", "true");
    expect(await screen.findByText("No campaigns yet")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /New campaign/ })).toBeInTheDocument();
  });

  it("shows each campaign with its state, days and pieces", async () => {
    show([
      (url) =>
        url.includes("/v1/campaigns")
          ? [200, { items: [campaign("a", "Winter Barn", { state: "live", starts_on: "2026-12-01", ends_on: "2026-12-20", piece_count: 2 }), campaign("b", "Spring", { piece_count: 1 })], can_edit: true }]
          : undefined,
    ]);
    const cards = within(await screen.findByRole("list", { name: "Campaigns" })).getAllByRole("listitem");
    expect(cards[0]).toHaveTextContent("Winter Barn");
    expect(cards[0]).toHaveTextContent("Live");
    expect(cards[0]).toHaveTextContent("1 Dec 2026 to 20 Dec 2026, 2 pieces");
    expect(cards[1]).toHaveTextContent("Draft");
    expect(cards[1]).toHaveTextContent("No dates yet, 1 piece");
  });

  it("tells a viewer why there is no New campaign", async () => {
    granted = ["campaigns.view"];
    show([(url) => (url.includes("/v1/campaigns") ? [200, { items: [], can_edit: false }] : undefined)]);
    expect(await screen.findByText("Campaigns appear here once an owner, admin or editor makes one.")).toBeInTheDocument();
    expect(screen.getByText("Only owners, admins and editors change campaigns.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /New campaign/ })).not.toBeInTheDocument();
  });

  it("opens each campaign on its own page", async () => {
    show([(url) => (url.includes("/v1/campaigns") ? [200, { items: [campaign("a b", "Winter Barn")], can_edit: true }] : undefined)]);
    expect(await screen.findByRole("link", { name: /Winter Barn/ })).toHaveAttribute("href", "/campaigns/a%20b");
  });

  it("sends an old link with ?campaign= to the campaign's page", async () => {
    search = "campaign=a";
    show([(url) => (url.includes("/v1/campaigns") ? [200, { items: [], can_edit: true }] : undefined)]);
    await waitFor(() => expect(router.replace).toHaveBeenCalledWith("/campaigns/a"));
  });
});
