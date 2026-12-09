import { fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { CourierChoice, OrderDetail } from "../api/schemas";
import { BookingFacts, BookShiprocket, courierOrder } from "./order-booking";

const mutate = vi.fn();
let choice: { data?: CourierChoice; isPending: boolean; isError: boolean; isFetching: boolean; error?: unknown; refetch: () => void };
vi.mock("../api/hooks", () => ({ useBookingStep: () => ({ mutate, isPending: false }), useCourierChoice: () => choice }));

const couriers: CourierChoice = {
  list: [
    { id: 12, name: "Xpressbees Air", days: 2, rating: 4.2, rate_paise: 11850 },
    { id: 43, name: "Delhivery Surface", days: 4, rating: 4.6, rate_paise: 7200 },
  ],
  recommended: 43,
  wallet_paise: 250000,
  refused: "",
};
const order = (booking: OrderDetail["booking"] = null) => ({ id: "o1", version: 3, status: "packed", booking }) as unknown as OrderDetail;
const booking = { courier: "Delhivery Surface", tracking: "SR1", rate_paise: 7200, days: 4, pickup_on: null, pickup_error: "", label_url: "", by: "Ops", at: "2026-12-09T06:00:00Z", busy: false, cancellable: false };

beforeEach(() => {
  mutate.mockReset();
  choice = { data: couriers, isPending: false, isError: false, isFetching: false, refetch: vi.fn() };
});

describe("Book with Shiprocket", () => {
  it("puts Shiprocket's pick first and books it with the order's version", () => {
    expect(courierOrder(couriers).map((c) => c.id)).toEqual([43, 12]);
    render(<BookShiprocket order={order()} onDone={() => {}} />);
    expect(screen.getByText("Shiprocket's pick")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Book with Delhivery Surface" }));
    expect(mutate).toHaveBeenCalledWith({ id: "o1", body: { courier_id: 43, version: 3 } }, expect.anything());
  });

  it("books the courier picked instead", () => {
    render(<BookShiprocket order={order()} onDone={() => {}} />);
    fireEvent.click(screen.getByLabelText(/Xpressbees Air/));
    fireEvent.click(screen.getByRole("button", { name: "Book with Xpressbees Air" }));
    expect(mutate).toHaveBeenCalledWith({ id: "o1", body: { courier_id: 12, version: 3 } }, expect.anything());
  });

  it("warns when the wallet is too low, and offers no booking where it is refused", () => {
    choice = { ...choice, data: { ...couriers, wallet_paise: 5000, refused: "Booking with Shiprocket works only on the live Mission Control. Here, dispatch by hand below." } };
    render(<BookShiprocket order={order()} onDone={() => {}} />);
    expect(screen.getByText(/Too low for this courier/)).toBeInTheDocument();
    expect(screen.getByText(/works only on the live Mission Control/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Book with/ })).toBeNull();
  });

  it("says plainly when no courier takes the parcel", () => {
    choice = { ...choice, data: { ...couriers, list: [] } };
    render(<BookShiprocket order={order()} onDone={() => {}} />);
    expect(screen.getByText(/No courier takes a parcel to this pin code/)).toBeInTheDocument();
  });
});

describe("the booking on the order", () => {
  it("a failed pickup can be asked for again by the people who book", () => {
    render(<BookingFacts order={order({ ...booking, pickup_error: "Shiprocket did not book the pickup." })} allowed onDone={() => {}} />);
    expect(screen.getByRole("alert")).toHaveTextContent("Shiprocket did not book the pickup.");
    fireEvent.click(screen.getByRole("button", { name: "Ask for the pickup again" }));
    expect(mutate).toHaveBeenCalledWith({ id: "o1", body: {} }, expect.anything());
  });

  it("a booking the order did not leave with can be cancelled, and others are told who may", () => {
    render(<BookingFacts order={order({ ...booking, cancellable: true })} allowed={false} onDone={() => {}} />);
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.getByText("Only owners, admins and operations book couriers.")).toBeInTheDocument();
  });

  it("shows the pickup day and the label", () => {
    render(<BookingFacts order={order({ ...booking, pickup_on: "2026-12-10T00:00:00Z", label_url: "https://labels.example/l.pdf" })} allowed onDone={() => {}} />);
    expect(screen.getByText(/Pickup on 10 Dec 2026/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /Print the label/ })).toHaveAttribute("href", "https://labels.example/l.pdf");
  });
});
