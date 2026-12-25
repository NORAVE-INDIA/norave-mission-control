import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { stubApi, type Route } from "@/test/api-mock";

import { blankInvoice, type Invoice } from "../api/invoices";
import { InvoiceEditor } from "./invoice-editor";
import { sellerPage } from "./seller-fixtures";

let granted: string[] = [];
const push = vi.fn();
const replace = vi.fn();
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => ({ can: (p: string) => granted.includes(p) }) }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push, replace }), usePathname: () => "/invoices/new", useSearchParams: () => new URLSearchParams() }));

const signed = { signature: { id: "sig-1", width: 300, height: 100, method: "drawn" } };
const zero = { taxable_paise: 0, cgst_paise: 0, sgst_paise: 0, igst_paise: 0, total_paise: 0 };

function draft(over: Partial<Invoice> = {}): Invoice {
  return {
    ...blankInvoice(), id: "inv-1", status: "draft", number: null, fy: null, place_of_supply: "", place_of_supply_name: "", interstate: false,
    totals: zero, amount_words: "Rupees Zero Only", saved_lines: [], hsn_summary: [], seller: null, cancel_reason: null, created_by_name: "Test Person",
    created_at: "2026-11-13T00:00:00Z", updated_by_name: "Test Person", updated_at: "2026-11-13T00:00:00Z", issued_by_name: null, issued_at: null,
    cancelled_by_name: null, cancelled_at: null, events: [], email_ready: false, eway_needed: false,
    issue: { next_number: "NRV/26-27/00001", today: "2026-11-13", min_date: "2026-04-01", missing: {}, blocker: "", duplicate: null },
    ...over,
  };
}

const preview: Route = (u) => (u.includes("/v1/finance/invoices/preview") ? [200, { place_of_supply: "", place_of_supply_name: "", seller_state: "27", interstate: false, lines: [], totals: zero, amount_words: "Rupees Zero Only", hsn_summary: [] }] : undefined);

function show(invoice: Invoice | null = null) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <InvoiceEditor invoice={invoice} />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  granted = ["invoices.view", "invoices.issue"];
  replace.mockReset();
  vi.spyOn(window.history, "replaceState").mockImplementation(() => undefined);
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("InvoiceEditor", () => {
  it("saves a draft first, then marks what an issued invoice still needs", async () => {
    const user = userEvent.setup();
    const missing = { buyer_name: "Add the buyer's name.", bill_state: "Choose the state.", lines: "Add at least one line." };
    const { calls } = stubApi([
      (u) => (u.includes("/v1/finance/seller") ? [200, sellerPage(signed)] : undefined),
      preview,
      (u, init) => (u.endsWith("/v1/finance/invoices") && init.method === "POST" ? [201, draft({ issue: { ...draft().issue!, missing } })] : undefined),
    ]);
    show();
    await user.click(screen.getByRole("button", { name: "Issue invoice" }));
    expect(await screen.findByText("Fill in the highlighted fields before issuing.")).toBeInTheDocument();
    expect(screen.getByText("Add the buyer's name.")).toBeInTheDocument();
    expect(screen.getByText("Add at least one line.")).toBeInTheDocument();
    expect(calls.filter((c) => c.url.includes("/issue"))).toHaveLength(0);
    expect(window.history.replaceState).toHaveBeenCalledWith(null, "", "/invoices/inv-1");
  });

  it("asks once with the number, total and buyer, then issues", async () => {
    const user = userEvent.setup();
    const saved = draft({ buyer_name: "Test Buyer", totals: { ...zero, total_paise: 249900 } });
    const { calls } = stubApi([
      (u) => (u.includes("/v1/finance/seller") ? [200, sellerPage(signed)] : undefined),
      preview,
      (u, init) => (u.includes("/v1/finance/invoices/inv-1/issue") && init.method === "POST" ? [200, { ...saved, status: "issued", number: "NRV/26-27/00001", issue: null }] : undefined),
    ]);
    show(saved);
    await user.click(screen.getByRole("button", { name: "Issue invoice" }));
    expect(await screen.findByText("Issue NRV/26-27/00001 for ₹2,499 to Test Buyer? An issued invoice cannot be changed.")).toBeInTheDocument();
    await user.click(screen.getAllByRole("button", { name: "Issue invoice" }).at(-1)!);
    await waitFor(() => expect(replace).toHaveBeenCalledWith("/invoices/inv-1"));
    expect(calls.filter((c) => c.url.includes("/issue"))).toHaveLength(1);
  });

  it("refuses to issue a second invoice for the same order and says which one exists", async () => {
    const user = userEvent.setup();
    const saved = draft({ source: "amazon_order", reference: "402-1234567-1234567", issue: { ...draft().issue!, duplicate: "NRV/26-27/00004" } });
    stubApi([(u) => (u.includes("/v1/finance/seller") ? [200, sellerPage(signed)] : undefined), preview]);
    show(saved);
    expect(screen.getByText(/Check the order in Seller Central first/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Issue invoice" }));
    expect(await screen.findByText(/Invoice NRV\/26-27\/00004 was already issued for this order\. Cancel it first/)).toBeInTheDocument();
    expect(screen.queryByText(/An issued invoice cannot be changed/)).not.toBeInTheDocument();
  });

  it("points to the seller details when there is no signature yet", async () => {
    stubApi([(u) => (u.includes("/v1/finance/seller") ? [200, sellerPage()] : undefined), preview]);
    show();
    expect(await screen.findByText(/Add a signature in the seller details before issuing\./)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Open seller details" })).toHaveAttribute("href", "/invoices/seller");
  });

  it("closes the discard question once the draft is gone, so Back never finds it open", async () => {
    const user = userEvent.setup();
    stubApi([
      (u) => (u.includes("/v1/finance/seller") ? [200, sellerPage(signed)] : undefined),
      preview,
      (u, init) => (u.endsWith("/v1/finance/invoices/inv-1/discard") && init.method === "POST" ? [204, null] : undefined),
    ]);
    show(draft());
    await user.click(screen.getByRole("button", { name: /Discard/ }));
    await user.click(await screen.findByRole("button", { name: "Discard draft" }));
    await waitFor(() => expect(push).toHaveBeenCalledWith("/invoices"));
    await waitFor(() => expect(screen.queryByText("Discard this draft?")).not.toBeInTheDocument());
  });

  it("warns before leaving with unsaved changes", async () => {
    const user = userEvent.setup();
    stubApi([(u) => (u.includes("/v1/finance/seller") ? [200, sellerPage(signed)] : undefined), preview]);
    show();
    await user.type(screen.getByLabelText("Name"), "Test Buyer");
    const e = new Event("beforeunload", { cancelable: true });
    window.dispatchEvent(e);
    expect(e.defaultPrevented).toBe(true);
    expect(screen.getByText("Not saved yet.")).toBeInTheDocument();
  });

  it("locks the form for someone who may only look", () => {
    granted = ["invoices.view"];
    stubApi([(u) => (u.includes("/v1/finance/seller") ? [200, sellerPage(signed)] : undefined), preview]);
    show(draft());
    expect(screen.getByLabelText("Name")).toBeDisabled();
    expect(screen.getByRole("button", { name: "Issue invoice" })).toBeDisabled();
  });
});
