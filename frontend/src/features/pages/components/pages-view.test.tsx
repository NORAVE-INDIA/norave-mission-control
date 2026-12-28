import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { siteSchema } from "@/features/site/api/schemas";
import { error, stubApi } from "@/test/api-mock";

import { PagesView } from "./pages-view";
import { PageEditorSkeleton, PagesListSkeleton } from "./pages-skeleton";

let granted: string[] = [];
const push = vi.fn();
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push, replace: vi.fn() }), usePathname: () => "/pages", useSearchParams: () => new URLSearchParams() }));

const site = (over: Record<string, unknown> = {}) =>
  siteSchema.parse({
    home: {},
    pages: { home: { sections: [{ id: "s_hero0001", type: "hero", headline: "Hi" }] }, list: [{ id: "p_story001", slug: "our-story", title: "Our story", hidden: true, sections: [{ id: "s_band0001", type: "band" }, { id: "s_band0002", type: "band" }] }] },
    draft_revision: 3,
    ...over,
  });

function show() {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <PagesView />
    </QueryClientProvider>,
  );
}
const getSite = (reply: [number, unknown]) => (url: string, init: RequestInit) => (url.endsWith("/v1/site") && (init.method ?? "GET") === "GET" ? reply : undefined);

beforeEach(() => {
  granted = ["content.view", "content.edit"];
  push.mockClear();
});
afterEach(() => vi.unstubAllGlobals());

