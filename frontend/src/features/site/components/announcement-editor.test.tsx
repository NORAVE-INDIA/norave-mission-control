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

function site(announcement: Record<string, unknown>, over: Record<string, unknown> = {}): Site {
  return siteSchema.parse({ seo: { title: "NORAVE", title_template: "%s | NORAVE", description: "" }, brand: { name: "NORAVE", tagline: "" }, home: { eyebrow: "", headline: "Boots made to last", body: "Hand finished.", cta: null, hero: null }, announcement, draft_revision: 3, published_version: 1, readiness: [], ...over });
}

function show(s: Site) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <SiteEditor site={s} />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  goTo("/site?part=words");
  granted = ["content.view", "content.edit", "publish.run"];
});
afterEach(() => vi.unstubAllGlobals());

describe("announcement bar", () => {
  it("shows the saved line in the preview, and switched off it keeps the words", async () => {
    const user = userEvent.setup();
    stubApi([]);
    show(site({ text: "Free shipping on *every* order", href: "", on: true }));
    const card = screen.getByRole("region", { name: "Announcement bar" });
    expect(within(card).getByLabelText("Line")).toHaveValue("Free shipping on *every* order");
    expect(within(card).getByText("Shown on every store page")).toBeInTheDocument();
    const preview = screen.getByTestId("announcement-preview");
    expect(preview.querySelector("em")?.textContent).toBe("every");
    await user.click(within(card).getByRole("switch", { name: "Show the announcement bar on the store" }));
    expect(within(card).getByText("Hidden. The words are kept for later.")).toBeInTheDocument();
    expect(screen.getByText("Hidden. The store starts with its top bar.")).toBeInTheDocument();
  });

  it("sends the bar with the save, and a refused link lands on its own field, not the home button", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([linksRoute(), (url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? error(400, "VALIDATION", "Please check the highlighted fields.", { "announcement.href": "That page is not right." }) : undefined)]);
    show(site({ text: "", href: "", on: false }));
    const card = screen.getByRole("region", { name: "Announcement bar" });
    await user.type(within(card).getByLabelText("Line"), " New season hats ");
    await pickStorePage(user, within(card).getByLabelText("Goes to"), "Ranch Hat");
    await user.click(within(card).getByRole("switch"));
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    await waitFor(() => expect(within(card).getByText("That page is not right.")).toBeInTheDocument());
    const body = JSON.parse(String(calls.find((c) => c.url.endsWith("/v1/site/draft"))?.init.body));
    expect(body.announcement).toEqual({ text: "New season hats", href: "/products/ranch-hat", on: true });
    // The home page's own button link, a part away, is left alone.
    act(() => goTo("/site?part=home"));
    expect(await screen.findByLabelText("Button link")).not.toHaveAttribute("aria-invalid");
  });

  it("asks for words before saving a bar that is on, without calling the server", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([]);
    show(site({ text: "", href: "", on: false }));
    await user.click(screen.getByRole("switch", { name: "Show the announcement bar on the store" }));
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    expect(screen.getByText("Write the line for the bar, or switch the bar off.")).toBeInTheDocument();
    expect(calls).toHaveLength(0);
  });

  it("a bar link to a missing page is listed before publishing and jumps to the link", async () => {
    const user = userEvent.setup();
    stubApi([]);
    const message = "The announcement bar leads to /collections/hats, which is not on the store. Change the page, remove the link or switch the bar off.";
    show(site({ text: "Hats", href: "/collections/hats", on: true }, { readiness: [{ code: "ANNOUNCEMENT_LINK_MISSING", message, section: "announcement", level: "required" }] }));
    Element.prototype.scrollIntoView = vi.fn();
    await user.click(screen.getByRole("link", { name: message }));
    expect(screen.getByLabelText("Goes to")).toHaveFocus();
  });
});
