import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { stubApi, type Reply } from "@/test/api-mock";

import type { Campaign } from "../api/campaigns";
import { CampaignEditor, CampaignPage } from "./campaign-page";

const router = { push: vi.fn(), replace: vi.fn(), back: vi.fn() };
let granted = ["campaigns.view", "campaigns.edit"];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
vi.mock("next/navigation", () => ({ useRouter: () => router, usePathname: () => "/campaigns/c1", useSearchParams: () => new URLSearchParams() }));

afterEach(() => {
  vi.unstubAllGlobals();
  vi.clearAllMocks();
  granted = ["campaigns.view", "campaigns.edit"];
});

const saved: Campaign = {
  id: "c1", title: "Winter Barn", offer: "Belts for the cold", code: "winter-barn", starts_on: "2026-12-10", ends_on: "2026-12-20",
  state: "scheduled", thumb_asset_id: null, thumb_url: null, thumb_alt: "", piece_count: 1,
  pieces: [{ product_id: "p1", name: "Tan belt", slug: "tan-belt", status: "active", image_url: null }],
  image_prompt: "", discount: null, version: 3, updated_at: "2026-12-08T09:00:00Z", updated_by: "QA Owner", can_edit: true,
};

type Handler = (url: string, init: RequestInit) => Reply | undefined;

function show(ui: React.ReactNode, handlers: Handler[] = []) {
  const api = stubApi(handlers);
  render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>{ui}</QueryClientProvider>);
  return api;
}

const body = (c: { init: RequestInit }) => JSON.parse(String(c.init.body)) as Record<string, unknown>;

