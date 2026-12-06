import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import type { ExpenseList } from "../api/expenses";
import { RecurringView } from "./recurring-view";

vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => ({ can: () => true }) }));

const cost = (over: Record<string, unknown> = {}) => ({
  id: "r1", vendor_name: "Domain renewals", vendor_gstin: "", vendor_id: "", category_id: "c1", category_name: "Software and tools",
  description: "norave domain", payment_mode: "card", paid_by: "company", paid_by_partner: "", paid_by_name: "", taxable_paise: 0, cgst_paise: 0,
  sgst_paise: 0, igst_paise: 0, cess_paise: 0, total_paise: 90000, day_of_month: 31, starts_on: "2026-12-01", ends_on: "", next_due: "2026-12-31",
  state: "active", paused_at: null, pause_reason: "", last_month: "2026-11", version: 3, updated_by_name: "QA Finance",
  updated_at: "2026-12-01T06:00:00Z", can_change: true, ...over,
});
const list = {
  items: [], total: 0, month: { month: "2026-12", total_paise: 0, gst_paise: 0, share_paise: null, expenses: 0, by_category: [] },
  categories: [{ id: "c1", name: "Software and tools", input_credit: "eligible" }], partners: [{ id: "p1", name: "Simran", share_bp: 5000, me: true }],
  vendors: [], recent: { payees: [], payment_mode: "" }, scan_ready: false, revision: 1, equal: true,
} as unknown as ExpenseList;

function show(money = true) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <RecurringView list={list} mayAdd money={money} />
    </QueryClientProvider>,
  );
}

describe("RecurringView", () => {
  it("shows each cost, its day (the last day for the 31st), when it is next added, and why one paused itself", async () => {
    stubApi([
      (url) => (url.includes("/v1/news") ? [200, { items: [], looked: {} }] : undefined),
      () => [200, { items: [cost(), cost({ id: "r2", vendor_name: "Design tool", state: "paused", pause_reason: "The partner who pays it is no longer a partner.", day_of_month: 5 })] }],
    ]);
    show();
    const table = await screen.findByRole("table", { name: "Recurring costs" });
    expect(within(table).getByText("On the 31st, or the month's last day")).toBeInTheDocument();
    expect(within(table).getByText("Next 31 Dec 2026")).toBeInTheDocument();
    expect(within(table).getByText("The partner who pays it is no longer a partner.")).toBeInTheDocument();
    expect(within(table).getByRole("button", { name: "Resume" })).toBeInTheDocument();
  });

  it("pauses with the version it read, and End asks first", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([
      (url) => (url.includes("/v1/news") ? [200, { items: [], looked: {} }] : undefined),
      (url, init) => (init.method === "POST" ? [200, { items: [cost({ state: "paused", version: 4 })] }] : undefined),
      () => [200, { items: [cost()] }],
    ]);
    show();
    const table = await screen.findByRole("table", { name: "Recurring costs" });
    await user.click(within(table).getByRole("button", { name: "Pause" }));
    expect(await screen.findByText(/is paused\. Nothing is added until you resume it\./)).toBeInTheDocument();
    const post = calls.find((c) => c.init.method === "POST");
    expect(post?.url).toContain("/v1/expenses/recurring/r1/state");
    expect(JSON.parse(String(post?.init.body))).toEqual({ action: "pause", version: 3 });
    await user.click(within(screen.getByRole("table", { name: "Recurring costs" })).getByRole("button", { name: "End" }));
    expect(screen.getByRole("dialog", { name: /End Domain renewals/ })).toBeInTheDocument();
  });
});
