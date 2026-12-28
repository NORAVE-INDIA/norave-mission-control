import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { error, stubApi } from "@/test/api-mock";
import { linksRoute } from "@/test/store-link";

import { siteSchema, type Site } from "../api/schemas";
import { goTo, push, replace } from "@/test/next-nav";

import { trimApp } from "../lib/app-form";
import { SiteEditor } from "./site-editor";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
// The Blinking Dot on the design card reads the news feed; these tests count calls to the server, so it stays quiet.
vi.mock("@/features/news/api/hooks", () => ({ useNews: () => ({ data: undefined }), useMarkSeen: () => ({ mutate: vi.fn() }) }));
vi.mock("next/navigation", async () => (await import("@/test/next-nav")).nav);

const FULL = ["content.view", "content.edit", "publish.run"];
const HERO = { asset_id: "a1", url: "https://m.test/a.webp", alt: "A tan boot", focus: { x: 50, y: 50 } };

function site(over: Record<string, unknown> = {}, home: Record<string, unknown> = {}): Site {
  return siteSchema.parse({ seo: { title: "NORAVE", title_template: "%s | NORAVE", description: "" }, brand: { name: "NORAVE", tagline: "" }, home: { eyebrow: "Autumn", headline: "Boots made to last", body: "Hand finished.", cta: null, hero: HERO, ...home }, draft_revision: null, published_version: 1, has_unpublished_changes: false, readiness: [], ...over });
}

function siteJson(over: Record<string, unknown> = {}) {
  return site(over);
}

function show(s: Site) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <SiteEditor site={s} />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  goTo("/site?part=home");
  granted = FULL;
  replace.mockClear();
  push.mockClear();
});
afterEach(() => vi.unstubAllGlobals());

describe("site editor fields", () => {
  it("shows a counter and a kind message past a limit", async () => {
    stubApi([]);
    show(site());
    expect(screen.getByLabelText("Headline")).toHaveValue("Boots made to last");
    fireEvent.change(screen.getByLabelText("Eyebrow"), { target: { value: "e".repeat(41) } });
    expect(screen.getByText("41 of 40")).toBeInTheDocument();
    expect(screen.getByText("Keep the eyebrow to 40 characters or fewer. This is 41.")).toBeInTheDocument();
  });

  it("does not nag about a half button until a save is tried, then says what is missing and sends nothing", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([]);
    show(site());
    await user.type(screen.getByLabelText("Button text"), "Shop");
    expect(screen.queryByText(/Add the link the button goes to/)).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    expect(screen.getByText(/Add the link the button goes to/)).toBeInTheDocument();
    expect(calls).toHaveLength(0);
  });

  it("the button link is picked, and an outside address other than https cannot be used", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([linksRoute()]);
    show(site());
    await user.click(screen.getByLabelText("Button link"));
    const dialog = within(await screen.findByRole("dialog", { name: "Where this link goes" }));
    await user.type(dialog.getByLabelText("Or an address outside the store"), "javascript:alert(1)");
    expect(dialog.getByRole("button", { name: "Use this address" })).toBeDisabled();
    await user.click(await dialog.findByRole("button", { name: /^Shop\b/ }));
    expect(screen.getByLabelText("Button link")).toHaveTextContent("/shop");
    expect(calls.filter((c) => c.init.method !== "GET" && c.init.method !== undefined)).toHaveLength(0);
  });

  it("saves the draft with the revision, trimmed text and only the hero asset and focus", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? ([200, { ...site({ draft_revision: 2 }), home: { eyebrow: "Autumn", headline: "New headline", body: "Hand finished.", cta: null, hero: HERO } }] as [number, unknown]) : undefined)]);
    show(site());
    await user.clear(screen.getByLabelText("Headline"));
    await user.type(screen.getByLabelText("Headline"), " New headline ");
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    await waitFor(() => expect(screen.getByText("Draft saved")).toBeInTheDocument());
    const body = JSON.parse(String(calls[0].init.body));
    expect(body).toEqual({
      revision: null,
      home: { eyebrow: "Autumn", headline: "New headline", body: "Hand finished.", cta: null, hero: { asset_id: "a1", focus: { x: 50, y: 50 } } },
      // The footer travels with every save, unchanged here.
      footer: { note: "", social: [], columns: [] },
      announcement: { text: "", href: "", on: false },
      notice: { text: "", allow: "", day: "" }, notify: { button: "", line: "", done: "", size_button: "", size_line: "", size_done: "" },
      checkout: { lede: "", note1_title: "", note1_line: "", note2_title: "", note2_line: "", note3_title: "", note3_line: "", pay_line: "", gift_line: "", closing: "" },
      nav: [],
      brand: { name: "NORAVE", tagline: "" },
      fonts: { heading: "house", body: "inter" },
      theme: { greys: "neutral", accent: "red" },
      seo: { title: "NORAVE", title_template: "%s | NORAVE", description: "", ai_training_off: false, feed_off: false },
      mode: { state: "open", title: "", body: "" },
      // The new store's words travel with every save, unchanged here; the store design only when moved.
      frame: { dock_home: "", dock_offers: "", dock_bag: "", search_label: "", search_placeholder: "", promise_1: "", promise_2: "", promise_3: "", promise_4: "", code_arrived: "", stock_low: "", stock_left: "", offer_ends: "", delivery_1: "", delivery_2: "", delivery_3: "", delivery_4: "", delivery_read: "", preorder_promise: "", journal_intro: "", search_names: "" },
      app: trimApp({ on: false, words: {} }),
      redirects: [],
      contact: { email: "", phone: "", hours: "", questions: [] },
    });
  });
});

