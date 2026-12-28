import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { siteSchema, type Site } from "@/features/site/api/schemas";
import { error, stubApi } from "@/test/api-mock";

import { PageEditor } from "./page-editor";

let granted: string[] = [];
const push = vi.fn();
const replace = vi.fn();
let search = "";
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push, replace }), usePathname: () => "/pages/p_story001", useSearchParams: () => new URLSearchParams(search) }));

const FULL = ["content.view", "content.edit", "publish.run"];
const PRODUCTS = { items: [{ id: "x1", name: "Classic belt", slug: "classic-belt", status: "active", variant_count: 1, available_total: 3, stock_state: "ok", updated_at: "2026-11-01T10:00:00Z" }], total: 1, page: 1, size: 100 };

const SECTIONS = [
  { id: "s_hero0001", type: "hero", headline: "Boots made to last", body: "", cta: null, hat: true },
  { id: "s_text0001", type: "text", heading: "Our story", body: "Made by hand.", align: "left" },
  { id: "s_band0001", type: "band" },
];

function site(over: Record<string, unknown> = {}, sections: unknown[] = SECTIONS): Site {
  return siteSchema.parse({
    home: { headline: "Home headline", body: "Text", eyebrow: "Autumn" },
    pages: { home: { sections: [] }, list: [{ id: "p_story001", slug: "our-story", title: "Our story", hidden: false, seo: { title: "", description: "" }, sections }, { id: "p_other001", slug: "shipping", title: "Shipping", sections: [] }] },
    draft_revision: 4,
    published_version: 1,
    readiness: [],
    ...over,
  });
}

function show(s: Site, id = "p_story001") {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <PageEditor site={s} id={id} />
    </QueryClientProvider>,
  );
}

const products = (url: string) => (url.includes("/v1/products") ? ([200, PRODUCTS] as [number, unknown]) : undefined);
const savePut = (reply: [number, unknown]) => (url: string, init: RequestInit) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? reply : undefined);

beforeEach(() => {
  granted = FULL;
  push.mockClear();
  replace.mockClear();
  search = "";
});
afterEach(() => vi.unstubAllGlobals());

describe("the page settings", () => {
  it("shows the title, address and letter counts for the search fields", async () => {
    stubApi([products]);
    show(site());
    expect(screen.getByLabelText("Title")).toHaveValue("Our story");
    expect(screen.getByLabelText("Web address")).toHaveValue("our-story");
    await userEvent.type(screen.getByLabelText("Search title"), "Hello");
    expect(screen.getByText("5 of 70")).toBeInTheDocument();
    expect(screen.getByText(/0 of 160/)).toBeInTheDocument();
  });
  it("says a hidden page is a page not found", async () => {
    stubApi([products]);
    show(site());
    await userEvent.click(screen.getByRole("switch", { name: /Shown on the store/ }));
    expect(screen.getByText(/Hidden. Shoppers get a page not found/)).toBeInTheDocument();
  });
  it("names a taken address and sends nothing", async () => {
    const { calls } = stubApi([products]);
    show(site());
    await userEvent.clear(screen.getByLabelText("Web address"));
    await userEvent.type(screen.getByLabelText("Web address"), "shipping");
    await userEvent.click(screen.getByRole("button", { name: "Save draft" }));
    expect(screen.getByText("Another page already has this web address.")).toBeInTheDocument();
    expect(calls.filter((c) => c.init.method === "PUT")).toHaveLength(0);
  });
});

