import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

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
  consent: "all",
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
  });

  it("puts a chosen filter in the address and opens a visit as a timeline", async () => {
    const user = userEvent.setup();
    stubApi([
      (url) => (url.includes("/v1/analytics/visits/v1") ? [200, { visit: visit(), events: [{ at: "2026-11-15T09:30:05Z", name: "page", text: "Opened the Ranch Hat" }, { at: "2026-11-15T09:31:00Z", name: "bag", text: "Added it to the bag" }] }] : undefined),
      (url) => (url.includes("/v1/analytics/visits?") ? [200, { visits: [visit()], total: 1 }] : undefined),
    ]);
    show(<VisitorsView />);
    await user.click(await screen.findByRole("button", { name: "Google" }));
    expect(replace).toHaveBeenCalledWith(expect.stringContaining("source=google"), { scroll: false });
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