describe("focus point", () => {
  it("moves with a click on the photograph, and with the steppers", async () => {
    const user = userEvent.setup();
    stubApi([]);
    show(site());
    const rect = vi.spyOn(Element.prototype, "getBoundingClientRect").mockReturnValue({ left: 0, top: 0, width: 200, height: 100, right: 200, bottom: 100, x: 0, y: 0, toJSON: () => ({}) });
    await user.pointer({ keys: "[MouseLeft]", target: screen.getByRole("button", { name: /Place the focus point/ }), coords: { clientX: 50, clientY: 80 } });
    rect.mockRestore();
    expect(screen.getByLabelText("Focus X")).toHaveValue(25);
    expect(screen.getByLabelText("Focus Y")).toHaveValue(80);
    expect(screen.getByTestId("preview-desktop")).toHaveStyle({ objectPosition: "25% 80%" });
    await user.click(screen.getByRole("button", { name: "Focus X up by 5" }));
    expect(screen.getByLabelText("Focus X")).toHaveValue(30);
    await user.click(screen.getByRole("button", { name: "Focus Y down by 5" }));
    expect(screen.getByLabelText("Focus Y")).toHaveValue(75);
  });
  it("keeps the steppers inside 0 to 100", async () => {
    const user = userEvent.setup();
    stubApi([]);
    show(site({}, { hero: { ...HERO, focus: { x: 100, y: 0 } } }));
    expect(screen.getByRole("button", { name: "Focus X up by 5" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Focus Y down by 5" })).toBeDisabled();
    fireEvent.change(screen.getByLabelText("Focus X"), { target: { value: "250" } });
    expect(screen.getByLabelText("Focus X")).toHaveValue(100);
    await user.click(screen.getByRole("button", { name: "Remove" }));
    expect(screen.getByText("No photograph. The home page will show text only.")).toBeInTheDocument();
  });
  it("shows the alt text read only with a link to Media", () => {
    stubApi([]);
    show(site());
    expect(screen.getByText("Alt text: A tan boot")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Edit in Media" })).toHaveAttribute("href", "/media?asset=a1");
  });
});

describe("modes and guards", () => {
  it("is read only without content.edit, with a banner and no Save", () => {
    granted = ["content.view"];
    stubApi([]);
    show(site());
    expect(screen.getByText("Your role can look at the site content but not change it.")).toBeInTheDocument();
    expect(screen.getByLabelText("Headline")).toBeDisabled();
    expect(screen.queryByRole("button", { name: "Save draft" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Publish" })).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Version history" })).toBeInTheDocument();
  });
  it("shows its own state when nothing was ever published", () => {
    stubApi([]);
    show(site({ published_version: null }, { eyebrow: "", headline: "", body: "", hero: null }));
    expect(screen.getByText("The store has no home text yet. Write it and publish.")).toBeInTheDocument();
  });
  it("turns Publish off while there is unsaved text, and when there is no draft", async () => {
    const user = userEvent.setup();
    stubApi([]);
    show(site());
    expect(screen.getByRole("button", { name: /Publish/ })).toBeDisabled();
    await user.type(screen.getByLabelText("Eyebrow"), "!");
    expect(screen.getByText("Save the draft first, then publish.")).toBeInTheDocument();
  });
  it("warns before the tab closes with unsaved text", async () => {
    const user = userEvent.setup();
    stubApi([]);
    show(site());
    const clean = new Event("beforeunload", { cancelable: true });
    window.dispatchEvent(clean);
    expect(clean.defaultPrevented).toBe(false);
    await user.type(screen.getByLabelText("Eyebrow"), "!");
    const dirty = new Event("beforeunload", { cancelable: true });
    window.dispatchEvent(dirty);
    expect(dirty.defaultPrevented).toBe(true);
  });
  it("asks to reload on a stale revision, keeping the typed text on the page", async () => {
    const user = userEvent.setup();
    stubApi([(url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? error(409, "STALE_VERSION", "Changed.") : undefined)]);
    show(site());
    await user.type(screen.getByLabelText("Eyebrow"), "!");
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    expect(await screen.findByText("Someone else changed the site content")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.getByLabelText("Eyebrow")).toHaveValue("Autumn!");
  });
  it("opens the publish dialog with the unmet items as links", async () => {
    const user = userEvent.setup();
    stubApi([(url) => (url.includes("/diff") ? ([200, { from_label: "Live", to_label: "Draft", changes: [], unchanged_count: 0 }] as [number, unknown]) : undefined)]);
    show(site({ draft_revision: 3, readiness: [{ code: "NO_HEADLINE", message: "Write a headline.", section: "headline", level: "required" }] }));
    await user.click(screen.getByRole("button", { name: "Publish" }));
    expect(await screen.findByRole("heading", { name: "Publish site content" })).toBeInTheDocument();
    expect(screen.getAllByRole("link", { name: "Write a headline." }).length).toBeGreaterThan(0);
  });
});

describe("Preview on the store", () => {
  const LINK = "https://store.test/preview?t=abc";
  let tab: { closed: boolean; opener: unknown; location: { href: string }; close: ReturnType<typeof vi.fn>; document: { title: string; body: { textContent: string } } };
  beforeEach(() => {
    tab = { closed: false, opener: {}, location: { href: "" }, close: vi.fn(), document: { title: "", body: { textContent: "" } } };
    vi.stubGlobal("open", vi.fn(() => tab));
  });
  it("saves typed changes first, then opens the preview in a new tab", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? [200, siteJson({ draft_revision: 2 })] : url.endsWith("/preview-link") ? [200, { url: LINK, expires_at: "x" }] : undefined)]);
    show(site());
    await user.type(screen.getByLabelText("Eyebrow"), "!");
    await user.click(screen.getByRole("button", { name: "Preview on the store" }));
    await waitFor(() => expect(tab.location.href).toBe(LINK));
    expect(calls.map((c) => c.init.method)).toEqual(["PUT", "POST"]);
  });
  it("is off without content.edit", () => {
    granted = ["content.view"];
    show(site());
    expect(screen.getByRole("button", { name: "Preview on the store" })).toBeDisabled();
  });
});

