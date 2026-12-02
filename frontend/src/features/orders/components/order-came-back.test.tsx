import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import type { OrderDetail } from "../api/schemas";
import { CameBackPart } from "./order-came-back";

vi.mock("../api/hooks", () => ({ useOrderAction: () => ({ mutate: vi.fn(), isPending: false }), useOrderStep: () => ({ mutate: vi.fn(), isPending: false }) }));
vi.mock("./order-fulfil", () => ({ CourierFields: () => null }));

const back = { reason: "refused", words: "Refused by the shopper", note: "Said no at the door", by: "Ops", at: "2026-12-03T05:00:00Z" };
const order = (status: string, came_back: OrderDetail["came_back"]) => ({ id: "o1", status, came_back, courier: "DTDC", version: 3 }) as OrderDetail;

describe("came back to us", () => {
  it("is only for an order on its way, and acting is only for the people who pack", () => {
    const { container, rerender } = render(<CameBackPart order={order("delivered", null)} allowed onDone={() => {}} />);
    expect(container).toBeEmptyDOMElement();
    rerender(<CameBackPart order={order("shipped", null)} allowed={false} onDone={() => {}} />);
    expect(container).toBeEmptyDOMElement();
    rerender(<CameBackPart order={order("shipped", null)} allowed onDone={() => {}} />);
    expect(screen.getByRole("button", { name: "Came back to us" })).toBeInTheDocument();
  });

  it("shows why and when to everyone, with Send again for the people who pack", () => {
    const { rerender } = render(<CameBackPart order={order("shipped", back)} allowed={false} onDone={() => {}} />);
    expect(screen.getByText("Refused by the shopper")).toBeInTheDocument();
    expect(screen.getByText("Said no at the door")).toBeInTheDocument();
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.getByText("Only owners, admins and operations send a parcel again.")).toBeInTheDocument();
    rerender(<CameBackPart order={order("shipped", back)} allowed onDone={() => {}} />);
    expect(screen.getByRole("button", { name: "Send again" })).toBeInTheDocument();
  });
});
