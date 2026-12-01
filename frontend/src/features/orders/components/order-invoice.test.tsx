import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";

import type { OrderDetail } from "../api/schemas";
import { ParcelFacts } from "./order-fulfil";
import { InvoicePart } from "./order-invoice";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
beforeEach(() => {
  granted = ["orders.view", "orders.fulfil"];
});

const order = (over: Partial<OrderDetail>) => ({ id: "o1", status: "paid", is_test: false, invoice: null, vouchers: [], ...over }) as unknown as OrderDetail;
const RECEIPT = { kind: "receipt" as const, number: "RCT-26-27-00001", amount_paise: 249900, issued_on: "2026-12-02T00:00:00Z" };
const REFUND = { kind: "refund" as const, number: "RFD-26-27-00001", amount_paise: 249900, issued_on: "2026-12-03T00:00:00Z" };

describe("InvoicePart", () => {
  it("shows nothing for a paid order with no receipt (a test order)", () => {
    const { container } = render(<InvoicePart order={order({ is_test: true })} />);
    expect(container).toBeEmptyDOMElement();
  });

  it("shows the receipt as soon as the order is paid, before packing", () => {
    render(<InvoicePart order={order({ vouchers: [RECEIPT] })} />);
    expect(screen.getByRole("heading", { name: "Invoice and receipts" })).toBeInTheDocument();
    expect(screen.getByText("RCT-26-27-00001")).toBeInTheDocument();
    expect(screen.getByText(", ₹2,499 on 2 Dec 2026")).toBeInTheDocument();
    expect(screen.queryByText(/Download invoice/)).not.toBeInTheDocument();
  });

  it("shows the refund voucher beside the receipt, to a role that cannot print invoices too", () => {
    granted = ["orders.view"];
    render(<InvoicePart order={order({ status: "cancelled", vouchers: [RECEIPT, REFUND] })} />);
    expect(screen.getByText(/^Refund voucher/)).toBeInTheDocument();
    expect(screen.getByText("RFD-26-27-00001")).toBeInTheDocument();
    expect(screen.getByText(", ₹2,499 on 3 Dec 2026")).toBeInTheDocument();
  });
});

describe("ParcelFacts", () => {
  const base = { id: "o1", number: "NRV-1232", status: "shipped", courier: "Shiprocket", tracking: "SR1", tracking_url: "https://shiprocket.co/tracking/SR1", charge_paise: null, shipped_at: null, delivered_at: null };
  it("shows our step, the courier's scans and the shopper's own page beside the team-only courier page", () => {
    const order = { ...base, track_key: "k".repeat(32), parcel: { step: "on_the_road", expected_by: "2026-12-05T12:30:00Z", last_tracked_at: "2026-12-03T08:53:00Z", events: [{ at: "2026-12-03T08:53:00Z", step: "on_the_road", city: "Delhi", activity: "Bag Received at Facility" }] } } as unknown as OrderDetail;
    render(<ParcelFacts order={order} />);
    expect(screen.getByText("On the road")).toBeInTheDocument();
    expect(screen.getByText("Bag Received at Facility")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /See it as the shopper does/ })).toHaveAttribute("href", expect.stringMatching(/\/track\/NRV-1232\?k=k{32}$/));
    expect(screen.getByRole("link", { name: /Courier's page/ })).toHaveAttribute("href", "https://shiprocket.co/tracking/SR1");
  });
  it("keeps the courier's page from roles that do not handle parcels, saying why", () => {
    granted = ["orders.view"];
    render(<ParcelFacts order={{ ...base, track_key: "", parcel: null } as unknown as OrderDetail} />);
    expect(screen.queryByRole("link", { name: /Courier's page/ })).not.toBeInTheDocument();
    expect(screen.getByText(/Only owners, admins, operations and finance open the courier's page/)).toBeInTheDocument();
  });
  it("before the first scan says steps will appear, and without the email no shopper link", () => {
    render(<ParcelFacts order={{ ...base, track_key: "", parcel: null } as unknown as OrderDetail} />);
    expect(screen.getByText(/No scan from the courier yet/)).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: /See it as the shopper does/ })).not.toBeInTheDocument();
  });
});
