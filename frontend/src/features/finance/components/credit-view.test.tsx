import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { CreditView } from "./credit-view";

const none = { state: "", by_hand: false, set_by_name: "", month: "" };
const line = (over: Record<string, unknown> = {}) => ({
  id: "e1", day: "2026-10-20", vendor_name: "Hosting Co", bill_number: "INV-7", category_name: "Software and tools", gst_paise: 18000,
  credit: { ...none, state: "waiting" }, ...over,
});
const month = (lines: unknown[]) => ({
  month: "2026-10", claimable_paise: 9000, waiting_paise: 18000 + 4500, blocked_paise: 500, razorpay_paise: 4500, lines,
});
const expense = (credit: Record<string, unknown>) => ({
  id: "e1", status: "recorded", expense_date: "2026-10-20", bill_date: "2026-10-20", vendor_name: "Hosting Co", vendor_gstin: "27AAPFU0939F1ZV",
  vendor_id: "", bill_number: "INV-7", category_id: "c1", category_name: "Software and tools", description: "", payment_mode: "card", paid_by: "company",
  paid_by_partner: "", paid_by_name: "", taxable_paise: 100000, cgst_paise: 9000, sgst_paise: 9000, igst_paise: 0, cess_paise: 0, total_paise: 118000,
  place_of_supply: "", reverse_charge: false, input_credit: "eligible", credit, split_mode: "shares", partner_revision: 1, notes: "", version: 1,
  created_by_name: "QA Finance", created_at: "2026-10-20T06:00:00Z", updated_by_name: "QA Finance", updated_at: "2026-10-20T06:00:00Z",
  shares: [], bills: [], can_change: true, purchase_order_id: "", purchase_order_number: "", purchase_part: "",
});

function show(onOpen = vi.fn()) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <CreditView month="2026-10" onMonth={vi.fn()} onOpen={onOpen} />
    </QueryClientProvider>,
  );
  return onOpen;
}

describe("CreditView", () => {
  beforeEach(() => {
    vi.useFakeTimers({ shouldAdvanceTime: true, toFake: ["Date"] });
    vi.setSystemTime(new Date("2026-12-16T06:00:00Z"));
  });
  afterEach(() => vi.useRealTimers());

  it("shows the month's sums, Razorpay's fee GST, and each bill's state with what may be done", async () => {
    stubApi([
      () => [200, month([
        line(),
        line({ id: "e2", vendor_name: "Cab", credit: { ...none, state: "no_gstin" } }),
        line({ id: "e3", vendor_name: "Domain", credit: { state: "seen", by_hand: true, set_by_name: "QA Finance", month: "2026-11" } }),
      ])],
    ]);
    show();
    expect(await screen.findByText("₹90")).toBeInTheDocument();
    expect(screen.getByText(/Razorpay's fees, ₹45 GST/)).toBeInTheDocument();
    const table = screen.getByRole("table", { name: "Bills with GST" });
    const rows = within(table).getAllByRole("row");
    expect(within(rows[1]).getByRole("button", { name: /seen in GSTR-2B$/ })).toBeEnabled();
    expect(within(rows[1]).getByRole("button", { name: /^Block the credit/ })).toBeInTheDocument();
    expect(within(rows[2]).getByText("No GSTIN")).toBeInTheDocument();
    expect(within(rows[2]).queryByRole("button")).toBeNull();
    expect(within(rows[3]).getByText("In November 2026, marked by QA Finance.")).toBeInTheDocument();
    expect(within(rows[3]).getByRole("button", { name: /^Undo the mark/ })).toBeInTheDocument();
  });

  it("marks a bill seen in the GSTR-2B month chosen, its own month first", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([
      (url, init) => (init.method === "PUT" ? [200, expense({ state: "seen", by_hand: true, set_by_name: "QA Finance", month: "2026-10" })] : undefined),
      () => [200, month([line()])],
    ]);
    show();
    const table = await screen.findByRole("table", { name: "Bills with GST" });
    await user.click(within(table).getByRole("button", { name: /seen in GSTR-2B$/ }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("October 2026")).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Mark seen" }));
    expect(await screen.findByText("Hosting Co is seen in GSTR-2B for October 2026.")).toBeInTheDocument();
    const put = calls.find((c) => c.init.method === "PUT");
    expect(put?.url).toContain("/v1/expenses/e1/credit");
    expect(JSON.parse(String(put?.init.body))).toEqual({ state: "seen", month: "2026-10" });
  });

  it("says why a bill of this month cannot be seen yet", async () => {
    stubApi([() => [200, month([line({ day: "2026-12-02" })])]]);
    show();
    const table = await screen.findByRole("table", { name: "Bills with GST" });
    expect(within(table).getByRole("button", { name: /seen in GSTR-2B$/ })).toBeDisabled();
    expect(within(table).getByText("Its GSTR-2B is not out yet. A month's comes out on the 14th of the next.")).toBeInTheDocument();
  });
});