describe("the Journal story", () => {
  const cover = { id: "cover", type: "photo", asset_id: "018f0000-0000-7000-8000-0000000000aa", image: "https://media.example/a.webp", alt: "A felt hat", focus: { x: 40, y: 60 } };
  const withStory = (story: unknown) => site({ pages: { home: { sections: [] }, list: [{ id: "p_story001", slug: "hat-size", title: "Hat size", sections: [], story }] } });
  const sent = (calls: { init: RequestInit }[]) => JSON.parse(String(calls.find((c) => c.init.method === "PUT")!.init.body)).pages.list[0];

  it("makes a page a story and saves its excerpt", async () => {
    const { calls } = stubApi([products, savePut([200, withStory({ on: true, excerpt: "How to measure.", cover: { id: "cover", type: "photo" } })])]);
    show(site());
    expect(screen.queryByLabelText("Excerpt")).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole("switch", { name: "Not a Journal story." }));
    await userEvent.type(await screen.findByLabelText("Excerpt"), "How to measure.");
    await userEvent.click(screen.getByRole("button", { name: "Save draft" }));
    await screen.findByText("Draft saved");
    expect(sent(calls).story).toEqual({ on: true, date: "", excerpt: "How to measure.", cover: { id: "cover", type: "photo", hidden: false, asset_id: "", alt: "", caption: "", focus: { x: 50, y: 50 } } });
  });
  it("keeps the words when switched off", async () => {
    const story = { on: true, date: "2026-12-01", excerpt: "How to measure.", cover };
    const { calls } = stubApi([products, savePut([200, withStory({ ...story, on: false })])]);
    show(withStory(story));
    await userEvent.click(screen.getByRole("switch", { name: "A Journal story once published." }));
    await userEvent.click(screen.getByRole("button", { name: "Save draft" }));
    await screen.findByText("Draft saved");
    expect(sent(calls).story).toMatchObject({ on: false, date: "2026-12-01", excerpt: "How to measure.", cover: { asset_id: cover.asset_id, alt: "A felt hat" } });
  });
  it("puts a story in the women's Journal", async () => {
    const { calls } = stubApi([products, savePut([200, withStory({ on: true, cover, side: "women" })])]);
    show(withStory({ on: true, date: "2026-12-01", excerpt: "", cover }));
    expect(screen.getByRole("radio", { name: "Both" })).toBeChecked();
    await userEvent.click(screen.getByRole("radio", { name: "Women" }));
    await userEvent.click(screen.getByRole("button", { name: "Save draft" }));
    await screen.findByText("Draft saved");
    expect(sent(calls).story.side).toBe("women");
  });
  it("puts a server refusal beside the date", async () => {
    stubApi([products, savePut(error(400, "VALIDATION", "Please check the highlighted fields.", { "pages.list.0.story.date": "Choose today or an earlier day." }))]);
    show(withStory({ on: true, date: "2026-12-01", excerpt: "", cover }));
    await userEvent.type(screen.getByLabelText("Excerpt"), "Hi");
    await userEvent.click(screen.getByRole("button", { name: "Save draft" }));
    expect(await screen.findByText("Choose today or an earlier day.")).toBeInTheDocument();
  });
  it("only shows the story to a role that cannot edit", () => {
    granted = ["content.view"];
    stubApi([products]);
    show(withStory({ on: true, date: "2026-12-01", excerpt: "How to measure.", cover }));
    expect(screen.getByRole("switch", { name: /Journal story/ })).toHaveAttribute("aria-disabled", "true");
    expect(screen.getByLabelText("Excerpt")).toBeDisabled();
  });
});

