import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { stubApi } from "@/test/api-mock";

import { siteSchema, type Site } from "../api/schemas";
import { goTo } from "@/test/next-nav";

import { SiteEditor } from "./site-editor";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
// The Blinking Dot on the design card reads the news feed; these tests count calls to the server, so it stays quiet.
vi.mock("@/features/news/api/hooks", () => ({ useNews: () => ({ data: undefined }), useMarkSeen: () => ({ mutate: vi.fn() }) }));
vi.mock("next/navigation", async () => (await import("@/test/next-nav")).nav);

const FRAME = { dock_home: "Home", dock_offers: "Offers", dock_bag: "Bag", search_label: "Search", search_placeholder: "Search the store", promise_1: "Free delivery on every order", promise_2: "One free size exchange", promise_3: "Full refund until it leaves us", promise_4: "A gift? Add your note at checkout", code_arrived: "is with you, and comes off at checkout" };

function site(over: Record<string, unknown> = {}): Site {
  return siteSchema.parse({ seo: { title: "NORAVE", title_template: "%s | NORAVE", description: "" }, brand: { name: "NORAVE", tagline: "" }, home: { eyebrow: "", headline: "Boots made to last", body: "Hand finished.", cta: null, hero: null }, draft_revision: 3, published_version: 1, readiness: [], ...over });
}

function show(s: Site) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <SiteEditor site={s} />
    </QueryClientProvider>,
  );
}

const saved = (calls: { url: string; init: RequestInit }[]) => JSON.parse(String(calls.find((c) => c.url.endsWith("/v1/site/draft"))?.init.body));

beforeEach(() => {
  goTo("/site?part=mode");
  granted = ["content.view", "content.edit", "publish.run", "store.design"];
});
afterEach(() => vi.unstubAllGlobals());

describe("store design (Phase 19a)", () => {
  it("lets an owner or admin move it to the team and saves it", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? [200, site({ design: "team" })] : undefined)]);
    show(site());
    const card = screen.getByRole("region", { name: "Store design" });
    expect(within(card).getByRole("radio", { name: "Old store" })).toBeChecked();
    expect(within(card).queryByRole("radio", { name: "Team only" })).not.toBeInTheDocument();
    await user.click(within(card).getByRole("radio", { name: "New store" }));
    expect(within(card).getByRole("radio", { name: "Team only" })).toBeChecked();
    expect(within(card).getByText(/Shoppers still see the old store/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    await vi.waitFor(() => expect(calls.some((c) => c.url.endsWith("/v1/site/draft"))).toBe(true));
    expect(saved(calls).design).toBe("team");
  });

  it("shows an editor the switch, why it is shut, and leaves it out when they save other words", async () => {
    granted = ["content.view", "content.edit", "publish.run"];
    const user = userEvent.setup();
    const { calls } = stubApi([(url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? [200, site({ design: "everyone" })] : undefined)]);
    show(site({ design: "everyone" }));
    const card = screen.getByRole("region", { name: "Store design" });
    for (const r of within(card).getAllByRole("radio")) expect(r).toBeDisabled();
    expect(within(card).getByRole("radio", { name: "New store" })).toBeChecked();
    expect(within(card).getByRole("radio", { name: "Everyone" })).toBeChecked();
    expect(within(card).getByText("Only owners and admins change the store design.")).toBeInTheDocument();
    act(() => goTo("/site?part=words"));
    await user.type(within(await screen.findByRole("region", { name: "New store words" })).getByRole("textbox", { name: /Bag button/ }), "Basket");
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    await vi.waitFor(() => expect(calls.some((c) => c.url.endsWith("/v1/site/draft"))).toBe(true));
    expect(saved(calls)).not.toHaveProperty("design");
    expect(saved(calls).frame.dock_bag).toBe("Basket");
  });

  it("shows the server's refusal under the switch", async () => {
    const user = userEvent.setup();
    stubApi([(url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? [403, { error: { code: "FORBIDDEN", message: "Only owners and admins change the store design.", fields: { design: "Only owners and admins change the store design." } } }] : undefined)]);
    show(site());
    await user.click(within(screen.getByRole("region", { name: "Store design" })).getByRole("radio", { name: "New store" }));
    await user.click(within(screen.getByRole("region", { name: "Store design" })).getByRole("radio", { name: "Everyone" }));
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    expect(await within(screen.getByRole("region", { name: "Store design" })).findByText("Only owners and admins change the store design.")).toBeInTheDocument();
  });
});

describe("new store words (Phase 19c)", () => {
  beforeEach(() => goTo("/site?part=words"));
  it("shows the store's words faintly, saves a typed one trimmed and empty ones as empty", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? [200, site()] : undefined)]);
    show(site({ defaults: undefined }));
    const card = screen.getByRole("region", { name: "New store words" });
    await user.type(within(card).getByRole("textbox", { name: /Search bar/ }), "  Find a piece ");
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    await vi.waitFor(() => expect(calls.some((c) => c.url.endsWith("/v1/site/draft"))).toBe(true));
    expect(saved(calls).frame).toEqual({ dock_home: "", dock_offers: "", dock_bag: "", search_label: "", search_placeholder: "Find a piece", promise_1: "", promise_2: "", promise_3: "", promise_4: "", code_arrived: "", stock_low: "", stock_left: "", offer_ends: "", delivery_1: "", delivery_2: "", delivery_3: "", delivery_4: "", delivery_read: "", preorder_promise: "", journal_intro: "", search_names: "" });
  });

  it("refuses words longer than the store keeps, before saving", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([]);
    show(site());
    const box = within(screen.getByRole("region", { name: "New store words" })).getByRole("textbox", { name: /Home button/ });
    await user.click(box);
    await user.paste("a".repeat(41));
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    expect(await screen.findByText("Keep the words to 40 characters or fewer.")).toBeInTheDocument();
    expect(calls.some((c) => c.url.endsWith("/v1/site/draft"))).toBe(false);
  });

  it("puts the defaults faintly inside the boxes", () => {
    stubApi([]);
    show(site({ defaults: { brand: { name: "NORAVÉ", tagline: "" }, announcement: "", notice: { text: "", allow: "", day: "" }, notify: { button: "", line: "", done: "", size_button: "", size_line: "", size_done: "" }, checkout: { lede: "", note1_title: "", note1_line: "", note2_title: "", note2_line: "", note3_title: "", note3_line: "", pay_line: "", gift_line: "", closing: "" }, home: { eyebrow: "", headline: "", body: "" }, footer: { note: "" }, seo: { title: "", title_template: "", description: "" }, frame: FRAME } }));
    expect(within(screen.getByRole("region", { name: "New store words" })).getByRole("textbox", { name: /Search bar/ })).toHaveAttribute("placeholder", "Search the store");
  });
});

describe("highlight (Phase 19b)", () => {
  beforeEach(() => goTo("/site?part=look"));
  it("picks ink and saves it with the greys", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? [200, site({ theme: { greys: "neutral", accent: "ink" } })] : undefined)]);
    show(site());
    const card = screen.getByRole("region", { name: "Greys" });
    expect(within(card).getByRole("radio", { name: /^Red/ })).toBeChecked();
    await user.click(within(card).getByRole("radio", { name: /^Ink/ }));
    expect(within(card).getByRole("button", { name: "Reset to default" })).toBeEnabled();
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    await vi.waitFor(() => expect(calls.some((c) => c.url.endsWith("/v1/site/draft"))).toBe(true));
    expect(saved(calls).theme).toEqual({ greys: "neutral", accent: "ink" });
  });
});
