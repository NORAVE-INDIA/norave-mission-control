import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import { blankInvoice, type Invoice } from "../api/invoices";
import { InvoiceActions } from "./invoice-actions";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => ({ can: (p: string) => granted.includes(p) }) }));

const zero = { taxable_paise: 0, cgst_paise: 0, sgst_paise: 0, igst_paise: 0, total_paise: 0 };

function issued(over: Partial<Invoice> = {}): Invoice {
  return {
    ...blankInvoice(), id: "inv-1", status: "issued", number: "NRV/26-27/00001", fy: "26-27", place_of_supply: "07", place_of_supply_name: "Delhi",
    interstate: true, totals: zero, amount_words: "Rupees Zero Only", saved_lines: [], hsn_summary: [], seller: null, cancel_reason: null,
    created_by_name: "Test Person", created_at: "2026-11-13T00:00:00Z", updated_by_name: "Test Person", updated_at: "2026-11-13T00:00:00Z",
    issued_by_name: "Test Person", issued_at: "2026-11-13T00:00:00Z", cancelled_by_name: null, cancelled_at: null, events: [], issue: null,
    email_ready: true, eway_needed: false, buyer_email: "buyer@example.com",
    ...over,
  };
}

function show(invoice: Invoice, onNotice = vi.fn()) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <InvoiceActions invoice={invoice} onNotice={onNotice} />
    </QueryClientProvider>,
  );
  return onNotice;
}

beforeEach(() => {
  granted = ["invoices.view", "invoices.issue", "integrations.view"];
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("InvoiceActions", () => {
  it("links the PDF to download and to open, through Mission Control", () => {
    stubApi([]);
    show(issued());
    expect(screen.getByRole("link", { name: "Download PDF" }).getAttribute("href")).toMatch(/\/v1\/finance\/invoices\/inv-1\/pdf$/);
    const open = screen.getByRole("link", { name: "Open PDF" });
    expect(open.getAttribute("href")).toMatch(/\/v1\/finance\/invoices\/inv-1\/pdf\?view=1$/);
    expect(open).toHaveAttribute("target", "_blank");
  });

  it("emails the invoice to the buyer's address, which can be changed", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(u, init) => (u.endsWith("/v1/finance/invoices/inv-1/email") && init.method === "POST" ? [200, issued()] : undefined)]);
    const onNotice = show(issued());
    await user.click(screen.getByRole("button", { name: "Email to customer" }));
    const field = screen.getByLabelText("Customer's email");
    expect(field).toHaveValue("buyer@example.com");
    await user.clear(field);
    await user.type(field, "other@example.com");
    await user.click(screen.getByRole("button", { name: "Send invoice" }));
    await vi.waitFor(() => expect(onNotice).toHaveBeenCalledWith("NRV/26-27/00001 was emailed."));
    const sent = calls.find((c) => c.url.endsWith("/email"));
    expect(JSON.parse(String(sent?.init.body))).toEqual({ to: "other@example.com" });
  });

  it("shows a wrong address on the field and other refusals above it", async () => {
    const user = userEvent.setup();
    let reply = error(422, "VALIDATION", "Please check the email address.", { to: "Enter an email address like name@example.com." });
    stubApi([(u) => (u.endsWith("/email") ? reply : undefined)]);
    show(issued());
    await user.click(screen.getByRole("button", { name: "Email to customer" }));
    await user.click(screen.getByRole("button", { name: "Send invoice" }));
    expect(await screen.findByText("Enter an email address like name@example.com.")).toBeInTheDocument();
    reply = error(422, "EMAIL_REFUSED", "Resend refused the email: The domain is not verified.");
    await user.click(screen.getByRole("button", { name: "Send invoice" }));
    expect(await screen.findByText("Resend refused the email: The domain is not verified.")).toBeInTheDocument();
  });

  it("says how to send it when email is not set up", () => {
    stubApi([]);
    show(issued({ email_ready: false }));
    expect(screen.queryByRole("button", { name: "Email to customer" })).not.toBeInTheDocument();
    expect(screen.getByText(/Email is not set up yet\. Download the PDF and send it on WhatsApp/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Integrations" })).toHaveAttribute("href", "/integrations");
  });

  it("offers no email for a cancelled invoice", () => {
    stubApi([]);
    show(issued({ status: "cancelled" }));
    expect(screen.getByRole("link", { name: "Download PDF" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Email to customer" })).not.toBeInTheDocument();
    expect(screen.queryByText(/Email is not set up yet/)).not.toBeInTheDocument();
  });

  it("hides email from a person without the issue permission", () => {
    granted = ["invoices.view"];
    stubApi([]);
    show(issued({ email_ready: false }));
    expect(screen.queryByRole("button", { name: "Email to customer" })).not.toBeInTheDocument();
    expect(screen.queryByText(/Email is not set up yet/)).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Open PDF" })).toBeInTheDocument();
  });
});