describe("the women's front page", () => {
  it("starts from what the store shows, and is saved beside the home page", async () => {
    const { calls } = stubApi([products, savePut([200, site()])]);
    show(site({ women: { state: "team", title: "For women", nav: [], description: "" } }), "women");
    expect(screen.queryByRole("heading", { name: "Page details" })).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: /Who sees the women's side/ })).toHaveAttribute("href", "/site?part=women");
    await userEvent.click(screen.getByRole("button", { name: "Use those as sections" }));
    await userEvent.click(screen.getByRole("button", { name: "Edit trending section 2" }));
    expect(screen.getByRole("link", { name: /in Trending/ })).toHaveAttribute("href", "/trending?side=women");
    await userEvent.click(screen.getByRole("button", { name: "Add section" }));
    const sheet = await screen.findByRole("dialog");
    expect(within(sheet).getByRole("button", { name: /^Journal/ })).toBeInTheDocument();
    expect(within(sheet).queryByRole("button", { name: /^Door to Women/ })).not.toBeInTheDocument();
    await userEvent.click(within(sheet).getByRole("button", { name: /^Journal/ }));
    await userEvent.click(screen.getByRole("button", { name: "Save draft" }));
    await screen.findByText("Draft saved");
    const { pages } = JSON.parse(String(calls.find((c) => c.init.method === "PUT")!.init.body));
    expect(pages.women.sections.map((s: { type: string }) => s.type)).toEqual(["hero", "trending", "lookbook", "products", "journal"]);
    expect(pages.home.sections).toEqual([]);
  });
});

describe("sections", () => {
  it("lists the sections in order with a line about each", () => {
    stubApi([products]);
    show(site());
    const list = screen.getByRole("list", { name: "Sections of the page" });
    const rows = within(list).getAllByRole("listitem");
    expect(rows).toHaveLength(3);
    expect(within(rows[0]).getByText("Boots made to last")).toBeInTheDocument();
    expect(within(rows[1]).getByText("Our story")).toBeInTheDocument();
    expect(within(rows[2]).getByText("A line of product names")).toBeInTheDocument();
  });

  it("adds a section from the sheet, opens it, and offers only what the page can still take", async () => {
    const user = userEvent.setup();
    stubApi([products]);
    show(site());
    await user.click(screen.getByRole("button", { name: "Add section" }));
    const sheet = await screen.findByRole("dialog");
    for (const label of ["Hero", "Band", "Featured product", "Products", "Trending", "Photo", "Text"]) expect(within(sheet).getByText(label)).toBeInTheDocument();
    expect(within(sheet).getByRole("button", { name: /Hero/ })).toBeDisabled();
    expect(within(sheet).getByText("A page can have only one hero section.")).toBeInTheDocument();
    await user.click(within(sheet).getByRole("button", { name: /Trending/ }));
    const rows = within(screen.getByRole("list", { name: "Sections of the page" })).getAllByRole("listitem");
    expect(rows).toHaveLength(4);
    expect(within(rows[3]).getByText("The trending rail")).toBeInTheDocument();
    expect(screen.getByText("Unsaved changes")).toBeInTheDocument();
  });

  it("moves a section down and keeps the focus on the button pressed", async () => {
    const user = userEvent.setup();
    stubApi([products]);
    show(site());
    const down = screen.getByRole("button", { name: "Move Hero section 1 down" });
    await user.click(down);
    const rows = within(screen.getByRole("list", { name: "Sections of the page" })).getAllByRole("listitem");
    expect(within(rows[0]).getByText("Our story")).toBeInTheDocument();
    expect(within(rows[1]).getByText("Boots made to last")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /^Move Hero section \d down$/ })).toHaveFocus();
  });

  it("moves a section up", async () => {
    const user = userEvent.setup();
    stubApi([products]);
    show(site());
    await user.click(screen.getByRole("button", { name: "Move Band section 3 up" }));
    const rows = within(screen.getByRole("list", { name: "Sections of the page" })).getAllByRole("listitem");
    expect(within(rows[1]).getByText("A line of product names")).toBeInTheDocument();
  });

  it("hides and removes a section", async () => {
    const user = userEvent.setup();
    stubApi([products]);
    show(site());
    await user.click(screen.getByRole("button", { name: "Edit text section 2" }));
    await user.click(screen.getByRole("button", { name: "Hide text section 2" }));
    expect(screen.getByText("Hidden")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Show text section 2" })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Remove text section 2" }));
    expect(within(screen.getByRole("list", { name: "Sections of the page" })).getAllByRole("listitem")).toHaveLength(2);
  });

  it("checks a half button before saving and sends nothing", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([products]);
    show(site());
    await user.click(screen.getByRole("button", { name: "Edit text section 2" }));
    await user.type(screen.getByLabelText("Button text"), "Shop");
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    expect(screen.getByText(/Add the link the button goes to/)).toBeInTheDocument();
    expect(calls.filter((c) => c.init.method === "PUT")).toHaveLength(0);
  });
});