describe("a campaign on its own page", () => {
  it("tells a role that cannot change campaigns why, with nothing to change", () => {
    granted = ["campaigns.view"];
    show(<CampaignEditor campaign={{ ...saved, image_prompt: "A tan belt on a barn door." }} />);
    expect(screen.getByText("Only owners, admins and editors change campaigns.")).toBeInTheDocument();
    expect(screen.getByLabelText("Title")).toBeDisabled();
    expect(screen.queryByRole("button", { name: /Save campaign|Delete|Add pieces|Write it again|Save prompt/ })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Remove Tan belt/ })).not.toBeInTheDocument();
    // The prompt can still be read and copied.
    expect(screen.getByLabelText("Prompt")).toHaveValue("A tan belt on a barn door.");
    expect(screen.getByRole("button", { name: /Copy prompt/ })).toBeInTheDocument();
  });

  it("saves only once something changed, over the version it read, and says when someone else saved first", async () => {
    const user = userEvent.setup();
    const { calls } = show(<CampaignEditor campaign={saved} />, [
      () => [409, { error: { code: "STALE_VERSION", message: "Changed elsewhere." } }],
    ]);
    // Nothing changed: no save bar.
    expect(screen.queryByRole("button", { name: "Save" })).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Remove Tan belt" }));
    expect(screen.getByText(/No pieces yet/)).toBeInTheDocument();
    await user.click(await screen.findByRole("button", { name: "Save" }));
    expect(await screen.findByText(/Someone changed this campaign since it opened. Reload the page/)).toBeInTheDocument();
    expect(body(calls.find((c) => c.init.method === "PUT")!)).toMatchObject({ product_ids: [], version: 3, title: "Winter Barn" });
  });

  it("writes the prompt from the typed idea, shows what to check, and saves the sheet over the version the prompt left", async () => {
    const user = userEvent.setup();
    const written = { ...saved, image_prompt: "A tan belt hung on a weathered barn door at first light.", version: 4 };
    const { calls } = show(<CampaignEditor campaign={saved} />, [
      (url, init) => (url.endsWith("/c1/prompt") && init.method === "POST" ? [200, { campaign: written, problems: ["It names a colour twice."] }] : undefined),
      (url, init) => (url.endsWith("/v1/campaigns/c1") && init.method === "PUT" ? [200, { ...written, title: "Winter Barn Two", version: 5 }] : undefined),
    ]);
    await user.type(screen.getByLabelText("Your own idea"), "  a girl blowing out the candles, close up ");
    await user.click(screen.getByRole("button", { name: /Write the image prompt/ }));
    expect(await screen.findByDisplayValue(written.image_prompt)).toBeInTheDocument();
    expect(screen.getByText("It names a colour twice.")).toBeInTheDocument();
    expect(body(calls.find((c) => c.init.method === "POST")!)).toEqual({ version: 3, idea: "a girl blowing out the candles, close up" });

    await user.type(screen.getByLabelText("Title"), " Two");
    // Unsaved words: the bot would read the old ones, so it waits for the save.
    expect(screen.getByRole("button", { name: /Write it again/ })).toBeDisabled();
    await user.click(await screen.findByRole("button", { name: "Save" }));
    await waitFor(() => expect(calls.some((c) => c.init.method === "PUT")).toBe(true));
    expect(body(calls.find((c) => c.init.method === "PUT")!)).toMatchObject({ title: "Winter Barn Two", version: 4 });
  });

  it("names a code switched off since, offers only codes everyone can use, and saves the one picked", async () => {
    const user = userEvent.setup();
    const code = (id: string, c: string, o: Record<string, unknown> = {}) => ({
      id, code: c, kind: "percent", value: 10, applies_to: "all", min_order_rupees: 0, max_uses: null, max_per_person: 1, starts_at: null, ends_at: null,
      first_order_only: false, active: true, creator: "", note: "", version: 1, updated_by_name: "QA", updated_at: "2026-12-01T00:00:00Z", ...o,
    });
    const { calls } = show(<CampaignEditor campaign={{ ...saved, discount: { id: "d-old", code: "OLD10", state: "off", works: false } }} />, [
      (url) =>
        url.endsWith("/v1/discounts")
          ? [200, { items: [code("d-old", "OLD10", { active: false }), code("d-new", "WINTER10"), code("d-batch", "GIFT", { batch_size: 50 }), code("d-ended", "DIWALI", { ends_at: "2026-11-01T00:00:00Z" })] }]
          : undefined,
    ]);
    expect(await screen.findByText("OLD10 is switched off in Discounts, so emails and links go without it.")).toBeInTheDocument();
    await user.click(await screen.findByRole("combobox", { name: "Discount" }));
    const options = (await screen.findAllByRole("option")).map((o) => o.textContent);
    expect(options).toEqual([expect.stringContaining("No discount"), expect.stringContaining("OLD10"), expect.stringContaining("WINTER10")]);
    await user.click(screen.getByRole("option", { name: /WINTER10/ }));
    expect(screen.getByText(/a tap puts it in the shopper's bag/)).toBeInTheDocument();
    await user.click(await screen.findByRole("button", { name: "Save" }));
    await waitFor(() => expect(calls.some((c) => c.init.method === "PUT")).toBe(true));
    expect(body(calls.find((c) => c.init.method === "PUT")!)).toMatchObject({ discount_id: "d-new", version: 3 });
  });

  it("asks before writing over a prompt already there", async () => {
    const user = userEvent.setup();
    const { calls } = show(<CampaignEditor campaign={{ ...saved, image_prompt: "Mine." }} />);
    await user.click(screen.getByRole("button", { name: /Write it again/ }));
    expect(await screen.findByText("Write the prompt again?")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(calls.some((c) => c.url.includes("/prompt"))).toBe(false);
    expect(screen.getByLabelText("Prompt")).toHaveValue("Mine.");
  });

  it("waits with Delete until changes are saved or discarded, and says why", async () => {
    const user = userEvent.setup();
    show(<CampaignEditor campaign={saved} />);
    await user.type(screen.getByLabelText("Title"), " Two");
    expect(screen.getByRole("button", { name: "Delete" })).toBeDisabled();
    expect(screen.getByText("Save or discard your changes to delete it.")).toBeInTheDocument();
    await user.click(await screen.findByRole("button", { name: "Discard" }));
    expect(screen.getByRole("button", { name: "Delete" })).toBeEnabled();
  });

  it("deletes over the version it read, after asking, and goes back to the campaigns", async () => {
    const user = userEvent.setup();
    const { calls } = show(<CampaignEditor campaign={saved} />, [(_, init) => (init.method === "DELETE" ? [204, null] : undefined)]);
    await user.click(screen.getByRole("button", { name: "Delete" }));
    await user.click(await screen.findByRole("button", { name: "Delete campaign" }));
    await waitFor(() => expect(router.replace).toHaveBeenCalledWith("/campaigns"));
    await waitFor(() => expect(screen.queryByText("Delete Winter Barn?")).not.toBeInTheDocument());
    expect(calls.find((c) => c.init.method === "DELETE")?.url).toMatch(/\/v1\/campaigns\/c1\?version=3$/);
  });

  it("shows the campaign under its own heading with a way back", async () => {
    show(<CampaignPage id="c1" />, [(url) => (url.endsWith("/v1/campaigns/c1") ? [200, saved] : undefined)]);
    expect(screen.getByLabelText("Loading the campaign")).toHaveAttribute("aria-busy", "true");
    expect(await screen.findByRole("heading", { level: 1, name: "Winter Barn" })).toBeInTheDocument();
    expect(screen.getByText("Scheduled, 10 Dec 2026 to 20 Dec 2026")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Back to the campaigns" })).toHaveAttribute("href", "/campaigns");
    for (const part of ["Details", "Photo prompt", "People", "Emails"]) expect(screen.getByRole("heading", { level: 2, name: part })).toBeInTheDocument();
  });

  it("says plainly when the campaign is gone, with one way back", async () => {
    show(<CampaignPage id="gone" />, [() => [404, { error: { code: "NOT_FOUND", message: "Not found." } }]]);
    expect(await screen.findByText("That campaign was not found")).toBeInTheDocument();
    expect(screen.getAllByRole("link", { name: "Back to the campaigns" })).toHaveLength(1);
  });
});
