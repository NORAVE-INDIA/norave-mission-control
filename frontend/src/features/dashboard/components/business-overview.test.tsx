import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { stubApi } from "@/test/api-mock";

import { BusinessOverview } from "./business-overview";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }), usePathname: () => "/", useSearchParams: () => new URLSearchParams() }));

const orders = { paid: 4, pieces: 6, states: [] };
const money = { sales_paise: 500000, cm1_paise: 200000, cm2_paise: 0, cm2_sales_paise: 0, fee_unknown: 0, unknown_cost: 0, lines: 3, days: [], products: [] };
const today = { orders: 1, money_paise: null, month_paise: null, to_pack: 2, oldest_wait_days: 0, late: 0, on_road_long: 0, road_days: 7, refunds: 2, refunds_paise: null };

/** The API as the Sales card reads it: the money parts only when the server would send them. */
function show(withMoney: boolean, over: { margin?: boolean; today?: boolean } = {}) {
  const margin = over.margin ?? withMoney;
  stubApi([
    (u) =>
      u.includes("/v1/dashboard/overview")
        ? [200, { from: "2026-12-01", to: "2026-12-08", orders: { ...orders, paid_paise: withMoney ? 749700 : null }, money: margin ? money : null }]
        : undefined,
    (u) => (u.includes("/v1/orders/today") ? (over.today === false ? [500, { error: { code: "INTERNAL", message: "x" } }] : [200, { ...today, refunds_paise: withMoney ? 300000 : null }]) : undefined),
  ]);
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <BusinessOverview />
    </QueryClientProvider>,
  );
}

const tile = (label: string) => screen.getByText(label).closest("a");

afterEach(() => vi.unstubAllGlobals());

describe("Sales (D3)", () => {
  it("shows money roles what shoppers paid, what was invoiced and what was left, each opening its page", async () => {
    granted = ["orders.view", "money.view"];
    show(true);
    expect(await screen.findByText("₹7,497")).toBeInTheDocument();
    expect(tile("Paid by shoppers")).toHaveAttribute("href", "/payouts");
    expect(tile("Invoiced sales")).toHaveAttribute("href", "/profit");
    expect(tile("After the pieces")).toHaveAttribute("href", "/margin");
    expect(tile("Paid orders")).toHaveAttribute("href", "/orders");
    expect(screen.getByText("At checkout, before refunds, real orders only")).toBeInTheDocument();
    expect(screen.getByText("Before GST, counted when packed")).toBeInTheDocument();
    expect(await screen.findByText(/2, ₹3,000/)).toBeInTheDocument();
    expect(screen.getByText("Refunds in the last 7 days").closest("a")).toHaveAttribute("href", "/orders?status=refunds");
    expect(screen.queryByText("Waiting to pack")).toBeNull();
  });

  it("shows the others the counts and says who sees money", async () => {
    granted = ["orders.view"];
    show(false);
    expect(await screen.findByText("Only owners, admins and finance see money.")).toBeInTheDocument();
    expect(screen.getByText("6")).toBeInTheDocument();
    expect(screen.queryByText("Paid by shoppers")).toBeNull();
    expect(screen.queryByText("Invoiced sales")).toBeNull();
    expect(await screen.findByText(/· 2$/)).toBeInTheDocument();
  });

  it("never says money is hidden while it shows what shoppers paid, and says when refunds could not load", async () => {
    granted = ["orders.view", "money.view"];
    show(true, { margin: false, today: false });
    expect(await screen.findByText("₹7,497")).toBeInTheDocument();
    expect(screen.queryByText("Only owners, admins and finance see money.")).toBeNull();
    expect(await screen.findByText("· Could not load")).toBeInTheDocument();
  });
});

describe("Sales More (D6)", () => {
  it("opens the average order and each product's margin, and closes with Esc", async () => {
    granted = ["orders.view", "money.view", "costs.view"];
    stubApi([
      (u) =>
        u.includes("/v1/dashboard/overview")
          ? [200, { from: "2026-12-01", to: "2026-12-08", orders: { ...orders, paid_paise: 600000, money_orders: 3 }, money: { ...money, unknown_cost: 1, products: [{ id: "p1", name: "Ranch Hat", sales_paise: 300000, cm1_paise: 120000 }] } }]
          : undefined,
      (u) => (u.includes("/v1/orders/today") ? [200, { ...today, refunds_paise: 0 }] : undefined),
    ]);
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={qc}>
        <BusinessOverview />
      </QueryClientProvider>,
    );
    // The button holds its place from the first frame and waits for the numbers, so the header never shifts.
    const more = screen.getByRole("button", { name: "More on Sales" });
    expect(more).toBeDisabled();
    await waitFor(() => expect(more).toBeEnabled());
    await userEvent.click(more);
    expect(await screen.findByText("Average order")).toBeInTheDocument();
    // 4 paid, one of them a test order that is never money: ₹6,000 over the 3 real orders.
    expect(within(screen.getByRole("dialog", { name: "Sales" })).getByText("₹2,000")).toBeInTheDocument();
    expect(screen.getByText("1.5")).toBeInTheDocument(); // 6 pieces over 4 orders
    expect(screen.getByText(/₹1,200, 40%/)).toBeInTheDocument();
    expect(screen.getByText("1 sold without a cost is left out until one is set.")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Open Margin" })).toHaveAttribute("href", "/margin");
    await userEvent.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByText("Average order")).toBeNull());
  });

  it("is not offered to people who see no money", async () => {
    granted = ["orders.view"];
    show(false);
    expect(await screen.findByText("Only owners, admins and finance see money.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "More on Sales" })).toBeNull();
  });
});