describe("saving", () => {
  it("saves the whole pages document under the revision and says so", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([products, savePut([200, site({ draft_revision: 5 })])]);
    show(site());
    await user.click(screen.getByRole("button", { name: "Move Hero section 1 down" }));
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    await waitFor(() => expect(screen.getByText("Draft saved")).toBeInTheDocument());
    const body = JSON.parse(String(calls.find((c) => c.init.method === "PUT")?.init.body));
    expect(body.revision).toBe(4);
    expect(Object.keys(body).sort()).toEqual(["pages", "revision"]);
    expect(body.pages.list[0].sections.map((s: { id: string }) => s.id)).toEqual(["s_text0001", "s_hero0001", "s_band0001"]);
    expect(body.pages.list).toHaveLength(2);
  });

  it("locks the fields while the save is on its way, so nothing typed is lost", async () => {
    const user = userEvent.setup();
    let release: (r: [number, unknown]) => void = () => {};
    const slow = (url: string, init: RequestInit) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? new Promise<[number, unknown]>((res) => (release = res)) : undefined);
    stubApi([products, slow]);
    show(site());
    await user.click(screen.getByRole("button", { name: "Edit hero section 1" }));
    await user.type(screen.getByLabelText("Title"), "!");
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    await waitFor(() => expect(screen.getByLabelText("Headline")).toBeDisabled());
    expect(screen.getByLabelText("Title")).toBeDisabled();
    release([200, site({ draft_revision: 5 })]);
    await waitFor(() => expect(screen.getByLabelText("Headline")).toBeEnabled());
  });

  it("keeps a card with a refusal open and offers no Close for it", async () => {
    const user = userEvent.setup();
    stubApi([products]);
    show(site());
    await user.click(screen.getByRole("button", { name: "Edit text section 2" }));
    await user.type(screen.getByLabelText("Button text"), "Shop");
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    expect(screen.queryByRole("button", { name: "Close text section 2" })).not.toBeInTheDocument();
    expect(screen.getByLabelText("Button text")).toBeInTheDocument();
  });

  it("puts a server refusal on the right row and opens that card", async () => {
    const user = userEvent.setup();
    stubApi([products, savePut(error(400, "VALIDATION", "Please check the highlighted fields.", { "pages.list.0.sections.1.body": "Keep the text to 2000 characters or fewer.", "pages.list.1.slug": "Taken." }))]);
    show(site());
    await user.type(screen.getByLabelText("Title"), "!");
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    // The error names section 2 of the saved order, which is the text section, and its card is open.
    const text = await screen.findByText("Keep the text to 2000 characters or fewer.");
    expect(text.closest("[data-section-id]")).toHaveAttribute("data-section-id", "s_text0001");
    expect(screen.getByText("Taken.")).toBeInTheDocument();
    expect(screen.getByText("Some fields need a look. They are marked above.")).toBeInTheDocument();
  });

  it("asks to reload on a stale revision and keeps the typed text", async () => {
    const user = userEvent.setup();
    stubApi([products, savePut(error(409, "STALE_VERSION", "Changed."))]);
    show(site());
    await user.type(screen.getByLabelText("Title"), "!");
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    expect(await screen.findByText("Someone else changed the site content")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.getByLabelText("Title")).toHaveValue("Our story!");
  });

  it("turns Publish off while there is unsaved text", async () => {
    const user = userEvent.setup();
    stubApi([products]);
    show(site());
    expect(screen.getByRole("button", { name: /Publish/ })).toBeEnabled();
    await user.type(screen.getByLabelText("Title"), "!");
    expect(screen.getByRole("button", { name: /Publish/ })).toBeDisabled();
    expect(screen.getByText("Save the draft first, then publish.")).toBeInTheDocument();
  });

  it("warns before the tab closes with unsaved text", async () => {
    const user = userEvent.setup();
    stubApi([products]);
    show(site());
    const clean = new Event("beforeunload", { cancelable: true });
    window.dispatchEvent(clean);
    expect(clean.defaultPrevented).toBe(false);
    await user.type(screen.getByLabelText("Title"), "!");
    const dirty = new Event("beforeunload", { cancelable: true });
    window.dispatchEvent(dirty);
    expect(dirty.defaultPrevented).toBe(true);
  });

  it("is read only without content.edit", () => {
    granted = ["content.view"];
    stubApi([products]);
    show(site());
    expect(screen.getByText("Your role can look at the pages but not change them.")).toBeInTheDocument();
    expect(screen.getByLabelText("Title")).toBeDisabled();
    expect(screen.queryByRole("button", { name: "Add section" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Save draft" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Move/ })).not.toBeInTheDocument();
    // Sections open to be read, so the button says View, never Edit.
    expect(screen.queryAllByRole("button", { name: /^Edit .* section/ })).toHaveLength(0);
    expect(screen.getAllByRole("button", { name: /^View .* section/ }).length).toBeGreaterThan(0);
  });

  it("deletes the page with a confirmation, saving the document without it", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([products, savePut([200, site({ draft_revision: 5 })])]);
    show(site());
    await user.click(screen.getByRole("button", { name: "Delete this page" }));
    await user.click(screen.getByRole("button", { name: "Delete page" }));
    await waitFor(() => expect(push).toHaveBeenCalledWith("/pages"));
    const body = JSON.parse(String(calls.find((c) => c.init.method === "PUT")?.init.body));
    expect(body.pages.list.map((p: { id: string }) => p.id)).toEqual(["p_other001"]);
  });
});

