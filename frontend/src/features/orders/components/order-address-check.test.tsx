import { fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { OrderDetail } from "../api/schemas";
import { AddressCheckNote } from "./order-address-check";

let fulfil = true;
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => ({ can: (p: string) => p === "orders.fulfil" && fulfil }) }));
const mutate = vi.fn();
vi.mock("../api/hooks", () => ({ useOrderAction: () => ({ mutate, isPending: false }) }));

const check = { problems: ["No courier reaches this pin code.", "The phone number looks made up."], checked_at: "2026-12-09T05:00:00Z", fine_by: "", fine_at: null };
const order = (status: string, address_check: OrderDetail["address_check"]) => ({ id: "o1", status, address_check }) as unknown as OrderDetail;

beforeEach(() => {
  fulfil = true;
  mutate.mockReset();
});

describe("the address check before dispatch", () => {
  it("shows nothing when the address looked right", () => {
    const { container } = render(<AddressCheckNote order={order("paid", null)} onDone={() => {}} />);
    expect(container).toBeEmptyDOMElement();
  });

  it("lists what needs a look, and It is right marks it for the people who pack", () => {
    render(<AddressCheckNote order={order("paid", check)} onDone={() => {}} />);
    expect(screen.getByText("Address needs a look before dispatch")).toBeInTheDocument();
    expect(screen.getByText("No courier reaches this pin code.")).toBeInTheDocument();
    expect(screen.getByText("The phone number looks made up.")).toBeInTheDocument();
    expect(screen.getByText("Ask the shopper, then change it below, or say it is right.")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "It is right" }));
    expect(mutate).toHaveBeenCalledWith({ id: "o1", body: {} }, expect.anything());
  });

  it("on a packed order there is no change below, so it only asks to say it is right", () => {
    render(<AddressCheckNote order={order("packed", check)} onDone={() => {}} />);
    expect(screen.getByText("Ask the shopper. If it is right, say so here.")).toBeInTheDocument();
  });

  it("tells everyone else who puts it right, with no button", () => {
    fulfil = false;
    render(<AddressCheckNote order={order("paid", check)} onDone={() => {}} />);
    expect(screen.getByText("No courier reaches this pin code.")).toBeInTheDocument();
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.getByText("Only owners, admins and operations put an address right.")).toBeInTheDocument();
  });

  it("once marked, says who said it is right", () => {
    render(<AddressCheckNote order={order("paid", { ...check, fine_by: "Ops Person", fine_at: "2026-12-09T06:00:00Z" })} onDone={() => {}} />);
    expect(screen.getByText(/Ops Person said it is right/)).toBeInTheDocument();
    expect(screen.queryByRole("button")).toBeNull();
  });
});
