import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import type { Expense, ExpenseList } from "../api/expenses";
import { ExpenseSheet } from "./expense-sheet";

const list: ExpenseList = {
  items: [],
  total: 0,
  month: { month: "2026-12", total_paise: 0, gst_paise: 0, share_paise: 0, expenses: 0, by_category: [] },
  categories: [{ id: "c1", name: "Software and tools", input_credit: "eligible" }],
  partners: [
    { id: "p-a", name: "Simran", share_bp: 5000, me: false },
    { id: "p-b", name: "Akash", share_bp: 5000, me: true },
  ],
  vendors: [{ id: "v1", name: "Agra Leather Works", gstin: "09AAGCP2846L1ZY" }],
  recent: { payees: [], payment_mode: "" },
  scan_ready: false,
  purchase_orders: null,
  revision: 7,
  equal: true,
};

const saved = (over: Partial<Expense> = {}): Expense => ({
  id: "e1", status: "recorded", expense_date: "2026-12-04", bill_date: "", vendor_name: "Amazon Web Services", vendor_gstin: "", vendor_id: "", bill_number: "",
  category_id: "c1", category_name: "Software and tools", description: "Hosting", payment_mode: "card", paid_by: "partner", paid_by_partner: "p-a",
  paid_by_name: "Simran", taxable_paise: 0, cgst_paise: 0, sgst_paise: 0, igst_paise: 0, cess_paise: 0, total_paise: 295000, place_of_supply: "",
  reverse_charge: false, input_credit: "eligible", credit: { state: "", by_hand: false, set_by_name: "", month: "" }, purchase_order_id: "", purchase_order_number: "", purchase_part: "", split_mode: "shares", partner_revision: 7, notes: "", version: 1, created_by_name: "Simran",
  created_at: "2026-12-04T10:00:00Z", updated_by_name: "Simran", updated_at: "2026-12-04T10:00:00Z",
  shares: [
    { partner_id: "p-a", name: "Simran", weight: 1, amount_paise: 147500 },
    { partner_id: "p-b", name: "Akash", weight: 1, amount_paise: 147500 },
  ],
  bills: [],
  can_change: true,
  ...over,
});

function show(expense: Expense | null) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <ExpenseSheet expense={expense} list={list} open onOpenChange={() => {}} onOpenOther={() => {}} />
    </QueryClientProvider>,
  );
}

afterEach(() => vi.unstubAllGlobals());

// Phase 9b: an expense is split between the partners as the server will save it; the same bill twice asks first; an
// expense someone may not change says why.
describe("ExpenseSheet", () => {
  it("shows each partner's part as typed, and saves once on a double tap", async () => {
    const user = userEvent.setup();
    let answered = 0;
    // The server answers after a moment, as a real one does, so the second tap lands while the first is on its way.
    const slow = <T,>(v: T) => new Promise<T>((done) => setTimeout(() => done(v), 30));
    const { calls } = stubApi([(url, init) => (init.method === "POST" ? slow(answered++ === 0 ? error(409, "DUPLICATE_BILL", "Already in Expenses.", { other_id: "e9" }) : [201, saved()]) : undefined)]);
    show(null);
    await user.type(screen.getByLabelText("Amount paid"), "2950");
    const parts = screen.getByRole("list", { name: "Each partner's part" });
    expect(within(parts).getAllByText("₹1,475")).toHaveLength(2);

    await user.click(screen.getByRole("radio", { name: "Percent" }));
    await user.type(screen.getByLabelText("Simran's percent"), "60");
    expect(screen.getByText("The percents must add to 100%.")).toBeInTheDocument();
    await user.type(screen.getByLabelText("Akash's percent"), "40");
    expect(within(parts).getByText("₹1,770")).toBeInTheDocument();
    expect(within(parts).getByText("₹1,180")).toBeInTheDocument();

    await user.dblClick(screen.getByRole("button", { name: "Add expense" }));
    const posts = () => calls.filter((c) => c.init.method === "POST");
    expect(posts()).toHaveLength(1);
    const body = JSON.parse(String(posts()[0].init.body));
    expect(body).toMatchObject({ partner_revision: 7, total_paise: 295000, paid_by: "partner", paid_by_partner: "p-b", split_mode: "percent", confirm_duplicate: false });
    expect(body.split).toEqual([{ partner_id: "p-a", value: 6000 }, { partner_id: "p-b", value: 4000 }]);
    expect(body).toMatchObject({ add_bills: [], remove_bills: [] });

    // The same bill twice asks first, and sends again only when told to.
    await user.click(await screen.findByRole("button", { name: "Save it again anyway" }));
    expect(posts()).toHaveLength(2);
    expect(JSON.parse(String(posts()[1].init.body)).confirm_duplicate).toBe(true);
  });

  // Phase 11a: picking a vendor fills the name and GSTIN and sends the vendor; the name can still be typed over.
  it("fills the name from a picked vendor and sends it", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(url, init) => (init.method === "POST" ? [201, saved()] : undefined)]);
    show(null);
    await user.click(screen.getByRole("combobox", { name: "Vendor" }));
    await user.click(await screen.findByRole("option", { name: /Agra Leather Works/ }));
    expect(screen.getByLabelText("Who was paid")).toHaveValue("Agra Leather Works");
    await user.type(screen.getByLabelText("Amount paid"), "500");
    await user.click(screen.getByRole("button", { name: "Add expense" }));
    const body = JSON.parse(String(calls.find((c) => c.init.method === "POST")!.init.body));
    expect(body).toMatchObject({ vendor_id: "v1", vendor_name: "Agra Leather Works" });
  });

  it("keeps a switched off vendor on its own expense", () => {
    stubApi([]);
    show(saved({ vendor_id: "v-old", vendor_name: "Old Tannery" }));
    expect(screen.getByRole("combobox", { name: "Vendor" })).toHaveTextContent("Old Tannery");
  });

  it("says why someone else's expense is only for reading", () => {
    stubApi([]);
    show(saved({ can_change: false }));
    expect(screen.getByText("Only the person who added or paid it, or an owner, admin or finance, changes this expense.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Save expense" })).toBeNull();
  });

  it("keeps a deleted expense readable with who deleted it and why", () => {
    stubApi([]);
    show(saved({ status: "deleted", deleted_by_name: "Harman", deleted_at: "2026-12-05T08:00:00Z", delete_reason: "Entered twice", can_change: false }));
    expect(screen.getByText("Deleted by Harman on 5 Dec 2026: Entered twice")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Delete" })).toBeNull();
  });
});