describe("the home page", () => {
  it("offers today's home text as sections when it has none, then saves them", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([products, savePut([200, site()])]);
    show(site(), "home");
    expect(screen.queryByLabelText("Web address")).not.toBeInTheDocument();
    await waitFor(() => expect(screen.getByRole("button", { name: "Use the home text as sections" })).toBeEnabled());
    await user.click(screen.getByRole("button", { name: "Use the home text as sections" }));
    const rows = within(screen.getByRole("list", { name: "Sections of the page" })).getAllByRole("listitem");
    expect(rows.map((r) => r.querySelector("p")?.textContent)).toEqual(["Hero", "Trending", "Featured product", "Products", "Band"]);
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    await waitFor(() => expect(calls.some((c) => c.init.method === "PUT")).toBe(true));
    const body = JSON.parse(String(calls.find((c) => c.init.method === "PUT")?.init.body));
    expect(body.pages.home.sections[0]).toMatchObject({ type: "hero", headline: "Home headline", hat: true });
    expect(body.pages.home.sections[2]).toMatchObject({ type: "featured", product_slug: "classic-belt" });
  });

  it("marks the sections that play as the new store's story reel, and only on the home page", async () => {
    stubApi([products]);
    const reel = [
      { id: "s_hero0002", type: "hero", headline: "Made slowly", body: "", cta: null, hat: false },
      { id: "s_feat0001", type: "featured", product_slug: "classic-belt" },
      { id: "s_band0002", type: "band" },
    ];
    show(site({ pages: { home: { sections: reel }, list: [] } }), "home");
    expect(await screen.findAllByText("These play as one story reel in the new store")).toHaveLength(2);
  });
});

it("never marks a story reel on other pages", async () => {
  stubApi([products]);
  show(site({}, [{ id: "s_feat0002", type: "featured", product_slug: "classic-belt" }]));
  await screen.findByLabelText("Title");
  expect(screen.queryByText("These play as one story reel in the new store")).not.toBeInTheDocument();
});

