import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { PayoutsView } from "./payouts-view";

vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }), usePathname: () => "/payouts", useSearchParams: () => new URLSearchParams() }));
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => ({ can: (p: string) => p === "money.view" }) }));

const view = (over: Record<string, unknown> = {}) => ({
  month: { month: "2026-12", paid_in_paise: 4754000, fee_paise: 236000, tax_paise: 36000, refunds_paise: 50000 },
  needs_look: [
    { key: "adj-adj-1", kind: "adjustment", type: "adjustment", line: "Razorpay took back ₹1 in an adjustment on 5 Dec 2026. Look at it in Razorpay's dashboard, then mark it reviewed.", at: "2026-12-05T10:00:00Z", order_id: "", order_number: "", entity_id: "adj_1" },
    { key: "late-p1", kind: "not_paid_out", type: "", line: "NRV-1001's payment of ₹1,000, paid on 25 Nov 2026, is not paid out yet.", at: "2026-12-02T10:00:00Z", order_id: "o1", order_number: "NRV-1001", entity_id: "" },
  ],
  payouts: [{ id: "setl_1", amount_paise: 4754000, status: "processed", utr: "UTR123", paid_at: "2026-12-04T10:00:00Z", payments: 3, refunds: 1, fee_paise: 236000 }],
  sync: { last_ok_at: "2026-12-05T10:00:00Z", last_problem: "", keys: "live" },
  ...over,
});

function show() {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <PayoutsView />
    </QueryClientProvider>,
  );
}

afterEach(() => vi.unstubAllGlobals());

// Phase 10b: what needs a look comes first, each with the order it is about; an adjustment can be marked reviewed;
// the month in tiles; without live keys the page says why it is empty and Check now stays off.
describe("PayoutsView", () => {
  it("leads with what needs a look and marks an adjustment reviewed", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(url, init) => (init.method === "POST" ? [204, null] : undefined), () => [200, view()]]);
    show();
    const look = await screen.findByRole("list", { name: "Needs a look" });
    expect(within(look).getByRole("link", { name: "Open NRV-1001" })).toHaveAttribute("href", "/orders?open=o1");
    expect(screen.getAllByText("Paid into the bank").length).toBeGreaterThan(0);
    expect(screen.getAllByText("₹47,540").length).toBeGreaterThan(0);
    await user.click(within(look).getByRole("button", { name: "Mark reviewed" }));
    expect(calls.some((c) => c.init.method === "POST" && c.url.endsWith("/v1/payouts/rows/adjustment/adj_1/reviewed"))).toBe(true);
    expect(screen.getByRole("button", { name: "Check now" })).toBeEnabled();
  });

  it("says why there is nothing with test keys, and Check now stays off", async () => {
    stubApi([() => [200, view({ needs_look: [], payouts: [], sync: { last_ok_at: null, last_problem: "", keys: "test" } })]]);
    show();
    expect(await screen.findByText(/test keys are saved/)).toBeInTheDocument();
    expect(screen.getByText(/The owner saves them in Integrations\./)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Check now" })).toBeDisabled();
    expect(screen.queryByRole("list", { name: "Needs a look" })).toBeNull();
  });
});
