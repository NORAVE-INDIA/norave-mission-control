import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { busiestPart, daypartRows } from "@/features/visits/lib/charts";
import { stubApi } from "@/test/api-mock";

import { PiecesCard } from "./pieces-card";
import { StoreCard } from "./store-card";
import { VisitsCard } from "./visits-card";

let granted: string[] = [];
const push = vi.fn();
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push, replace: vi.fn() }), usePathname: () => "/", useSearchParams: () => new URLSearchParams() }));

function show(ui: React.ReactNode) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(<QueryClientProvider client={qc}>{ui}</QueryClientProvider>);
}

const product = (id: string, name: string, wanted: number) => ({
  id, slug: id, name, sell_state: "selling", visits: 10, seconds: 0, sizes: 0, joins: 0, bag_adds: 0, wanted, reserved: 0, paid: 0, saved: 0,
});
const demand = { threshold: 100, totals: { visits: 30, product_visits: 20, joins: 2 }, collections: [], options: [], products: [product("p1", "Ranch Hat", 2), product("p2", "Belt", 5), product("p3", "Wallet", 0)] };

afterEach(() => {
  vi.unstubAllGlobals();
  push.mockReset();
});

describe("parts of the day (D4)", () => {
  it("folds each day's 24 hours into night, morning, afternoon and evening", () => {
    const week = Array.from({ length: 7 }, () => Array<number>(24).fill(0));
    week[4][21] = 5; // Friday 9 PM
    week[4][9] = 2; // Friday 9 AM
    week[0][3] = 1; // Monday 3 AM
    const parts = daypartRows(week);
    expect(parts).toHaveLength(4);
    expect(parts[0][0]).toBe(1);
    expect(parts[1][4]).toBe(2);
    expect(parts[3][4]).toBe(5);
    expect(busiestPart(parts)).toEqual({ part: 3, day: 4, visits: 5 });
    expect(busiestPart(daypartRows(Array.from({ length: 7 }, () => Array<number>(24).fill(0))))).toBeNull();
  });
});

describe("Pieces (D4)", () => {
  it("lets money roles switch from Sold to Wanted, most wanted first, nothing at zero", async () => {
    granted = ["analytics.view", "catalog.view"];
    stubApi([(u) => (u.includes("/v1/analytics/demand?") ? [200, demand] : undefined)]);
    show(<PiecesCard sold={[{ id: "p1", name: "Ranch Hat", sales_paise: 149900 }]} range="7" from="2026-12-01" to="2026-12-08" />);
    expect(screen.getByText("₹1,499")).toBeInTheDocument();
    // 7 days has no Margin pill, so the bar opens Margin's shortest range that holds those days.
    await userEvent.click(screen.getByText("Ranch Hat"));
    expect(push).toHaveBeenCalledWith("/margin?range=30&by=sizes&product=p1");
    await userEvent.click(screen.getByRole("radio", { name: "Wanted" }));
    expect(await screen.findByText("5 wanted it")).toBeInTheDocument();
    const order = screen.getAllByText(/wanted it$/).map((n) => n.textContent?.replace(/^\W+/, ""));
    expect(order).toEqual(["5 wanted it", "2 wanted it"]);
    expect(screen.queryByText("Wallet")).toBeNull();
    await userEvent.click(screen.getByText("Belt"));
    expect(push).toHaveBeenCalledWith("/products/p2");
  });

  it("waits for the overview instead of showing Wanted first and then jumping to Sold", () => {
    granted = ["analytics.view", "catalog.view"];
    const { calls } = stubApi([(u) => (u.includes("/v1/analytics/demand?") ? [200, demand] : undefined)]);
    show(<PiecesCard sold={undefined} range="7" from="2026-12-01" to="2026-12-08" />);
    expect(screen.getByText("Products")).toBeInTheDocument();
    expect(screen.queryByRole("radio")).toBeNull();
    expect(calls).toHaveLength(0);
  });

  it("shows only Wanted, with no switch, to people without money", async () => {
    granted = ["analytics.view"];
    stubApi([(u) => (u.includes("/v1/analytics/demand?") ? [200, demand] : undefined)]);
    show(<PiecesCard sold={null} range="7" from="2026-12-01" to="2026-12-08" />);
    expect(await screen.findByText("5 wanted it")).toBeInTheDocument();
    expect(screen.queryByRole("radio", { name: "Sold" })).toBeNull();
    await userEvent.click(screen.getByText("Belt"));
    expect(push).toHaveBeenCalledWith("/demand");
  });
});

describe("Store (D4)", () => {
  it("adds up the range's visits and joins, and draws the Funnel page's shape opening Funnel", async () => {
    granted = ["analytics.view", "people.view"];
    stubApi([
      (u) => (u.includes("/v1/analytics/today") ? [200, { live: 3, visitors: 4, joins: 0, top_product: null }] : undefined),
      (u) => (u.includes("/v1/analytics/days?") ? [200, { days: [{ day: "2026-12-07", visits: 10, product_visits: 4, joins: 1 }, { day: "2026-12-08", visits: 5, product_visits: 2, joins: 2 }] }] : undefined),
      (u) =>
        u.includes("/v1/analytics/funnel?")
          ? [200, { steps: [{ key: "visits", label: "Visited", count: 15 }, { key: "product", label: "Opened a product", count: 6 }, { key: "paid", label: "Paid", count: 3 }], collections: [] }]
          : undefined,
    ]);
    show(<StoreCard from="2026-12-07" to="2026-12-08" />);
    expect(await screen.findByRole("figure", { name: /^Funnel: Visits 15, Opened a product 6, Paid 3$/ })).toBeInTheDocument();
    expect(screen.getByText("List joins").closest("a")).toHaveAttribute("href", "/lists");
    expect(screen.getByText("Visits").closest("a")).toHaveAttribute("href", "/visitors");
    const strip = screen.getByRole("link", { name: "From visit to paid, open Funnel" });
    expect(strip).toHaveAttribute("href", "/funnel");
    expect(within(strip).getByRole("figure")).toBeInTheDocument();
  });

  it("shows nothing to someone who may not look at visits", () => {
    granted = ["orders.view"];
    const { container } = show(<StoreCard from="2026-12-07" to="2026-12-08" />);
    expect(container).toBeEmptyDOMElement();
  });
});

describe("Visits (D4)", () => {
  it("says when people come most, in parts of the day", async () => {
    granted = ["analytics.view"];
    stubApi([
      (u) => (u.includes("/v1/analytics/days?") ? [200, { days: [] }] : undefined),
      (u) => (u.includes("/v1/analytics/heat?") ? [200, { max: 7, cells: [{ weekday: 5, hour: 21, visits: 7 }, { weekday: 1, hour: 10, visits: 1 }] }] : undefined),
    ]);
    show(<VisitsCard range="7" from="2026-12-01" to="2026-12-08" />);
    await userEvent.click(screen.getByRole("radio", { name: "Hours" }));
    expect(await screen.findByText("Most visits on Friday evenings, 4 PM to 12 AM: 7 visits.")).toBeInTheDocument();
    expect(screen.getByRole("gridcell", { name: "Friday, 4 PM to 12 AM: 7 visits" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Open Visitors" })).toHaveAttribute("href", "/visitors");
  });
});
