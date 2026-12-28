import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { stubApi } from "@/test/api-mock";
import { goTo } from "@/test/next-nav";

import { siteSchema, type Site } from "../api/schemas";
import { SiteEditor } from "./site-editor";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
vi.mock("@/features/news/api/hooks", () => ({ useNews: () => ({ data: undefined }), useMarkSeen: () => ({ mutate: vi.fn() }) }));
vi.mock("next/navigation", async () => (await import("@/test/next-nav")).nav);

const NAV = [{ label: "Shop", href: "/women/shop", on: true }];
const site = (women: Record<string, unknown> = {}, over: Record<string, unknown> = {}): Site =>
  siteSchema.parse({ seo: { title: "NORAVÉ", title_template: "%s | NORAVÉ", description: "" }, brand: { name: "NORAVÉ", tagline: "" }, home: { eyebrow: "", headline: "Boots", body: "Hand finished.", cta: null, hero: null }, women: { state: "off", wall: "moving", nav: NAV, title: "Boots for women", description: "Hers.", ...women }, women_pieces: 10, draft_revision: 3, published_version: 1, readiness: [], ...over });

function show(s: Site) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <SiteEditor site={s} />
    </QueryClientProvider>,
  );
}
const put = (url: string, init: RequestInit) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? ([200, site()] as [number, unknown]) : undefined);
const saved = async (calls: { url: string; init: RequestInit }[]) => {
  await vi.waitFor(() => expect(calls.some((c) => c.init.method === "PUT")).toBe(true));
  return JSON.parse(String(calls.find((c) => c.init.method === "PUT")?.init.body));
};

beforeEach(() => {
  goTo("/site?part=women");
  granted = ["content.view", "content.edit", "publish.run", "store.design"];
});
afterEach(() => vi.unstubAllGlobals());

describe("the women's side in Site", () => {
  it("lets an owner or admin open it, says what follows, and leads to everything on it", async () => {
    const { calls } = stubApi([put]);
    show(site());
    const card = screen.getByRole("region", { name: "Women's side" });
    expect(within(card).getByText(/Nobody sees the women's side/)).toBeInTheDocument();
    await userEvent.click(within(card).getByRole("radio", { name: "Everyone" }));
    expect(within(card).getByText(/Every page has a Men and Women switch/)).toBeInTheDocument();
    expect(within(card).getByRole("link", { name: /10 pieces in the women's shop/ })).toHaveAttribute("href", "/products?for=women&status=active");
    expect(within(card).getByRole("link", { name: /trending rail/ })).toHaveAttribute("href", "/trending?side=women");
    await userEvent.click(screen.getByRole("button", { name: "Save draft" }));
    expect((await saved(calls)).women).toEqual({ state: "everyone", wall: "moving", nav: NAV, title: "Boots for women", description: "Hers." });
  });

  it("shows an editor why the switch is shut, and still lets them write the menu and the search words", async () => {
    granted = ["content.view", "content.edit", "publish.run"];
    const { calls } = stubApi([put]);
    show(site({ state: "team" }));
    const card = screen.getByRole("region", { name: "Women's side" });
    for (const r of within(card).getAllByRole("radio")) expect(r).toBeDisabled();
    expect(within(card).getByText("Only owners and admins open or close the women's side, or stop its colours.")).toBeInTheDocument();
    const words = screen.getByRole("region", { name: "Women's search results" });
    await userEvent.type(within(words).getByLabelText("Title"), " today");
    expect(within(words).getByText("Boots for women today | NORAVÉ")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Save draft" }));
    expect((await saved(calls)).women).toMatchObject({ state: "team", wall: "moving", title: "Boots for women today" });
  });

  it("leaves the women's side out of a save that did not touch it", async () => {
    goTo("/site?part=brand");
    const { calls } = stubApi([put]);
    show(site({ state: "everyone" }));
    await userEvent.type(within(screen.getByRole("region", { name: "Brand" })).getByRole("textbox", { name: /Line under/ }), "Est");
    await userEvent.click(screen.getByRole("button", { name: "Save draft" }));
    expect(await saved(calls)).not.toHaveProperty("women");
  });

  it("puts the server's refusal of a menu link on that link", async () => {
    stubApi([(url, init) => (init.method === "PUT" ? [400, { error: { code: "VALIDATION", message: "Look.", fields: { "women.nav.0.label": "Too long for the menu." } } }] : undefined)]);
    show(site());
    const menu = screen.getByRole("region", { name: "Women's menu" });
    await userEvent.type(within(menu).getByLabelText("Link text"), "s");
    await userEvent.click(screen.getByRole("button", { name: "Save draft" }));
    expect(await within(menu).findByText("Too long for the menu.")).toBeInTheDocument();
  });
});
