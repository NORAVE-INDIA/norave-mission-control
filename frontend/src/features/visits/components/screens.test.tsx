import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import { DemandView } from "./demand-view";
import { FunnelView } from "./funnel-view";
import { LiveView } from "./live-view";
import { VisitSheet } from "./visit-sheet";
import { VisitorsView } from "./visitors-view";

let role = "owner";
let query = "";
vi.mock("@/features/auth/components/session-provider", () => ({
  // Like the server: every role may look, only owner and admin may manage the device links.
  useSession: () => ({
    session: { user: { id: "u1", full_name: "Test Person", email: "t@example.invalid", role }, permissions: [] },
    can: (p: string) => p !== "analytics.manage" || role === "owner" || role === "admin",
  }),
}));
const replace = vi.fn();
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace }), usePathname: () => "/visitors", useSearchParams: () => new URLSearchParams(query) }));

const visit = (over: Record<string, unknown> = {}) => ({
  id: "v1",
  started_at: "2026-11-15T09:30:00Z",
  last_at: "2026-11-15T09:35:00Z",
  source: "instagram",
  campaign: "diwali",
  city: "Mumbai",
  region: "Maharashtra",
  device: "phone",
  landing_path: "/products/ranch-hat",
  last_path: "/bag",
  pages: 4,
  returning_visitor: true,
  consent: true,
  seconds: 260,
  ...over,
});

function show(ui: React.ReactNode) {
  render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>{ui}</QueryClientProvider>);
}

beforeEach(() => {
  role = "owner";
  query = "";
  replace.mockReset();
  window.history.replaceState(null, "", "/visitors");
});
afterEach(() => vi.unstubAllGlobals());

describe("Live", () => {
  it("shows who is on the store, the feed in IST and the device link card for an owner", async () => {
    stubApi([(url) => (url.includes("/v1/analytics/live") ? [200, { now: 1, visits: [visit()], feed: [{ at: "2026-11-15T09:35:00Z", visit_id: "v1", text: "Someone from Instagram added the Ranch Hat to the bag" }] }] : undefined)]);
    show(<LiveView />);
    expect(await screen.findByText("1 person is on the store.")).toBeInTheDocument();
    expect(screen.getAllByText("Instagram").length).toBeGreaterThan(0);
    expect(screen.getByText("3:05:00 PM")).toBeInTheDocument();
    expect(screen.getByText("Someone from Instagram added the Ranch Hat to the bag")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Make link" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Change the key" })).toBeInTheDocument();
  });

  it("says plainly when nobody is on the store, and hides the key change from an admin", async () => {
    role = "admin";
    stubApi([(url) => (url.includes("/v1/analytics/live") ? [200, { now: 0, visits: [], feed: [] }] : undefined)]);
    show(<LiveView />);
    expect(await screen.findByText("Nobody is on the store")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Make link" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Change the key" })).not.toBeInTheDocument();
  });

  it("hides the whole card from an editor", async () => {
    role = "editor";
    stubApi([(url) => (url.includes("/v1/analytics/live") ? [200, { now: 0, visits: [], feed: [] }] : undefined)]);
    show(<LiveView />);
    await screen.findByText("Nobody is on the store");
    expect(screen.queryByText("Do not count this device")).not.toBeInTheDocument();
  });

  it("makes a link and shows it with the plain line", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([
      (url) => (url.includes("/v1/analytics/live") ? [200, { now: 0, visits: [], feed: [] }] : undefined),
      (url, init) => (url.endsWith("/v1/analytics/team-link") && init.method === "POST" ? [200, { url: "https://store.example/t/abc" }] : undefined),
    ]);
    show(<LiveView />);
    await user.type(await screen.findByLabelText("Device name"), "Harman phone");
    await user.click(screen.getByRole("button", { name: "Make link" }));
    expect(await screen.findByDisplayValue("https://store.example/t/abc")).toBeInTheDocument();
    expect(screen.getByText("Open this link on the phone or laptop you want left out.")).toBeInTheDocument();
    expect(JSON.parse(String(calls.find((c) => c.url.endsWith("/team-link"))?.init.body))).toEqual({ label: "Harman phone" });
  });
});

