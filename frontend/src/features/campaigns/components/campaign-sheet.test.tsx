import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi, type Reply } from "@/test/api-mock";

import type { Campaign } from "../api/campaigns";
import { CampaignSheet, codeFrom } from "./campaign-sheet";

afterEach(() => vi.unstubAllGlobals());

const saved: Campaign = {
  id: "c1", title: "Winter Barn", offer: "Belts for the cold", code: "winter-barn", starts_on: "2026-12-10", ends_on: "2026-12-20",
  state: "scheduled", thumb_asset_id: null, thumb_url: null, thumb_alt: "", piece_count: 1,
  pieces: [{ product_id: "p1", name: "Tan belt", slug: "tan-belt", status: "active", image_url: null }],
  image_prompt: "", version: 3, updated_at: "2026-12-08T09:00:00Z", updated_by: "QA Owner", can_edit: true,
};

type Handler = (url: string, init: RequestInit) => Reply | undefined;

function show(ui: React.ReactNode, handlers: Handler[] = []) {
  const api = stubApi(handlers);
  render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>{ui}</QueryClientProvider>);
  return api;
}

const body = (c: { init: RequestInit }) => JSON.parse(String(c.init.body)) as Record<string, unknown>;

describe("codeFrom", () => {
  it.each([
    ["Winter Barn", "winter-barn"],
    ["  Diwali: 20% off!  ", "diwali-20-off"],
    ["Sävé Ünïcode", "s-v-n-code"],
    ["!!!", "campaign"],
    ["a".repeat(59) + " b", "a".repeat(59)],
  ])("%s gives %s, like the server", (title, code) => {
    expect(codeFrom(title)).toBe(code);
  });
});

describe("a campaign", () => {
  it("makes a campaign from its title and opens it on its own address", async () => {
    const user = userEvent.setup();
    const onMade = vi.fn();
    const { calls } = show(<CampaignSheet campaign={null} editable onOpenChange={vi.fn()} onMade={onMade} />, [
      (url, init) => (url.endsWith("/v1/campaigns") && init.method === "POST" ? [201, { ...saved, id: "new1", version: 1 }] : undefined),
    ]);
    await user.type(screen.getByLabelText("Title"), "Winter Barn");
    expect(screen.getByLabelText("Code")).toHaveAttribute("placeholder", "winter-barn");
    // The prompt is written once the campaign is saved.
    expect(screen.queryByRole("button", { name: /Write the image prompt/ })).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Make campaign" }));
    await waitFor(() => expect(onMade).toHaveBeenCalledWith("new1"));
    expect(body(calls.find((c) => c.init.method === "POST")!)).toEqual({
      title: "Winter Barn", offer: "", code: "", starts_on: "", ends_on: "", thumb_asset_id: "", product_ids: [], version: 0,
    });
  });

  it("names the field the server refused", async () => {
    const user = userEvent.setup();
    show(<CampaignSheet campaign={null} editable onOpenChange={vi.fn()} />, [
      () => [422, { error: { code: "VALIDATION", message: "Check the fields.", fields: { code: "Write a code of your own; the ones made from this title are taken." } } }],
    ]);
    await user.type(screen.getByLabelText("Title"), "Winter Barn");
    await user.click(screen.getByRole("button", { name: "Make campaign" }));
    expect(await screen.findByText("Write a code of your own; the ones made from this title are taken.")).toBeInTheDocument();
    expect(screen.getByLabelText("Code")).toHaveAttribute("aria-invalid", "true");
  });

  it("tells a role that cannot change campaigns why, with nothing to change", () => {
    show(<CampaignSheet campaign={{ ...saved, image_prompt: "A tan belt on a barn door." }} editable={false} onOpenChange={vi.fn()} />);
    expect(screen.getByText("Only owners, admins and editors change campaigns.")).toBeInTheDocument();
    expect(screen.getByLabelText("Title")).toBeDisabled();
    expect(screen.queryByRole("button", { name: /Save campaign|Delete|Add pieces|Write it again|Save prompt/ })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Remove Tan belt/ })).not.toBeInTheDocument();
    // The prompt can still be read and copied.
    expect(screen.getByLabelText("Photo prompt")).toHaveValue("A tan belt on a barn door.");
    expect(screen.getByRole("button", { name: /Copy prompt/ })).toBeInTheDocument();
  });

  it("saves only once something changed, over the version it read, and says when someone else saved first", async () => {
    const user = userEvent.setup();
    const { calls } = show(<CampaignSheet campaign={saved} editable onOpenChange={vi.fn()} />, [
      () => [409, { error: { code: "STALE_VERSION", message: "Changed elsewhere." } }],
    ]);
    const save = screen.getByRole("button", { name: "Save campaign" });
    expect(save).toBeDisabled();
    await user.click(screen.getByRole("button", { name: "Remove Tan belt" }));
    expect(screen.getByText(/No pieces yet/)).toBeInTheDocument();
    await user.click(save);
    expect(await screen.findByText(/Someone changed this campaign since it opened/)).toBeInTheDocument();
    expect(body(calls.find((c) => c.init.method === "PUT")!)).toMatchObject({ product_ids: [], version: 3, title: "Winter Barn" });
  });

  it("writes the prompt from the typed idea, shows what to check, and saves the sheet over the version the prompt left", async () => {
    const user = userEvent.setup();
    const written = { ...saved, image_prompt: "A tan belt hung on a weathered barn door at first light.", version: 4 };
    const { calls } = show(<CampaignSheet campaign={saved} editable onOpenChange={vi.fn()} />, [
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
    await user.click(screen.getByRole("button", { name: "Save campaign" }));
    await waitFor(() => expect(calls.some((c) => c.init.method === "PUT")).toBe(true));
    expect(body(calls.find((c) => c.init.method === "PUT")!)).toMatchObject({ title: "Winter Barn Two", version: 4 });
  });

  it("asks before writing over a prompt already there", async () => {
    const user = userEvent.setup();
    const { calls } = show(<CampaignSheet campaign={{ ...saved, image_prompt: "Mine." }} editable onOpenChange={vi.fn()} />);
    await user.click(screen.getByRole("button", { name: /Write it again/ }));
    expect(await screen.findByText("Write the prompt again?")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(calls.some((c) => c.url.includes("/prompt"))).toBe(false);
    expect(screen.getByLabelText("Photo prompt")).toHaveValue("Mine.");
  });

  it("deletes over the version it read, after asking", async () => {
    const user = userEvent.setup();
    const onOpenChange = vi.fn();
    const { calls } = show(<CampaignSheet campaign={saved} editable onOpenChange={onOpenChange} />, [(_, init) => (init.method === "DELETE" ? [204, null] : undefined)]);
    await user.click(screen.getByRole("button", { name: "Delete" }));
    await user.click(await screen.findByRole("button", { name: "Delete campaign" }));
    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
    expect(calls.find((c) => c.init.method === "DELETE")?.url).toMatch(/\/v1\/campaigns\/c1\?version=3$/);
  });
});