const LINK = "https://store.test/preview?t=abc";
const previewPost = (reply: [number, unknown] = [200, { url: LINK, expires_at: "2026-11-14T10:15:00Z" }]) => (url: string, init: RequestInit) => (url.endsWith("/v1/site/preview-link") && init.method === "POST" ? reply : undefined);

describe("Preview on the store", () => {
  let tab: { closed: boolean; opener: unknown; location: { href: string }; close: ReturnType<typeof vi.fn>; document: { title: string; body: { textContent: string } } };
  beforeEach(() => {
    tab = { closed: false, opener: {}, location: { href: "" }, close: vi.fn(), document: { title: "", body: { textContent: "" } } };
    vi.stubGlobal("open", vi.fn(() => tab));
  });

  it("opens the saved draft in a new tab without saving when nothing changed", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([products, previewPost()]);
    show(site());
    await user.click(screen.getByRole("button", { name: "Preview on the store" }));
    await waitFor(() => expect(tab.location.href).toBe(LINK));
    expect(calls.filter((c) => c.init.method === "PUT")).toHaveLength(0);
  });
  it("saves the typed changes first, then opens the preview", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([products, savePut([200, site({ draft_revision: 5 })]), previewPost()]);
    show(site());
    await user.type(screen.getByLabelText("Title"), "!");
    await user.click(screen.getByRole("button", { name: "Preview on the store" }));
    await waitFor(() => expect(tab.location.href).toBe(LINK));
    const writes = calls.filter((c) => c.init.method === "PUT" || c.url.endsWith("/preview-link")).map((c) => c.init.method);
    expect(writes).toEqual(["PUT", "POST"]);
  });
  it("does not open anything when a field needs a look", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([products, previewPost()]);
    show(site());
    await user.clear(screen.getByLabelText("Web address"));
    await user.type(screen.getByLabelText("Web address"), "shipping");
    await user.click(screen.getByRole("button", { name: "Preview on the store" }));
    await waitFor(() => expect(tab.close).toHaveBeenCalled());
    expect(calls.some((c) => c.url.endsWith("/preview-link"))).toBe(false);
    expect(screen.getByText("Some fields need a look. They are marked above.")).toBeInTheDocument();
  });
  it("says in the bar when there is nothing to preview", async () => {
    const user = userEvent.setup();
    stubApi([products, previewPost(error(409, "NOTHING_TO_PREVIEW", "x"))]);
    show(site());
    await user.click(screen.getByRole("button", { name: "Preview on the store" }));
    expect(await screen.findByText(/nothing to preview yet/i)).toBeInTheDocument();
    expect(tab.close).toHaveBeenCalled();
  });
  it("is off without content.edit", () => {
    granted = ["content.view"];
    stubApi([products]);
    show(site());
    expect(screen.getByRole("button", { name: "Preview on the store" })).toBeDisabled();
  });
});

describe("?publish=1", () => {
  it("opens the Publish dialog once and removes the parameter", async () => {
    search = "publish=1";
    stubApi([products]);
    show(site());
    expect(await screen.findByRole("heading", { name: /^Publish site content/ })).toBeInTheDocument();
    expect(replace).toHaveBeenCalledTimes(1);
    expect(replace).toHaveBeenCalledWith("/pages/p_story001");
  });
  it("does not open it without the parameter", () => {
    stubApi([products]);
    show(site());
    expect(screen.queryByRole("heading", { name: /^Publish site content/ })).not.toBeInTheDocument();
    expect(replace).not.toHaveBeenCalled();
  });
  it("only removes the parameter when there is nothing to publish", () => {
    search = "publish=1";
    stubApi([products]);
    show(site({ draft_revision: null }));
    expect(screen.queryByRole("heading", { name: /^Publish site content/ })).not.toBeInTheDocument();
    expect(replace).toHaveBeenCalledWith("/pages/p_story001");
  });
});

