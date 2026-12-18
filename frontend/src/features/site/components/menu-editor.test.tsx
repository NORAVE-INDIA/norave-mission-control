import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { error, stubApi } from "@/test/api-mock";
import { linksRoute, pickStorePage } from "@/test/store-link";

import { siteSchema, type Site } from "../api/schemas";
import { goTo } from "@/test/next-nav";

import { SiteEditor } from "./site-editor";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
// The Blinking Dot on the design card reads the news feed; these tests count calls to the server, so it stays quiet.
vi.mock("@/features/news/api/hooks", () => ({ useNews: () => ({ data: undefined }), useMarkSeen: () => ({ mutate: vi.fn() }) }));
vi.mock("next/navigation", async () => (await import("@/test/next-nav")).nav);

function site(nav: unknown[], over: Record<string, unknown> = {}): Site {
  return siteSchema.parse({ seo: { title: "NORAVE", title_template: "%s | NORAVE", description: "" }, brand: { name: "NORAVE", tagline: "" }, home: { eyebrow: "", headline: "Boots made to last", body: "Hand finished.", cta: null, hero: null }, nav, draft_revision: 3, published_version: 1, readiness: [], ...over });
}

function show(s: Site) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <SiteEditor site={s} />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  goTo("/site?part=menu");
  granted = ["content.view", "content.edit", "publish.run"];
});
afterEach(() => vi.unstubAllGlobals());

describe("menu", () => {
  it("shows the saved links in order, and the preview shows only the ones that are on", () => {
    stubApi([]);
    show(site([{ label: "Leather belts", href: "/products/classic-leather-belt", on: true }, { label: "Cowboy hats", href: "/collections/cowboy-hats", on: false }]));
    const card = screen.getByRole("region", { name: "Menu" });
    const list = within(card).getByRole("list", { name: "Menu links, in order" });
    expect(within(list).getAllByLabelText("Link text").map((i) => (i as HTMLInputElement).value)).toEqual(["Leather belts", "Cowboy hats"]);
    const preview = screen.getByTestId("menu-preview");
    expect(preview).toHaveTextContent("Leather belts");
    expect(preview).not.toHaveTextContent("Cowboy hats");
  });

  it("adds a link switched on by picking its page, sends the menu in order with the save, and a refusal lands on that link", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([linksRoute(), (url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? error(400, "VALIDATION", "Please check the highlighted fields.", { "nav.1.href": "That page is not right." }) : undefined)]);
    show(site([{ label: "Leather belts", href: "/products/classic-leather-belt", on: true }]));
    const card = screen.getByRole("region", { name: "Menu" });
    await user.click(within(card).getByRole("button", { name: "Add a link" }));
    const texts = within(card).getAllByLabelText("Link text");
    const addresses = within(card).getAllByLabelText("Goes to");
    await user.type(texts[1], " Cowboy hats ");
    await pickStorePage(user, addresses[1], "Cowboy hats");
    expect(within(card).getByRole("switch", { name: "Show Cowboy hats on the store" })).toBeChecked();
    await user.click(within(card).getByRole("button", { name: "Move Cowboy hats up" }));
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    await waitFor(() => expect(within(card).getByText("That page is not right.")).toBeInTheDocument());
    const body = JSON.parse(String(calls.find((c) => c.url.endsWith("/v1/site/draft"))?.init.body));
    expect(body.nav).toEqual([
      { label: "Cowboy hats", href: "/collections/cowboy-hats", on: true },
      { label: "Leather belts", href: "/products/classic-leather-belt", on: true },
    ]);
    act(() => goTo("/site?part=home"));
    expect(await screen.findByLabelText("Button link")).not.toHaveAttribute("aria-invalid");
  });

  it("takes a store page or an https address, never a script link", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([linksRoute()]);
    show(site([]));
    const card = screen.getByRole("region", { name: "Menu" });
    expect(within(card).getByText(/No links yet/)).toBeInTheDocument();
    await user.click(within(card).getByRole("button", { name: "Add a link" }));
    await user.click(within(card).getByLabelText("Goes to"));
    const dialog = await screen.findByRole("dialog", { name: "Where this link goes" });
    const outside = within(dialog).getByLabelText("Or an address outside the store");
    await user.type(outside, "javascript:alert(1)");
    expect(within(dialog).getByRole("button", { name: "Use this address" })).toBeDisabled();
    await user.clear(outside);
    await user.type(outside, "https://instagram.com/norave.india");
    await user.click(within(dialog).getByRole("button", { name: "Use this address" }));
    expect(within(card).getByLabelText("Goes to")).toHaveTextContent("instagram.com");
    expect(calls.every((c) => c.url.endsWith("/v1/site/links"))).toBe(true);
  });

  it("a menu link to a missing page is listed before publishing and jumps to the menu", async () => {
    const user = userEvent.setup();
    stubApi([]);
    const message = 'The menu link "Cowboy hats" leads to /collections/cowboy-hats, which is not on the store. Switch it off or change the page.';
    show(site([{ label: "Cowboy hats", href: "/collections/cowboy-hats", on: true }], { readiness: [{ code: "NAV_LINK_MISSING", message, section: "menu", level: "required" }] }));
    Element.prototype.scrollIntoView = vi.fn();
    await user.click(screen.getByRole("link", { name: message }));
    expect(screen.getByRole("heading", { name: "Menu" })).toHaveFocus();
  });
});
