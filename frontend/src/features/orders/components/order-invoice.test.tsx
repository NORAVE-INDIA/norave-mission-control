import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";

import type { OrderDetail } from "../api/schemas";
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
