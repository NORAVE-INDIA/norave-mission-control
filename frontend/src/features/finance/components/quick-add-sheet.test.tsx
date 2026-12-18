import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import type { ExpenseList } from "../api/expenses";
import { guessCategory } from "../lib/quick-add";
import { QuickAddSheet } from "./quick-add-sheet";

vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => ({ can: () => false }) }));

// Scan a bill's own sending and reading is the server's (tested there); here a stand-in hands a bill and a reading over.
vi.mock("./scan-bill", () => ({
  ScanBill: ({ onBill, onRead, onBusy }: { onBill: (b: unknown) => void; onRead: (r: unknown) => void; onBusy: (b: boolean) => void }) => (
    <>
    <button type="button" onClick={() => onBusy(true)}>
      Start a scan
    </button>
    <button
      type="button"
      onClick={() => {
        onBill({ id: "b1", file_name: "aws.jpg", kind: "photo", added_by_name: "Simran", added_at: null });
        onRead({ vendor_name: "Amazon Web Services", vendor_gstin: "27AAPFU0939F1ZV", bill_number: "INV-7", bill_date: "2026-12-04", total_paise: 118000,
          taxable_paise: 100000, cgst_paise: 9000, sgst_paise: 9000, igst_paise: 0, cess_paise: 0, category_id: "c-soft" });
      }}
    >
      Scan a bill
    </button>
    </>
  ),
}));

const categories = [
  { id: "c-soft", name: "Software and tools", input_credit: "eligible" },
  { id: "c-food", name: "Food and refreshments", input_credit: "blocked" },
  { id: "c-stock", name: "Stock purchase", input_credit: "eligible" },
];
const list: ExpenseList = {
  items: [],
  total: 0,
  month: { month: "2026-12", total_paise: 0, gst_paise: 0, share_paise: 0, expenses: 0, by_category: [] },
  categories,
  partners: [
    { id: "p-a", name: "Simran", share_bp: 3334, me: true },
    { id: "p-b", name: "Harman", share_bp: 3333, me: false },
    { id: "p-c", name: "Akashdeep", share_bp: 3333, me: false },
  ],
  vendors: [{ id: "v1", name: "Agra Leather Works", gstin: "09AAGCP2846L1ZY" }],
  recent: { payees: [{ name: "Amazon Web Services", vendor_id: "", category_id: "c-soft" }, { name: "Agra Leather Works", vendor_id: "v1", category_id: "c-stock" }], payment_mode: "card" },
  scan_ready: true,
  purchase_orders: null,
  revision: 9,
  equal: true,
};

function show(onMore = vi.fn(), onAdded = vi.fn()) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <QuickAddSheet list={list} onClose={() => {}} onAdded={onAdded} onMore={onMore} onOpenOther={() => {}} />
    </QueryClientProvider>,
  );
  return { onMore, onAdded };
}

afterEach(() => vi.unstubAllGlobals());

// Phase 9e1: an expense in two fields. Tapping a payee fills its last category; the rest is filled (paid by you, how
// you paid last, today, split equally); empty fields are said in words; More details carries everything over.
describe("QuickAddSheet", () => {
  it("adds an expense from the amount and a tapped payee", async () => {
    const user = userEvent.setup();
    const saved = { id: "e9", total_paise: 295000, vendor_name: "Amazon Web Services" };
    const { calls } = stubApi([(url, init) => (init.method === "POST" ? [201, { ...saved }] : undefined)]);
    show();
    expect(screen.getByText("Split equally between you, Harman and Akashdeep.")).toBeInTheDocument();
    await user.type(screen.getByLabelText("How much"), "2950");
    await user.click(screen.getByRole("button", { name: "Amazon Web Services" }));
    expect(screen.getByLabelText("Who was paid")).toHaveValue("Amazon Web Services");
    expect(screen.getByRole("combobox", { name: "Category" })).toHaveTextContent("Software and tools");
    expect(screen.getByRole("radio", { name: "Card" })).toHaveAttribute("aria-checked", "true");
    await user.click(screen.getByRole("button", { name: "Add expense" }));
    const body = JSON.parse(String(calls.find((c) => c.init.method === "POST")!.init.body));
    expect(body).toMatchObject({ total_paise: 295000, vendor_name: "Amazon Web Services", category_id: "c-soft", paid_by: "partner", paid_by_partner: "p-a",
      payment_mode: "card", split_mode: "shares", partner_revision: 9 });
  });

  it("says what is missing instead of sending", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([]);
    show();
    await user.click(screen.getByRole("button", { name: "Add expense" }));
    expect(screen.getByText("Write how much was paid.")).toBeInTheDocument();
    expect(screen.getByText("Write who was paid.")).toBeInTheDocument();
    expect(calls.some((c) => c.init.method === "POST")).toBe(false);
  });

  it("carries what was typed into the full form", async () => {
    const user = userEvent.setup();
    stubApi([]);
    const { onMore } = show();
    await user.type(screen.getByLabelText("How much"), "500");
    await user.type(screen.getByLabelText("Who was paid"), "Agra");
    await user.click(screen.getByRole("button", { name: "Agra Leather Works" }));
    await user.click(screen.getByRole("button", { name: "More details" }));
    expect(onMore).toHaveBeenCalledWith(expect.objectContaining({ total: 50000, vendor_name: "Agra Leather Works", vendor_id: "v1", vendor_gstin: "09AAGCP2846L1ZY",
      category_id: "c-stock", paid_by: "partner", paid_by_partner: "p-a" }));
  });

  // Phase 9e2: a scanned bill fills the sheet, each filled field marked until changed, and its GST and bill go with the save.
  it("fills from a scanned bill and saves its GST and bill", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(url, init) => (init.method === "POST" ? [201, { id: "e1", total_paise: 118000, vendor_name: "Amazon Web Services" }] : undefined)]);
    show();
    await user.click(screen.getByRole("button", { name: "Scan a bill" }));
    expect(screen.getByLabelText("How much")).toHaveValue("1180");
    expect(screen.getByLabelText("Who was paid")).toHaveValue("Amazon Web Services");
    expect(screen.getAllByText("Read from the bill. Check it.").length).toBe(4);
    expect(screen.getByText(/Read from the bill: GST ₹180 \(CGST and SGST\) on ₹1,000, bill INV-7, seller GSTIN 27AAPFU0939F1ZV/)).toBeInTheDocument();
    expect(screen.getByText("Bill added: aws.jpg")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Add expense" }));
    const body = JSON.parse(String(calls.find((c) => c.init.method === "POST")!.init.body));
    expect(body).toMatchObject({ total_paise: 118000, vendor_gstin: "27AAPFU0939F1ZV", bill_number: "INV-7", bill_date: "2026-12-04", expense_date: "2026-12-04",
      taxable_paise: 100000, cgst_paise: 9000, sgst_paise: 9000, category_id: "c-soft", add_bills: ["b1"] });
  });

  it("waits while a bill is being sent or read", async () => {
    const user = userEvent.setup();
    stubApi([]);
    show();
    await user.click(screen.getByRole("button", { name: "Start a scan" }));
    expect(screen.getByRole("button", { name: "Add expense" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "More details" })).toBeDisabled();
  });

  it("guesses a category from the words", () => {
    expect(guessCategory("Team lunch at the cafe", categories)).toBe("c-food");
    expect(guessCategory("Domain renewal", categories)).toBe("c-soft");
    expect(guessCategory("Chai and snacks for the shoot", categories)).toBe("c-food");
    expect(guessCategory("Something else", categories)).toBe("");
  });
});
