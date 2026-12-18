import { fireEvent, render, screen, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import type { OrderDetail } from "../api/schemas";
import { CameBackPart } from "./order-came-back";

const { mark } = vi.hoisted(() => ({ mark: vi.fn() }));
vi.mock("../api/hooks", () => ({
  useOrderAction: () => ({ mutate: mark, isPending: false }),
  useOrderStep: () => ({ mutate: vi.fn(), isPending: false }),
  useRefundAfterLeft: () => ({ mutate: vi.fn(), isPending: false }),
}));
vi.mock("./order-fulfil", () => ({ CourierFields: () => null }));

const back = { reason: "refused", words: "Refused by the shopper", note: "Said no at the door", by: "Ops", at: "2026-12-03T05:00:00Z" };
const order = (status: string, came_back: OrderDetail["came_back"], refunds: { status: string }[] = []) =>
  ({ id: "o1", number: "NRV-1001", total_paise: 349900, status, came_back, courier: "DTDC", version: 3, payments: [{ status: "captured" }], refunds }) as unknown as OrderDetail;

describe("came back to us", () => {
  it("is only for an order on its way, and acting is only for the people who pack", () => {
    const { container, rerender } = render(<CameBackPart order={order("delivered", null)} allowed canRefund={false} onDone={() => {}} />);
    expect(container).toBeEmptyDOMElement();
    rerender(<CameBackPart order={order("shipped", null)} allowed={false} canRefund={false} onDone={() => {}} />);
    expect(container).toBeEmptyDOMElement();
    rerender(<CameBackPart order={order("shipped", null)} allowed canRefund={false} onDone={() => {}} />);
    expect(screen.getByRole("button", { name: "Came back to us" })).toBeInTheDocument();
  });

  it("shows why and when to everyone, with Send again for the people who pack", () => {
    const { rerender } = render(<CameBackPart order={order("shipped", back)} allowed={false} canRefund={false} onDone={() => {}} />);
    expect(screen.getByText("Refused by the shopper")).toBeInTheDocument();
    expect(screen.getByText("Said no at the door")).toBeInTheDocument();
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.getByText("Only owners, admins and operations send a parcel again, and only owners and admins refund it.")).toBeInTheDocument();
    rerender(<CameBackPart order={order("shipped", back)} allowed canRefund={false} onDone={() => {}} />);
    expect(screen.getByRole("button", { name: "Send again" })).toBeInTheDocument();
  });

  // 13b-3d: only owners and admins refund; the people who pack are told why.
  it("offers Refund on a parcel back with us, and Lost by the courier on one on its way, to owners and admins", () => {
    const { rerender } = render(<CameBackPart order={order("shipped", back)} allowed canRefund={false} onDone={() => {}} />);
    expect(screen.queryByRole("button", { name: "Refund" })).toBeNull();
    expect(screen.getByText("Only owners and admins refund an order.")).toBeInTheDocument();
    rerender(<CameBackPart order={order("shipped", back)} allowed canRefund onDone={() => {}} />);
    expect(screen.getByRole("button", { name: "Refund" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Send again" })).toBeInTheDocument();
    rerender(<CameBackPart order={order("shipped", null)} allowed canRefund onDone={() => {}} />);
    expect(screen.getByRole("button", { name: "Lost by the courier, refund" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Came back to us" })).toBeInTheDocument();
  });

  it("offers the refund again on a returned order whose refund has not gone through", () => {
    const { container, rerender } = render(<CameBackPart order={order("returned", null)} allowed canRefund onDone={() => {}} />);
    expect(screen.getByRole("button", { name: "Send the refund again" })).toBeInTheDocument();
    rerender(<CameBackPart order={order("returned", null)} allowed canRefund={false} onDone={() => {}} />);
    expect(screen.getByText("Only owners and admins refund an order.")).toBeInTheDocument();
    rerender(<CameBackPart order={order("returned", null, [{ status: "processed" }])} allowed canRefund onDone={() => {}} />);
    expect(container).toBeEmptyDOMElement();
  });

  it("asks why it came back with a card for each reason, one tap each", () => {
    render(<CameBackPart order={order("shipped", null)} allowed canRefund={false} onDone={() => {}} />);
    fireEvent.click(screen.getByRole("button", { name: "Came back to us" }));
    const dialog = screen.getByRole("dialog");
    const reasons = within(dialog).getByRole("radiogroup", { name: "Why it came back" });
    expect(within(reasons).getAllByRole("radio").map((r) => r.textContent)).toEqual(["Refused by the shopper", "Nobody at home", "A wrong address", "Something elseSay what happened in the note"]);
    fireEvent.click(within(reasons).getByRole("radio", { name: "Nobody at home" }));
    expect(within(reasons).getByRole("radio", { name: "Nobody at home" })).toHaveAttribute("aria-checked", "true");
    fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
    expect(mark.mock.calls[0][0]).toMatchObject({ id: "o1", body: { reason: "not_at_home" } });
  });
});
