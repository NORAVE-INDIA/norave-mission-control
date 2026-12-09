import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi, type Reply } from "@/test/api-mock";

import type { Campaign } from "../api/campaigns";
import { codeFrom } from "./campaign-form";
import { CampaignSheet } from "./campaign-sheet";

afterEach(() => vi.unstubAllGlobals());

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

describe("a new campaign", () => {
  it("makes a campaign from its title and hands its id on, so it opens on its own page", async () => {
    const user = userEvent.setup();
    const onMade = vi.fn();
    const { calls } = show(<CampaignSheet onOpenChange={vi.fn()} onMade={onMade} />, [
      (url, init) => (url.endsWith("/v1/campaigns") && init.method === "POST" ? [201, { ...saved, id: "new1", version: 1 }] : undefined),
    ]);
    await user.type(screen.getByLabelText("Title"), "Winter Barn");
    expect(screen.getByLabelText("Code")).toHaveAttribute("placeholder", "winter-barn");
    // The prompt is written once the campaign is saved.
    expect(screen.queryByRole("button", { name: /Write the image prompt/ })).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Make campaign" }));
    await waitFor(() => expect(onMade).toHaveBeenCalledWith("new1"));
    expect(body(calls.find((c) => c.init.method === "POST")!)).toEqual({
      title: "Winter Barn", offer: "", code: "", starts_on: "", ends_on: "", thumb_asset_id: "", discount_id: "", product_ids: [], version: 0,
    });
  });

  it("names the field the server refused", async () => {
    const user = userEvent.setup();
    show(<CampaignSheet onOpenChange={vi.fn()} onMade={vi.fn()} />, [
      () => [422, { error: { code: "VALIDATION", message: "Check the fields.", fields: { code: "Write a code of your own; the ones made from this title are taken." } } }],
    ]);
    await user.type(screen.getByLabelText("Title"), "Winter Barn");
    await user.click(screen.getByRole("button", { name: "Make campaign" }));
    expect(await screen.findByText("Write a code of your own; the ones made from this title are taken.")).toBeInTheDocument();
    expect(screen.getByLabelText("Code")).toHaveAttribute("aria-invalid", "true");
  });

});
