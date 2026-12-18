import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { blankInvoice, type InvoiceInput } from "../api/invoices";
import { InvoicePaper, type PaperLine, type PaperSeller } from "./invoice-paper";

const seller: PaperSeller = {
  legal_name: "Test Seller Legal",
  trade_name: "NORAVE",
  gstin: "27AAPFU0939F1ZV",
  state_code: "27",
  state_name: "Maharashtra",
  address_line1: "12 Market Road",
  address_line2: "",
  city: "Sometown",
  pincode: "100001",
  email: "",
  phone: "",
  signature_id: "sig-1",
  signatory_name: "Test Signer",
  signatory_title: "Authorised signatory",
  terms: "Goods once sold are exchanged within 7 days.",
  footer: "",
};

const line: PaperLine = {
  description: "Classic Leather Belt, 34",
  sku: "CLB-34",
  hsn: "42033000",
  quantity: 2,
  unit: "NOS",
  price_paise: 149900,
  discount_paise: 10000,
  rate_bp: 1200,
  taxable_paise: 258750,
  cgst_paise: 0,
  sgst_paise: 0,
  igst_paise: 31050,
  total_paise: 289800,
};

function input(patch: Partial<InvoiceInput> = {}): InvoiceInput {
  return { ...blankInvoice(), buyer_name: "Test Buyer", bill_line1: "1 Road", bill_city: "City", bill_pincode: "110001", bill_state: "07", notes: "Thank you.", ...patch };
}

function paper(over: Partial<React.ComponentProps<typeof InvoicePaper>> = {}) {
  const { unmount } = render(
    <InvoicePaper
      seller={seller}
      status="issued"
      number="NRV/26-27/00001"
      date="2026-11-13"
      input={input()}
      placeCode="07"
      placeName="Delhi"
      interstate
      lines={[line]}
      totals={{ taxable_paise: 258750, cgst_paise: 0, sgst_paise: 0, igst_paise: 31050, total_paise: 289800 }}
      words="Rupees Two Thousand Eight Hundred Ninety Eight Only"
      hsn={[{ hsn: "42033000", rate_bp: 1200, taxable_paise: 258750, cgst_paise: 0, sgst_paise: 0, igst_paise: 31050 }]}
      {...over}
    />,
  );
  return { a: screen.getByRole("article"), unmount };
}

describe("InvoicePaper", () => {
  it("prints the GST fields an issued invoice needs", () => {
    const { a } = paper();
    for (const text of ["NORAVE", "Tax invoice", "NRV/26-27/00001", "13 Nov 2026", "Delhi (07)", "Test Buyer", "42033000", "Rupees Two Thousand Eight Hundred Ninety Eight Only", "Thank you.", "Goods once sold are exchanged within 7 days."]) {
      expect(within(a).getAllByText(text, { exact: false }).length).toBeGreaterThan(0);
    }
    expect(within(a).getByText(/GSTIN 27AAPFU0939F1ZV/)).toBeInTheDocument();
    expect(within(a).getAllByText("Discount ₹100").length).toBeGreaterThan(0);
    // The phone list carries the same line, HSN and discount as the table.
    const phone = within(a).getByRole("list", { name: "Lines" });
    expect(within(phone).getByText("42033000")).toBeInTheDocument();
    expect(within(phone).getByText("Discount ₹100")).toBeInTheDocument();
    expect(within(a).getByAltText("Signature")).toBeInTheDocument();
    expect(within(a).queryByText(/Draft, not issued yet/)).not.toBeInTheDocument();
  });

  it("shows IGST between states and CGST plus SGST inside one", () => {
    const first = paper();
    expect(within(first.a).getAllByText("IGST").length).toBeGreaterThan(0);
    expect(within(first.a).queryByText("CGST")).not.toBeInTheDocument();
    first.unmount();
    const { a } = paper({ interstate: false, placeCode: "27", placeName: "Maharashtra" });
    expect(within(a).getAllByText("CGST").length).toBeGreaterThan(0);
    expect(within(a).getAllByText("SGST").length).toBeGreaterThan(0);
    expect(within(a).queryByText("IGST")).not.toBeInTheDocument();
  });

  it("marks drafts and cancelled invoices across the top", () => {
    const first = paper({ status: "draft", number: null, date: null });
    expect(within(first.a).getByText("Draft, not issued yet")).toBeInTheDocument();
    expect(within(first.a).getByText("Given on issue")).toBeInTheDocument();
    expect(within(first.a).getByText("On issue")).toBeInTheDocument();
    first.unmount();
    const { a } = paper({ status: "cancelled" });
    expect(within(a).getByText("Cancelled")).toBeInTheDocument();
  });

  it("adds the delivery address only when it differs", () => {
    const first = paper();
    expect(within(first.a).queryByText("Ship to")).not.toBeInTheDocument();
    first.unmount();
    const { a } = paper({ input: input({ ship_same: false, ship_name: "Gift Receiver", ship_line1: "9 Other Road", ship_city: "Town", ship_pincode: "400001", ship_state: "27" }) });
    expect(within(a).getByText("Ship to")).toBeInTheDocument();
    expect(within(a).getByText("Gift Receiver")).toBeInTheDocument();
  });

  it("waits for the seller instead of saying the details are missing", () => {
    const first = paper({ seller: null, sellerPending: true, status: "draft" });
    expect(within(first.a).queryByText("Seller details missing")).not.toBeInTheDocument();
    first.unmount();
    const { a } = paper({ seller: null, status: "draft" });
    expect(within(a).getByText("Seller details missing")).toBeInTheDocument();
    expect(within(a).getByText("No signature yet")).toBeInTheDocument();
  });

  it("says when there are no lines yet", () => {
    const { a } = paper({ status: "draft", lines: [], hsn: [] });
    expect(within(within(a).getByRole("list", { name: "Lines" })).getByText("No lines yet")).toBeInTheDocument();
    expect(within(a).queryByText("Tax by HSN code")).not.toBeInTheDocument();
  });
});