describe("the pages list", () => {
  it("shows a skeleton while loading, then the home page first and each page with its address and count", async () => {
    stubApi([getSite([200, site()])]);
    show();
    expect(screen.getByLabelText("Loading the pages")).toBeInTheDocument();
    const list = await screen.findByRole("list", { name: "Pages" });
    const rows = within(list).getAllByRole("listitem");
    expect(rows).toHaveLength(3);
    expect(within(rows[0]).getByText("Home page")).toBeInTheDocument();
    expect(within(rows[0]).getByText(/1 section/)).toBeInTheDocument();
    expect(within(rows[1]).getByRole("link", { name: "Edit Women's front page" })).toHaveAttribute("href", "/pages/women");
    expect(within(rows[1]).getByText("Off")).toBeInTheDocument();
    expect(within(rows[2]).getByText("/pages/our-story · 2 sections")).toBeInTheDocument();
    expect(within(rows[2]).getByText("Hidden")).toBeInTheDocument();
    expect(within(rows[2]).getByRole("link", { name: "Edit Our story" })).toHaveAttribute("href", "/pages/p_story001");
    expect(within(rows[0]).getByRole("link", { name: "Edit Home page" })).toHaveAttribute("href", "/pages/home");
    // The row is the link, not a button stretched over it: pressing that button moved its tap area and lost the tap.
    expect(within(rows[0]).getByText("Home page").closest("a")).toHaveAttribute("href", "/pages/home");
  });

  it("keeps the Journal's stories in a list of their own, newest first, each with its day", async () => {
    const page = (id: string, over = {}) => ({ id, slug: id, title: id, sections: [], ...over });
    const cover = { id: "c", type: "photo" };
    stubApi([
      getSite([200, site({ pages: { home: { sections: [] }, list: [page("older", { story: { on: true, date: "2026-12-10", cover } }), page("about"), page("undated", { hidden: true, story: { on: true, date: "", cover } }), page("newer", { story: { on: true, date: "2026-12-20", cover, side: "women" } }), page("once", { story: { on: false, date: "2026-12-21", cover } })] } })]),
    ]);
    show();
    const stories = within(await screen.findByRole("list", { name: "Journal stories" })).getAllByRole("listitem");
    expect(stories.map((l) => l.textContent)).toEqual(["undatedHiddenDated the day you publish · 0 sectionsEdit", "newerWomen20 Dec 2026 · 0 sectionsEdit", "older10 Dec 2026 · 0 sectionsEdit"]);
    expect(within(screen.getByRole("list", { name: "Pages" })).getAllByRole("link").map((l) => l.getAttribute("href"))).toEqual(["/pages/home", "/pages/women", "/pages/about", "/pages/once"]);
    expect(screen.getByRole("link", { name: "Write the line under its title" })).toHaveAttribute("href", "/site?part=words#frame");
  });

  it("says when there are no other pages and when the home still uses the old text", async () => {
    stubApi([getSite([200, site({ pages: { home: { sections: [] }, list: [] } })])]);
    show();
    expect(await screen.findByText(/No other pages yet/)).toBeInTheDocument();
    expect(screen.getByText(/Uses the home text set in Site/)).toBeInTheDocument();
  });

  it("says saved changes are not on the store yet, and leads a person who may publish to it", async () => {
    granted = ["content.view", "content.edit", "publish.run"];
    stubApi([getSite([200, site()])]);
    show();
    expect(await screen.findByText("Saved changes are not on the store yet.")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Review and publish" })).toHaveAttribute("href", "/site?publish=1");
  });

  it("tells a person who may not publish who does", async () => {
    granted = ["content.view"];
    stubApi([getSite([200, site()])]);
    show();
    expect(await screen.findByText("An owner, admin or editor publishes them.")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Review and publish" })).not.toBeInTheDocument();
  });

  it("shows no notice when the draft is the same as the store", async () => {
    stubApi([getSite([200, site({ draft_revision: null })])]);
    show();
    await screen.findByRole("list", { name: "Pages" });
    expect(screen.queryByText("Saved changes are not on the store yet.")).not.toBeInTheDocument();
  });

  it("offers a retry when it did not load", async () => {
    stubApi([getSite(error(500, "INTERNAL", "Something went wrong."))]);
    show();
    expect(await screen.findByText("The pages did not load")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
  });

  it("hides New page without content.edit, and offers View instead of Edit", async () => {
    granted = ["content.view"];
    stubApi([getSite([200, site()])]);
    show();
    await screen.findByRole("list", { name: "Pages" });
    expect(screen.queryByRole("button", { name: "New page" })).not.toBeInTheDocument();
    expect(screen.queryAllByRole("link", { name: /^Edit / })).toHaveLength(0);
    expect(screen.getAllByRole("link", { name: /^View / }).length).toBeGreaterThan(0);
  });

  it("makes a new hidden page from a title, with its address following the title, and opens it", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([getSite([200, site()]), (url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? ([200, site({ draft_revision: 4 })] as [number, unknown]) : undefined)]);
    show();
    await user.click(await screen.findByRole("button", { name: "New page" }));
    await user.type(screen.getByLabelText("Title"), "Shipping and returns");
    expect(screen.getByLabelText("Web address")).toHaveValue("shipping-and-returns");
    await user.click(screen.getByRole("button", { name: "Create page" }));
    await waitFor(() => expect(push).toHaveBeenCalled());
    const body = JSON.parse(String(calls.find((c) => c.init.method === "PUT")?.init.body));
    expect(body.revision).toBe(3);
    expect(body.pages.list).toHaveLength(2);
    expect(body.pages.list[1]).toMatchObject({ slug: "shipping-and-returns", title: "Shipping and returns", hidden: true, sections: [] });
    expect(push).toHaveBeenCalledWith(`/pages/${body.pages.list[1].id}`);
    // The list stays alive behind the new page: coming back must not find the form open, or its words still in it.
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
    await user.click(screen.getByRole("button", { name: "New page" }));
    expect(screen.getByLabelText("Title")).toHaveValue("");
    expect(screen.queryByText(/already has this web address/)).not.toBeInTheDocument();
  });

  it("forgets the last problem when the form is closed", async () => {
    granted = ["content.view", "content.edit"];
    const user = userEvent.setup();
    stubApi([getSite([200, site()]), (_, init) => (init.method === "PUT" ? error(409, "STALE_VERSION", "Stale.") : undefined)]);
    show();
    await user.click(await screen.findByRole("button", { name: "New page" }));
    await user.type(screen.getByLabelText("Title"), "Care guide");
    await user.click(screen.getByRole("button", { name: "Create page" }));
    expect(await screen.findByText(/Someone else changed the site content/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
    await user.click(screen.getByRole("button", { name: "New page" }));
    expect(screen.queryByText(/Someone else changed the site content/)).not.toBeInTheDocument();
  });

  it("starts a common page in one tap and hides the starts already made", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([getSite([200, site()]), (url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? ([200, site({ draft_revision: 4 })] as [number, unknown]) : undefined)]);
    show();
    await user.click(await screen.findByRole("button", { name: "New page" }));
    const starts = screen.getByRole("group", { name: "Start from" });
    expect(within(starts).queryByRole("button", { name: "Our story" })).not.toBeInTheDocument();
    await user.click(within(starts).getByRole("button", { name: "Size guide" }));
    expect(screen.getByLabelText("Title")).toHaveValue("Size guide");
    expect(screen.getByLabelText("Web address")).toHaveValue("size-guide");
    expect(within(starts).getByRole("button", { name: "Size guide" })).toHaveAttribute("aria-pressed", "true");
    await user.click(screen.getByRole("button", { name: "Create page" }));
    await waitFor(() => expect(push).toHaveBeenCalled());
    const body = JSON.parse(String(calls.find((c) => c.init.method === "PUT")?.init.body));
    expect(body.pages.list[1]).toMatchObject({ slug: "size-guide", title: "Size guide", hidden: true, sections: [] });
  });

  it("refuses a reserved or taken address without calling the server", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([getSite([200, site()])]);
    show();
    await user.click(await screen.findByRole("button", { name: "New page" }));
    await user.type(screen.getByLabelText("Title"), "Contact");
    await user.click(screen.getByRole("button", { name: "Create page" }));
    expect(screen.getByText("The store already uses this web address. Choose another.")).toBeInTheDocument();
    await user.clear(screen.getByLabelText("Web address"));
    await user.type(screen.getByLabelText("Web address"), "our-story");
    await user.click(screen.getByRole("button", { name: "Create page" }));
    expect(screen.getByText("Another page already has this web address.")).toBeInTheDocument();
    expect(calls.filter((c) => c.init.method === "PUT")).toHaveLength(0);
  });
});

describe("skeletons", () => {
  it("mirror the list rows and the editor cards", () => {
    const { container, rerender } = render(<PagesListSkeleton />);
    expect(container.querySelectorAll("[data-slot=skeleton]").length).toBeGreaterThanOrEqual(8);
    rerender(<PageEditorSkeleton />);
    expect(screen.getByLabelText("Loading the page")).toHaveAttribute("aria-busy", "true");
  });

  it("leaves out the page details card for the home page", () => {
    const { container, rerender } = render(<PageEditorSkeleton />);
    const withSettings = container.querySelectorAll("[data-slot=skeleton]").length;
    rerender(<PageEditorSkeleton isHome />);
    expect(container.querySelectorAll("[data-slot=skeleton]").length).toBeLessThan(withSettings);
  });
});
