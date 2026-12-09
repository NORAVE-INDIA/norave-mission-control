import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";

import type { OrderDetail } from "../api/schemas";
import { ReturnSettlePart, allowed, doneText, firstChoice, toFinish } from "./order-return-settle";

let granted: string[] = [];
const mutate = vi.fn();
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
vi.mock("../api/hooks", () => ({ useSettleReturn: () => ({ mutate, isPending: false }) }));

type Request = OrderDetail["returns"][number];
type Piece = Request["pieces"][number];
const check = (fine: boolean, quantity = 1) => ({ id: `c${quantity}${fine}`, quantity, fine, why: fine ? "" : "worn", note: "", photo: false, by: "Harman", at: "2026-12-10T08:30:00Z" }) as Piece["checks"][number];
const piece = (over: Partial<Piece> = {}): Piece => ({
  line: "l1", name: "Ranch Boot", size: "9", colour: "", quantity: 1, reason: "size", new_size: "10", left: 0, checks: [check(true)], outcome: "", refund_paise: 0, ...over,
});
const request = (over: Partial<Request> = {}): Request =>
  ({ number: "R-1001", state: "arrived", pieces: [piece()], refund: "", refund_paise: 0, send_back_reason: "", exchange_number: "", exchange_order_id: "", ...over }) as unknown as Request;
const order = (over: Partial<OrderDetail> = {}) => ({ id: "o1", number: "NRV-1001", invoice: null, ...over }) as unknown as OrderDetail;
const invoice = (notes: { return_number: string }[] = []) => ({ id: "i1", number: "NRV/26-27/00001", status: "issued", credit_note: null, credit_notes: notes, eway_needed: false });

describe("settling a return", () => {
  it("offers a new size only to a fine piece that asked for one, and sending back only when none came back fine", () => {
    expect(allowed(piece(), true)).toEqual({ refund: "", new_size: "", send_back: "It came back fine." });
    expect(allowed(piece({ reason: "damaged", new_size: "" }), true).new_size).toBe("No other size was asked for.");
    const worn = piece({ checks: [check(false)] });
    expect(allowed(worn, true)).toEqual({ refund: "", new_size: "It did not come back fine.", send_back: "" });
    expect(allowed(piece(), false).refund).toBe("Only owners and admins refund.");
  });

  it("starts each piece on its likely outcome, never a refund the person may not make", () => {
    expect(firstChoice(piece(), true)).toBe("new_size");
    expect(firstChoice(piece({ checks: [check(false)] }), false)).toBe("send_back");
    expect(firstChoice(piece({ reason: "damaged", new_size: "" }), true)).toBe("refund");
    expect(firstChoice(piece({ reason: "damaged", new_size: "" }), false)).toBe("");
  });

  it("finishes a settled request whose refund did not go through or whose credit note is missing", () => {
    const refunded = request({ state: "refunded", pieces: [piece({ outcome: "refund", refund_paise: 149900 })] });
    expect(toFinish(order({ invoice: invoice() } as Partial<OrderDetail>), refunded)).toBe(true);
    expect(toFinish(order({ invoice: invoice([{ return_number: "R-1001" }]) } as Partial<OrderDetail>), refunded)).toBe(false);
    expect(toFinish(order(), refunded)).toBe(false); // a test order has no invoice
    expect(toFinish(order(), request({ state: "settled", refund: "failed" }))).toBe(true);
    expect(toFinish(order(), request())).toBe(false);
  });

  it("says what settling did", () => {
    expect(doneText("R-1001", { refund_paise: 149900, refund: "processed", exchange_number: "NRV-2080", credit_note: "CN/26-27/00002" })).toBe(
      "R-1001 is settled and the shopper is emailed. ₹1,499 is refunded. Exchange order NRV-2080 is ready to pack and send. Credit note CN/26-27/00002 is made.",
    );
    expect(doneText("R-1001", { refund_paise: 0, refund: "", exchange_number: "", credit_note: "" })).toBe("R-1001 is settled and the shopper is emailed.");
  });

  it("lets the people who pack and send settle, and sends a new size on the settle route", () => {
    granted = ["orders.fulfil"];
    render(<ReturnSettlePart order={order()} request={request()} onDone={() => {}} />);
    fireEvent.click(screen.getByRole("button", { name: "Settle" }));
    expect(screen.getByRole("radio", { name: /Refund/ })).toBeDisabled();
    expect(screen.getByRole("radio", { name: /Send the new size/ })).toHaveAttribute("aria-checked", "true");
    fireEvent.click(screen.getByRole("button", { name: "Settle the request" }));
    expect(mutate).toHaveBeenCalledWith(
      { id: "o1", number: "R-1001", body: { lines: [{ line: "l1", outcome: "new_size" }], send_back_reason: "" }, refund: false },
      expect.anything(),
    );
  });

  it("asks why a piece is sent back before settling", () => {
    granted = ["orders.fulfil"];
    mutate.mockClear();
    render(<ReturnSettlePart order={order()} request={request({ pieces: [piece({ checks: [check(false)] })] })} onDone={() => {}} />);
    fireEvent.click(screen.getByRole("button", { name: "Settle" }));
    fireEvent.click(screen.getByRole("button", { name: "Settle the request" }));
    expect(mutate).not.toHaveBeenCalled();
    expect(screen.getByText("Say why it is sent back, in words the shopper reads.")).toBeInTheDocument();
  });

  it("tells operations when only a refund can settle a piece, instead of a form with nothing to choose", () => {
    granted = ["orders.fulfil"];
    render(<ReturnSettlePart order={order()} request={request({ pieces: [piece({ reason: "damaged", new_size: "" })] })} onDone={() => {}} />);
    expect(screen.queryByRole("button", { name: "Settle" })).toBeNull();
    expect(screen.getByText(/Only owners and admins settle this request/)).toBeInTheDocument();
  });

  it("tells a viewer who settles, and nothing before every piece is checked in", () => {
    granted = [];
    render(<ReturnSettlePart order={order()} request={request()} onDone={() => {}} />);
    expect(screen.getByText("Only owners, admins and operations settle a return. A refund is for owners and admins.")).toBeInTheDocument();
    granted = ["orders.fulfil"];
    const { container } = render(<ReturnSettlePart order={order()} request={request({ pieces: [piece({ left: 1 })] })} onDone={() => {}} />);
    expect(container).toBeEmptyDOMElement();
  });
});
