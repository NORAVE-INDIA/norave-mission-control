import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { stubApi } from "@/test/api-mock";
import { goTo } from "@/test/next-nav";

import { siteSchema, type Site } from "../api/schemas";
import { usualDates } from "../lib/season-form";
import { SiteEditor } from "./site-editor";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
vi.mock("@/features/news/api/hooks", () => ({ useNews: () => ({ data: undefined }), useMarkSeen: () => ({ mutate: vi.fn() }) }));
vi.mock("next/navigation", async () => (await import("@/test/next-nav")).nav);

const REFUSED = "Only owners and admins switch a season on or change its dates.";
const site = (over: Record<string, unknown> = {}): Site =>
  siteSchema.parse({ seo: { title: "NORAVÉ", title_template: "%s | NORAVÉ", description: "" }, brand: { name: "NORAVÉ", tagline: "" }, home: { eyebrow: "", headline: "Boots made to last", body: "", cta: null, hero: null }, draft_revision: 3, published_version: 1, readiness: [], ...over });

const showOnly = (s: Site) =>
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <SiteEditor site={s} />
    </QueryClientProvider>,
  );
function show(s: Site, saves: () => [number, unknown] = () => [200, s]) {
  const { calls } = stubApi([(url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? saves() : undefined)]);
  showOnly(s);
  return { save: async () => {
    await userEvent.click(screen.getByRole("button", { name: "Save draft" }));
    await vi.waitFor(() => expect(calls.some((c) => c.url.endsWith("/v1/site/draft"))).toBe(true));
    return JSON.parse(String(calls.find((c) => c.url.endsWith("/v1/site/draft"))?.init.body));
  }, calls };
}
const card = (name: string) => within(screen.getByRole("region", { name }));

beforeEach(() => {
  goTo("/site?part=season");
  granted = ["content.view", "content.edit", "publish.run", "store.design"];
});
afterEach(() => vi.unstubAllGlobals());

describe("the Season part (W2)", () => {
  it("lets an owner or admin run it by dates, starting from the usual ones", async () => {
    const { save } = show(site());
    const look = card("Season look");
    expect(look.getByRole("radio", { name: "Off" })).toBeChecked();
    expect(look.queryByRole("group", { name: "Christmas" })).not.toBeInTheDocument();
    await userEvent.click(look.getByRole("radio", { name: "By dates" }));
    expect(look.getByRole("group", { name: "Christmas" })).toBeInTheDocument();
    const { season } = await save();
    expect(season).toMatchObject({ look: "dates", ...usualDates(new Date()) });
  });

  it("switches one place off and keeps the rest", async () => {
    const { save } = show(site());
    await userEvent.click(card("Where the lights show").getByRole("switch", { name: "Buttons" }));
    expect((await save()).season.where).toEqual({ home: true, rail: true, product: true, buttons: false, header: true });
  });

  it("keeps the look off the women's side, and then offers no preview of it", async () => {
    const { save } = show(site({ season: { look: "christmas" } }));
    const look = card("Season look");
    expect(look.getByRole("switch", { name: "On the women's side too" })).toBeChecked();
    expect(look.getByRole("radio", { name: "Women's side" })).toBeInTheDocument();
    await userEvent.click(look.getByRole("switch", { name: "On the women's side too" }));
    await vi.waitFor(() => expect(look.queryByRole("radio", { name: "Women's side" })).not.toBeInTheDocument());
    expect(card("Season words on the women's side").getByText(/these words wait/)).toBeInTheDocument();
    expect((await save()).season).toMatchObject({ look: "christmas", men_only: true });
  });

  it("previews the women's side in the look that was picked", async () => {
    const tab = { document: { title: "", body: { textContent: "" } }, closed: false, close: vi.fn(), opener: null, location: { href: "" } };
    vi.stubGlobal("open", vi.fn(() => tab));
    stubApi([(url) => (url.includes("/v1/site/preview") ? [200, { url: "https://store.example/api/preview?t=1", expires_at: "2026-12-29T00:00:00Z" }] : undefined)]);
    showOnly(site({ season: { look: "christmas" } }));
    const look = card("Season look");
    await userEvent.click(look.getByRole("radio", { name: "Women's side" }));
    await userEvent.click(within(look.getByRole("group", { name: "Preview New Year" })).getByRole("button", { name: "Computer" }));
    await vi.waitFor(() => expect(tab.location.href).toBe("https://store.example/api/preview?t=1&look=new_year&for=women"));
  });

  it("gives an editor the words and shuts the rest, saying why", async () => {
    granted = ["content.view", "content.edit", "publish.run"];
    const { save } = show(site());
    for (const r of within(card("Season look").getByRole("radiogroup", { name: "Season look" })).getAllByRole("radio")) expect(r).toBeDisabled();
    expect(card("Season look").getByRole("switch", { name: "On the women's side too" })).toHaveAttribute("aria-disabled", "true");
    expect(card("Season look").getByRole("radio", { name: "Women's side" })).toBeEnabled();
    for (const s of card("Where the lights show").getAllByRole("switch")) expect(s).toHaveAttribute("aria-disabled", "true");
    expect(card("Season look").getByText(/^Only owners and admins switch a season on/)).toBeInTheDocument();
    await userEvent.type(card("Season words").getAllByRole("textbox", { name: "Button" })[0], "Come in");
    await userEvent.type(card("Season words on the women's side").getAllByRole("textbox", { name: "Button" })[1], "Shine on");
    const { season } = await save();
    expect(season.words.christmas.button).toBe("Come in");
    expect(season.words_women.new_year.button).toBe("Shine on");
    expect(season).toMatchObject({ look: "off", men_only: false });
  });

  it("shows a role that only looks everything shut, with who runs it", () => {
    granted = ["content.view"];
    show(site());
    expect(card("Season look").getByText("Owners and admins run the season. Editors change its words.")).toBeInTheDocument();
    for (const b of card("Season words").getAllByRole("textbox", { name: "Button" })) expect(b).toBeDisabled();
    expect(screen.queryByRole("group", { name: "Preview Christmas" })).not.toBeInTheDocument();
    expect(screen.queryByRole("group", { name: "Play midnight" })).not.toBeInTheDocument();
  });

  it("leaves the season out when something else is saved, so an old page never switches it", async () => {
    goTo("/site?part=brand");
    const { save } = show(site({ season: { look: "christmas" } }));
    await userEvent.type(card("Brand").getAllByRole("textbox")[0], "X");
    expect(await save()).not.toHaveProperty("season");
  });

  it("shows the server's refusal by the switch", async () => {
    const { save } = show(site(), () => [403, { error: { code: "FORBIDDEN", message: REFUSED, fields: { season: REFUSED } } }]);
    await userEvent.click(card("Season look").getByRole("radio", { name: "Christmas" }));
    await save();
    expect(await card("Season look").findByText(REFUSED)).toBeInTheDocument();
  });
});