describe("dragging sections", () => {
  const many = (n: number) => Array.from({ length: n }, (_, i) => ({ id: `s_band${String(i).padStart(4, "0")}`, type: "band" }));
  it("offers a handle on each section while there are fewer than 10, next to the Move buttons", () => {
    stubApi([products]);
    show(site());
    expect(document.querySelectorAll("[data-drag-handle]")).toHaveLength(3);
    expect(screen.getByRole("button", { name: /Move .* section 1 down/ })).toBeInTheDocument();
  });
  it("has no handles from 10 sections on, but keeps the Move buttons", () => {
    stubApi([products]);
    show(site({}, many(10)));
    expect(document.querySelectorAll("[data-drag-handle]")).toHaveLength(0);
    expect(screen.getAllByRole("button", { name: /^Move .* section \d+ (up|down)$/ })).toHaveLength(20);
  });
  it("has no handles without content.edit", () => {
    granted = ["content.view"];
    stubApi([products]);
    show(site());
    expect(document.querySelectorAll("[data-drag-handle]")).toHaveLength(0);
  });
});

describe("the partners switch", () => {
  const PEOPLE = [
    { id: "s_text0001", type: "text", heading: "The partners", body: "", align: "center" },
    { id: "s_pers0001", type: "person", heading: "Harman Dhindsa", eyebrow: "Partner", image: "https://media.example/h.webp", alt: "Harman" },
    { id: "s_pers0002", type: "person", heading: "Simran Dhindsa", eyebrow: "Partner", image: "https://media.example/s.webp", alt: "Simran" },
  ];
  const partners = () => screen.getByRole("switch", { name: /Show the partners/ });

  it("is not there on a page without partner profiles", () => {
    stubApi([products]);
    show(site());
    expect(screen.queryByRole("switch", { name: /Show the partners/ })).not.toBeInTheDocument();
  });

  it("hides every partner at once and the save sends them hidden, the text stays", async () => {
    const { calls } = stubApi([products, savePut([200, site({ draft_revision: 5 }, PEOPLE)])]);
    show(site({}, PEOPLE));
    expect(partners()).toBeChecked();
    await userEvent.click(partners());
    expect(partners()).not.toBeChecked();
    expect(screen.getByText("The partner profiles are kept here but left off the store.")).toBeInTheDocument();
    expect(screen.getAllByText("Hidden")).toHaveLength(2);
    await userEvent.click(screen.getByRole("button", { name: "Save draft" }));
    await waitFor(() => expect(calls.some((c) => c.init.method === "PUT")).toBe(true));
    const body = JSON.parse(String(calls.find((c) => c.init.method === "PUT")!.init.body));
    const sent = body.pages.list.find((p: { id: string }) => p.id === "p_story001").sections;
    expect(sent.map((s: { id: string; hidden: boolean }) => [s.id, s.hidden])).toEqual([
      ["s_text0001", false],
      ["s_pers0001", true],
      ["s_pers0002", true],
    ]);
  });

  it("says when only some are hidden, and one switch shows them all", async () => {
    stubApi([products]);
    show(site({}, [PEOPLE[1], { ...PEOPLE[2], hidden: true }]));
    expect(partners()).not.toBeChecked();
    expect(screen.getByText("Some partner profiles are hidden. Switch on to show them all.")).toBeInTheDocument();
    await userEvent.click(partners());
    expect(partners()).toBeChecked();
    expect(screen.queryByText("Hidden")).not.toBeInTheDocument();
  });

  it("cannot be changed by a role that only looks at pages", async () => {
    granted = ["content.view"];
    stubApi([products]);
    show(site({}, PEOPLE));
    expect(partners()).toHaveAttribute("aria-disabled", "true");
    await userEvent.click(partners());
    expect(partners()).toBeChecked();
    expect(screen.getByText("Your role can look at the pages but not change them.")).toBeInTheDocument();
  });
});