describe("?publish=1", () => {
  it("opens the Publish dialog once and removes the parameter", async () => {
    goTo("/site?part=home&publish=1");
    stubApi([(url) => (url.includes("/diff") ? ([200, { from_label: "Live", to_label: "Draft", changes: [], unchanged_count: 0 }] as [number, unknown]) : undefined)]);
    show(site({ draft_revision: 3 }));
    expect(await screen.findByRole("heading", { name: /^Publish site content/ })).toBeInTheDocument();
    expect(replace).toHaveBeenCalledTimes(1);
    expect(replace).toHaveBeenCalledWith("/site?part=home");
  });
});

describe("the Site hub (E5)", () => {
  it("shows every part as a card with what it holds now, and no cards of the parts", () => {
    goTo("/site");
    show(site());
    const hub = screen.getByRole("list", { name: "Parts of the site" });
    const cards = within(hub).getAllByRole("link");
    expect(cards.map((a) => a.getAttribute("href"))).toEqual(["mode", "brand", "words", "menu", "home", "women", "look", "season", "emails", "seo", "redirects"].map((p) => `/site?part=${p}`));
    expect(within(hub).getByRole("link", { name: /^Home page/ })).toHaveTextContent("Boots made to last");
    expect(within(hub).getByRole("link", { name: /^Brand and contact/ })).toHaveTextContent("NORAVE");
    expect(screen.queryByRole("region", { name: "Home page" })).not.toBeInTheDocument();
  });

  it("keeps typed text across parts, marks its card Not saved, and saves it from anywhere", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? [200, site({ draft_revision: 1 }, { headline: "Boots made to last!" })] : undefined)]);
    show(site());
    await user.type(screen.getByLabelText("Headline"), "!");
    act(() => goTo("/site"));
    const home = await screen.findByRole("link", { name: /^Home page/ });
    expect(home).toHaveTextContent("Not saved");
    expect(screen.getByRole("link", { name: /^Look/ })).not.toHaveTextContent("Not saved");
    act(() => goTo("/site?part=home"));
    expect(await screen.findByLabelText("Headline")).toHaveValue("Boots made to last!");
    act(() => goTo("/site"));
    await screen.findByRole("list", { name: "Parts of the site" });
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    await waitFor(() => expect(calls.some((c) => c.url.endsWith("/v1/site/draft"))).toBe(true));
    expect(JSON.parse(String(calls.find((c) => c.url.endsWith("/v1/site/draft"))?.init.body)).home.headline).toBe("Boots made to last!");
  });

  it("opens the part that holds a card an old address points at", async () => {
    Element.prototype.scrollIntoView = vi.fn();
    goTo("/site#menu");
    show(site());
    await waitFor(() => expect(replace).toHaveBeenCalledWith("/site?part=menu#menu", { scroll: false }));
    expect(await screen.findByRole("region", { name: "Menu" })).toBeInTheDocument();
  });

  it("a readiness item on the hub opens its part and lands on the field", async () => {
    const user = userEvent.setup();
    Element.prototype.scrollIntoView = vi.fn();
    goTo("/site");
    show(site({ draft_revision: 2, readiness: [{ code: "NO_HEADLINE", message: "Add a headline.", section: "text", level: "required" }] }, { headline: "" }));
    await user.click(within(screen.getByRole("list", { name: "Before publishing" })).getByRole("link", { name: "Add a headline." }));
    expect(push).toHaveBeenCalledWith("/site?part=home", { scroll: false });
    await waitFor(() => expect(screen.getByLabelText("Headline")).toHaveFocus());
  });

  it("puts focus on the part's name when it opens, and back on its card on the way back", async () => {
    Element.prototype.scrollIntoView = vi.fn();
    goTo("/site");
    show(site());
    act(() => goTo("/site?part=look"));
    await waitFor(() => expect(within(screen.getByRole("navigation", { name: "Where you are" })).getByText("Look")).toHaveFocus());
    act(() => goTo("/site"));
    await waitFor(() => expect(screen.getByRole("link", { name: /^Look/ })).toHaveFocus());
  });

  it("names the part a refusal is in when it is not the one open", async () => {
    const user = userEvent.setup();
    stubApi([(url, init) => (url.endsWith("/v1/site/draft") && init.method === "PUT" ? error(400, "VALIDATION", "Please check the highlighted fields.", { "footer.note": "Keep the note shorter." }) : undefined)]);
    show(site());
    await user.type(screen.getByLabelText("Headline"), "!");
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    expect(await screen.findByText("Some fields need a look, in Menu and footer.")).toBeInTheDocument();
  });
});