describe("Visitors", () => {
  it("lists visits with place, device and the returning mark, and asks the server with the filters in the address", async () => {
    query = "source=instagram&device=phone&from=2026-11-10&to=2026-11-15";
    const { calls } = stubApi([(url) => (url.includes("/v1/analytics/visits?") ? [200, { visits: [visit()], total: 1 }] : undefined)]);
    show(<VisitorsView />);
    const table = await screen.findByRole("table", { name: "Visits" });
    expect(within(table).getByText("Mumbai, Maharashtra")).toBeInTheDocument();
    expect(within(table).getByText("Been here before")).toBeInTheDocument();
    expect(within(table).getByText("3:00 PM")).toBeInTheDocument();
    expect(within(table).getByText("4 min")).toBeInTheDocument();
    const url = calls.find((c) => c.url.includes("/v1/analytics/visits?"))?.url ?? "";
    expect(url).toContain("source=instagram");
    expect(url).toContain("device=phone");
    expect(url).toContain("from=2026-11-10");
    expect(screen.getByRole("button", { name: "Instagram", pressed: true })).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: /typed into Google/ })).not.toBeInTheDocument();
  });

  it("leads from Google's visits to what those people typed, for the same days", async () => {
    query = "source=google&from=2026-11-10&to=2026-11-15";
    stubApi([(url) => (url.includes("/v1/analytics/visits?") ? [200, { visits: [visit()], total: 1 }] : undefined)]);
    show(<VisitorsView />);
    expect(await screen.findByRole("link", { name: "See what they typed into Google" })).toHaveAttribute("href", "/google-search?from=2026-11-10&to=2026-11-15");
  });

  it("narrows to one thing people did in the season, from the season's result, and lets go of it", async () => {
    query = "did=midnight_seen&from=2026-12-24&to=2026-12-26";
    const { calls } = stubApi([(url) => (url.includes("/v1/analytics/visits?") ? [200, { visits: [], total: 0 }] : undefined)]);
    show(<VisitorsView />);
    expect(await screen.findByText("No visit matches")).toBeInTheDocument();
    expect(calls.find((c) => c.url.includes("/v1/analytics/visits?"))?.url).toContain("did=midnight_seen");
    expect(screen.getByRole("button", { name: "Saw midnight through", pressed: true })).toBeInTheDocument();
    window.history.replaceState(null, "", `/visitors?${query}`);
    await userEvent.click(screen.getByRole("button", { name: "Show every visit" }));
    expect(window.location.search).not.toContain("did=");
  });

  it("counts the men's and the women's side, a visit to both in each, and every number opens its list", async () => {
    query = "from=2026-12-28&to=2026-12-30";
    const rows = [["men", 20], ["women", 34], ["both", 15], ["none", 3]].map(([key, visits]) => ({ key, label: key, visits, product_visits: 0, joins: 0, top_product: null }));
    stubApi([
      (url) => (url.includes("by=side") ? [200, { by: "side", threshold: 100, rows }] : undefined),
      (url) => (url.includes("/v1/analytics/visits?") ? [200, { visits: [visit({ side: "both" })], total: 1 }] : undefined),
    ]);
    show(<VisitorsView />);
    const his = await screen.findByRole("link", { name: /Men's side/ });
    const hers = screen.getByRole("link", { name: /Women's side/ });
    await waitFor(() => expect(his).toHaveTextContent("35"));
    await waitFor(() => expect(hers).toHaveTextContent("49"));
    expect(hers).toHaveAttribute("href", "/visitors?from=2026-12-28&to=2026-12-30&side=women#visits");
    expect(await screen.findByRole("link", { name: /3 visits opened neither side/ })).toHaveAttribute("href", expect.stringContaining("side=none"));
    expect(within(await screen.findByRole("table", { name: "Visits" })).getByText("Both sides")).toBeInTheDocument();
  });

  it("narrows the list to one side, and lets go of it", async () => {
    query = "side=women";
    const { calls } = stubApi([(url) => (url.includes("/v1/analytics/visits?") ? [200, { visits: [], total: 0 }] : undefined)]);
    show(<VisitorsView />);
    expect(await screen.findByText("No visit matches")).toBeInTheDocument();
    expect(calls.find((c) => c.url.includes("/v1/analytics/visits?"))?.url).toContain("side=women");
    expect(screen.getByRole("button", { name: "Women's side", pressed: true })).toBeInTheDocument();
    window.history.replaceState(null, "", `/visitors?${query}`);
    await userEvent.click(screen.getByRole("button", { name: "Show every visit" }));
    expect(window.location.search).not.toContain("side=");
  });

  it("keeps the season's filter out of the way, and ignores one it does not know", async () => {
    query = "did=nonsense";
    const { calls } = stubApi([(url) => (url.includes("/v1/analytics/visits?") ? [200, { visits: [visit()], total: 1 }] : undefined)]);
    show(<VisitorsView />);
    await screen.findByRole("table", { name: "Visits" });
    expect(calls.find((c) => c.url.includes("/v1/analytics/visits?"))?.url).not.toContain("did=");
    expect(screen.queryByRole("group", { name: "What they did" })).not.toBeInTheDocument();
  });

  it("puts a chosen filter in the address and opens a visit as a timeline", async () => {
    const user = userEvent.setup();
    stubApi([
      (url) => (url.includes("/v1/analytics/visits/v1") ? [200, { visit: visit(), events: [{ at: "2026-11-15T09:30:05Z", name: "page", text: "Opened the Ranch Hat" }, { at: "2026-11-15T09:31:00Z", name: "bag", text: "Added it to the bag" }] }] : undefined),
      (url) => (url.includes("/v1/analytics/visits?") ? [200, { visits: [visit()], total: 1 }] : undefined),
    ]);
    show(<VisitorsView />);
    await user.click(await screen.findByRole("button", { name: "Google" }));
    expect(window.location.search).toContain("source=google");
    await user.click(within(await screen.findByRole("table", { name: "Visits" })).getByText("Mumbai, Maharashtra"));
    const rail = await screen.findByRole("list", { name: "What this visit did" });
    expect(within(rail).getAllByRole("listitem")).toHaveLength(2);
    expect(within(rail).getByText("Opened the Ranch Hat")).toBeInTheDocument();
  });

  it("explains an empty list", async () => {
    stubApi([(url) => (url.includes("/v1/analytics/visits?") ? [200, { visits: [], total: 0 }] : undefined)]);
    show(<VisitorsView />);
    expect(await screen.findByText("No visits in these days")).toBeInTheDocument();
  });
});

describe("Funnel", () => {
  it("shows the four steps with the share carried on, and a row per collection", async () => {
    stubApi([
      (url) =>
        url.includes("/v1/analytics/funnel")
          ? [200, { steps: [{ key: "visit", label: "Visited the store", count: 200 }, { key: "product", label: "Opened a product", count: 100 }, { key: "size", label: "Chose a size", count: 25 }, { key: "bag", label: "Added to the bag", count: 5 }], collections: [{ slug: "hats", name: "Hats", visits: 90, products: 60, sizes: 12 }] }]
          : undefined,
    ]);
    show(<FunnelView />);
    const steps = await screen.findByRole("list", { name: "Funnel steps" });
    expect(within(steps).getAllByRole("listitem")).toHaveLength(4);
    expect(within(steps).getByText("50% carried on")).toBeInTheDocument();
    expect(within(steps).getByText("20% carried on")).toBeInTheDocument();
    await waitFor(() => expect(within(steps).getByText("200")).toBeInTheDocument());
    expect(within(await screen.findByRole("table", { name: "Collections" })).getByText("Hats")).toBeInTheDocument();
  });

  it("sets the women's side beside the men's, each step as a share of its own visits", async () => {
    query = "side=women";
    const steps = (visits: number, product: number) => ({ steps: [{ key: "visits", label: "Visits", count: visits }, { key: "product", label: "Opened a product", count: product }], collections: [] });
    const { calls } = stubApi([
      (url) => (url.includes("side=men") ? [200, steps(200, 50)] : undefined),
      (url) => (url.includes("side=women") ? [200, steps(40, 20)] : undefined),
    ]);
    show(<FunnelView />);
    const list = await screen.findByRole("list", { name: "Men and women, step by step" });
    expect(within(list).getAllByRole("listitem")).toHaveLength(1);
    expect(within(list).getByText("25%")).toBeInTheDocument();
    expect(within(list).getByText("50%")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Women, 40 visits" })).toHaveAttribute("href", expect.stringContaining("side=women#visits"));
    expect(screen.getByText("Fewer than 100 visits. Too few to say yet.")).toBeInTheDocument();
    // The page's own filter narrows the main funnel, and asks once for what the panel already has.
    expect(screen.getByRole("button", { name: "Women's side", pressed: true })).toBeInTheDocument();
    expect(calls.filter((c) => c.url.includes("/funnel") && c.url.includes("side=women"))).toHaveLength(1);
  });

  it("says the share of visits, not a share above 100%, when a step is bigger than the one before", async () => {
    stubApi([
      (url) =>
        url.includes("/v1/analytics/funnel")
          ? [200, { steps: [{ key: "visit", label: "Visits", count: 200 }, { key: "product", label: "Opened a product", count: 100 }, { key: "size", label: "Picked a size", count: 10 }, { key: "bag", label: "Joined a list or added to the bag", count: 24 }], collections: [] }]
          : undefined,
    ]);
    show(<FunnelView />);
    const steps = await screen.findByRole("list", { name: "Funnel steps" });
    expect(within(steps).getByText("12% of visits")).toBeInTheDocument();
    expect(within(steps).queryByText(/240%|100% carried on/)).not.toBeInTheDocument();
  });

  it("reads the funnel in plain words from the numbers on the screen only", async () => {
    const { calls } = stubApi([
      (url) => (url.includes("/v1/ai/text") ? [200, { text: "Most people stop before choosing a size.", problems: [] }] : undefined),
      (url) => (url.includes("/v1/analytics/funnel") ? [200, { steps: [{ key: "visit", label: "Visited the store", count: 200 }, { key: "product", label: "Opened a product", count: 100 }], collections: [] }] : undefined),
    ]);
    show(<FunnelView />);
    await screen.findByRole("list", { name: "Funnel steps" });
    await userEvent.click(screen.getByRole("button", { name: "Read it for me" }));
    expect(await screen.findByText("Most people stop before choosing a size.")).toBeInTheDocument();
    expect(screen.getByText(/Written by AI from the numbers above/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Read it again" })).toBeInTheDocument();
    const sent = JSON.parse(String(calls.find((c) => c.url.includes("/v1/ai/text"))!.init.body));
    expect(sent).toMatchObject({ field: "funnel.read", action: "fill" });
    expect(sent.text).toContain("Opened a product: 100 (50% of the step before carried on)");
  });

  it("explains days the server will not show and goes back to the usual days", async () => {
    window.history.replaceState(null, "", "/visitors?from=2025-01-01&to=2026-12-01");
    stubApi([(url) => (url.includes("/v1/analytics/funnel") ? error(422, "VALIDATION", "Check the days.", { from: "Choose at most 6 months." }) : undefined)]);
    show(<FunnelView />);
    expect(await screen.findByText("These days cannot be shown")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Show the last 7 days" }));
    expect(window.location.search).toBe("");
  });

  it("offers Try again when the funnel did not load for another reason", async () => {
    stubApi([(url) => (url.includes("/v1/analytics/funnel") ? error(500, "INTERNAL", "Something went wrong.") : undefined)]);
    show(<FunnelView />);
    expect(await screen.findByRole("button", { name: /Try again/ })).toBeInTheDocument();
    expect(screen.queryByText("These days cannot be shown")).not.toBeInTheDocument();
  });
});

describe("Visit sheet link to a person", () => {
  const routes = [
    (url: string) => (url.includes("/v1/analytics/visits/v1") ? ([200, { visit: visit(), events: [] }] as [number, unknown]) : undefined),
    (url: string) => (url.includes("/v1/people/of-visit/") ? ([200, { person_id: "c1" }] as [number, unknown]) : undefined),
  ];
  it("links a visit that belongs to a person", async () => {
    stubApi(routes);
    show(<VisitSheet id="v1" onClose={() => {}} />);
    expect(await screen.findByRole("link", { name: "See the person" })).toBeInTheDocument();
  });
  it("leaves the link out when opened from that person's own panel", async () => {
    const { calls } = stubApi(routes);
    show(<VisitSheet id="v1" onClose={() => {}} hidePersonLink />);
    await screen.findByText("What they did");
    expect(screen.queryByRole("link", { name: "See the person" })).not.toBeInTheDocument();
    expect(calls.some((c) => c.url.includes("/of-visit/"))).toBe(false);
  });
});

const demand = {
  threshold: 100,
  totals: { visits: 240, product_visits: 120, joins: 7 },
  collections: [
    { id: "c1", slug: "hats", name: "Hats", pieces: 2, visits: 150, product_visits: 90, seconds: 80, joins: 5 },
    { id: "c2", slug: "belts", name: "Belts", pieces: 0, visits: 0, product_visits: 0, seconds: 0, joins: 0 },
  ],
  products: [
    { id: "p1", slug: "ranch-hat", name: "Ranch Hat", sell_state: "preorder", visits: 120, seconds: 45, sizes: 10, joins: 3 },
    { id: "p2", slug: "wallet", name: "Wallet", sell_state: "notify", visits: 0, seconds: 0, sizes: 0, joins: 0 },
    { id: "p3", slug: "belt", name: "Belt", sell_state: "ready", visits: 30, seconds: 200, sizes: 40, joins: 1 },
  ],
  options: [{ slug: "ranch-hat", name: "Ranch Hat", kind: "size", value: "M", visits: 6 }, { slug: "ranch-hat", name: "Ranch Hat", kind: "colour", value: "Tan", visits: 4 }],
};
const audience = (by: string, rows: unknown[]) => ({ by, threshold: 100, rows });
const demandRoutes = [
  (url: string) => (url.includes("/v1/analytics/demand/audience") ? ([200, audience(new URL(url, "http://x").searchParams.get("by") ?? "", [])] as [number, unknown]) : undefined),
  (url: string) => (url.includes("/v1/analytics/demand?") ? ([200, demand] as [number, unknown]) : undefined),
];

/** Switches every ranked panel from its chart to its table. */
async function asTables() {
  await screen.findByRole("list", { name: "Products ranked" });
  for (const b of screen.getAllByRole("button", { name: "Table" })) await userEvent.click(b);
}

describe("Demand", () => {
  it("leads with photo tiles, the size grid, and races when asked", async () => {
    stubApi(demandRoutes);
    show(<DemandView />);
    const products = await screen.findByRole("list", { name: "Products ranked" });
    const tiles = within(products).getAllByRole("listitem");
    expect(within(tiles[0]).getByText("Ranch Hat")).toBeInTheDocument();
    expect(within(tiles[0]).getByText("120")).toBeInTheDocument();
    expect(within(screen.getByRole("list", { name: "Collections ranked" })).getByText("No pieces yet")).toBeInTheDocument();
    const grid = screen.getByRole("table", { name: "Options picked" });
    expect(within(grid).getByRole("columnheader", { name: "M" })).toBeInTheDocument();
    expect(within(grid).getByRole("cell", { name: "6" })).toBeInTheDocument();
    const section = products.closest("section")!;
    await userEvent.click(within(section).getByRole("button", { name: "Race" }));
    await userEvent.click(within(section).getByRole("button", { name: "Sizes" }));
    const race = within(section).getByRole("list", { name: "Products ranked" });
    expect(within(within(race).getAllByRole("listitem")[0]).getByText("Belt")).toBeInTheDocument();
    expect(screen.queryByRole("table", { name: "Products ranked" })).not.toBeInTheDocument();
  });

  it("shows 8 products a page and keeps the page in the address", async () => {
    const many = Array.from({ length: 11 }, (_, i) => ({ id: `p${i}`, slug: `p${i}`, name: `Piece ${i}`, sell_state: "ready", visits: 200 - i, seconds: 0, sizes: 0, joins: 0, bag_adds: 0, reserved: 0, paid: 0 }));
    stubApi([demandRoutes[0], (url: string) => (url.includes("/v1/analytics/demand?") ? ([200, { ...demand, products: many }] as [number, unknown]) : undefined)]);
    show(<DemandView />);
    const products = await screen.findByRole("list", { name: "Products ranked" });
    expect(within(products).getAllByRole("listitem")).toHaveLength(8);
    expect(within(products).getByText("Piece 7")).toBeInTheDocument();
    expect(within(products).queryByText("Piece 8")).not.toBeInTheDocument();
    const pager = within(products.closest("section")!).getByRole("navigation", { name: "Pages" });
    expect(within(pager).getByText("Showing 1 to 8 of 11")).toBeInTheDocument();
    expect(within(pager).queryByRole("combobox")).not.toBeInTheDocument();
    await userEvent.click(within(pager).getByRole("button", { name: "Next page" }));
    expect(window.location.search).toContain("ppage=2");
  });

  it("shows totals, never zeros for a collection with no pieces, and every product", async () => {
    stubApi(demandRoutes);
    show(<DemandView />);
    await asTables();
    const collections = await screen.findByRole("table", { name: "Collections ranked" });
    expect(within(collections).getAllByText("No pieces yet").length).toBeGreaterThan(0);
    const products = screen.getByRole("table", { name: "Products ranked" });
    expect(within(products).getByText("Wallet")).toBeInTheDocument();
    expect(within(products).getByText("Pre-order")).toBeInTheDocument();
    expect(within(products).getByText("Notify me")).toBeInTheDocument();
    expect(within(products).getByText("3m 20s")).toBeInTheDocument();
    expect(screen.getByText("Size M")).toBeInTheDocument();
    expect(screen.getByText("Colour Tan")).toBeInTheDocument();
    await waitFor(() => expect(screen.getByText("240")).toBeInTheDocument());
  });

  it("ranks products by the chosen number", async () => {
    stubApi(demandRoutes);
    show(<DemandView />);
    await asTables();
    const products = await screen.findByRole("table", { name: "Products ranked" });
    const first = () => within(products).getAllByRole("row")[1];
    expect(within(first()).getByText("Ranch Hat")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Sizes" }));
    expect(within(first()).getByText("Belt")).toBeInTheDocument();
  });

  it("greys thin rows and says the note once under a table with a thin row", async () => {
    stubApi(demandRoutes);
    show(<DemandView />);
    await asTables();
    const table = await screen.findByRole("table", { name: "Products ranked" });
    // Once under the products table, and once under the products chart above it: one note per panel.
    expect(within(table.closest("section")!).getAllByText("Fewer than 100 visits. Too few to say yet.")).toHaveLength(1);
    expect(within(table).getByText("Wallet")).toHaveClass("text-muted-foreground");
    expect(within(table).getByText("Ranch Hat")).toHaveClass("text-foreground");
  });

  it("sets the days in the address from a pill", async () => {
    stubApi(demandRoutes);
    show(<DemandView />);
    await userEvent.click(await screen.findByRole("button", { name: "6 months" }));
    expect(window.location.pathname + window.location.search).toMatch(/^\/visitors\?from=\d{4}-\d{2}-\d{2}&to=\d{4}-\d{2}-\d{2}$/);
  });

  it("starts every ranked list on its first page when the days change", async () => {
    window.history.replaceState(null, "", "/visitors?ppage=3&cpage=2&opage=2");
    stubApi(demandRoutes);
    show(<DemandView />);
    await userEvent.click(await screen.findByRole("button", { name: "Month" }));
    expect(window.location.pathname + window.location.search).toMatch(/^\/visitors\?from=[^&]+&to=[^&]+$/);
  });

  it("shows the server's message for a range over 6 months", async () => {
    stubApi([(url) => (url.includes("/v1/analytics/demand?") ? error(400, "VALIDATION", "Choose 6 months or less. The steps are kept for 6 months.") : undefined)]);
    show(<DemandView />);
    expect(await screen.findByText("Choose 6 months or less. The steps are kept for 6 months.")).toBeInTheDocument();
  });

  it("splits the audience, with 12 hour labels, and explains an empty city", async () => {
    stubApi([
      (url) => {
        if (!url.includes("/v1/analytics/demand/audience")) return undefined;
        const by = new URL(url, "http://x").searchParams.get("by");
        if (by === "hour") return [200, audience("hour", [{ key: "19", label: "7 PM", visits: 150, product_visits: 80, joins: 4, top_product: { slug: "ranch-hat", name: "Ranch Hat", visits: 50 } }])];
        return [200, audience(by ?? "", [])];
      },
      ...demandRoutes,
    ]);
    show(<DemandView />);
    expect(await screen.findByText("Nobody visited in these days.")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "City" }));
    expect(await screen.findByText("City and state show once the store runs behind Cloudflare.")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Hour" }));
    const table = await screen.findByRole("table", { name: "Audience by hour" });
    expect(within(table).getByText("7 PM")).toBeInTheDocument();
    expect(within(table).getByText("Ranch Hat")).toBeInTheDocument();
  });
});

const minutes = (busy: number[]) => ({
  minutes: Array.from({ length: 60 }, (_, i) => ({ at: new Date(Date.UTC(2026, 10, 15, 13, i)).toISOString(), visits: busy.includes(i) ? 2 : 0 })),
});
const days = (n: number) => ({
  days: Array.from({ length: n }, (_, i) => ({ day: `2026-11-${String(9 + i).padStart(2, "0")}`, visits: 10 + i, product_visits: 4 + i, joins: i % 2 })),
});

describe("Charts", () => {
  it("draws the last hour on Live, minute by minute", async () => {
    stubApi([
      (url) => (url.includes("/v1/analytics/live/minutes") ? [200, minutes([3, 40, 41])] : undefined),
      (url) => (url.includes("/v1/analytics/live") ? [200, { now: 1, visits: [visit()], feed: [] }] : undefined),
    ]);
    show(<LiveView />);
    expect(await screen.findByRole("figure", { name: "Visits per minute over the last hour" })).toBeInTheDocument();
    expect(screen.getByText("Last hour")).toBeInTheDocument();
  });

  it("says plainly when the last hour was quiet", async () => {
    stubApi([
      (url) => (url.includes("/v1/analytics/live/minutes") ? [200, minutes([])] : undefined),
      (url) => (url.includes("/v1/analytics/live") ? [200, { now: 0, visits: [], feed: [] }] : undefined),
    ]);
    show(<LiveView />);
    expect(await screen.findByText("Nobody did anything on the store in the last hour.")).toBeInTheDocument();
  });

  it("draws visits per day and the source and device split on Visitors, for the days in the address", async () => {
    query = "from=2026-11-09&to=2026-11-15";
    const { calls } = stubApi([
      (url) => (url.includes("/v1/analytics/days?") ? [200, days(7)] : undefined),
      (url) =>
        url.includes("by=source")
          ? [200, { by: "source", threshold: 100, rows: [{ key: "instagram", label: "Instagram", visits: 30 }, { key: "direct", label: "A typed address", visits: 10 }] }]
          : undefined,
      (url) => (url.includes("by=device") ? [200, { by: "device", threshold: 100, rows: [{ key: "phone", label: "Phone", visits: 36 }, { key: "computer", label: "Computer", visits: 4 }] }] : undefined),
      (url) => (url.includes("/v1/analytics/visits?") ? [200, { visits: [visit()], total: 1 }] : undefined),
    ]);
    show(<VisitorsView />);
    const perDay = await screen.findByRole("figure", { name: "Visits per day" });
    expect(within(perDay).getByText("Opened a product")).toBeInTheDocument();
    const source = await screen.findByRole("figure", { name: "Visits by source" });
    expect(within(source).getByText("Instagram")).toBeInTheDocument();
    expect(within(source).getByText("75%")).toBeInTheDocument();
    expect(within(source).getByText("Typed address")).toBeInTheDocument();
    const device = await screen.findByRole("figure", { name: "Visits by device" });
    expect(within(device).getByText("Phone")).toBeInTheDocument();
    expect(within(device).getByText("90%")).toBeInTheDocument();
    expect(calls.some((c) => c.url.includes("/v1/analytics/days?from=2026-11-09&to=2026-11-15"))).toBe(true);
  });

  it("says plainly when nobody visited in the days, instead of an empty donut", async () => {
    query = "from=2026-11-09&to=2026-11-15";
    stubApi([
      (url) => (url.includes("/v1/analytics/days?") ? [200, days(7)] : undefined),
      (url) => (url.includes("/v1/analytics/demand/audience") ? [200, { by: url.includes("by=device") ? "device" : "source", threshold: 100, rows: [] }] : undefined),
      (url) => (url.includes("/v1/analytics/visits?") ? [200, { visits: [], total: 0 }] : undefined),
    ]);
    show(<VisitorsView />);
    expect(await screen.findAllByText("No visits in these days.")).toHaveLength(2);
  });
});
