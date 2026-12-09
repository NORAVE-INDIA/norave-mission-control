import { fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";

import type { OrderDetail } from "../api/schemas";
import { ReturnPickupPart, pickupText } from "./order-return-pickup";

let granted: string[] = [];
const book = vi.fn();
const again = vi.fn();
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
vi.mock("../api/hooks", () => ({
  useReturnPickup: (step: string) => ({ mutate: step === "again" ? again : book, isPending: false }),
}));

type Request = OrderDetail["returns"][number];
type Pickup = NonNullable<Request["pickup"]>;
const pickup = (over: Partial<Pickup> = {}): Pickup => ({
  courier: "Delhivery",
  tracking: "SR123456789",
  pickup_on: "2026-12-12",
  pickup_error: "",
  shiprocket: true,
  by: "Harman",
  busy: false,
  ...over,
});
const request = (over: Partial<Request> = {}): Request =>
  ({ number: "R-1001", state: "approved", pickup: null, ...over }) as unknown as Request;
const order = { id: "o1", number: "NRV-1001" } as unknown as OrderDetail;

describe("the return pickup on a request", () => {
  beforeEach(() => {
    book.mockReset();
    again.mockReset();
  });

  it("says who collects it and when, and asks to go on when Shiprocket gave no number yet", () => {
    expect(pickupText(pickup())).toBe("Delhivery collects it on 12 Dec 2026.");
    expect(pickupText(pickup(), "on_its_way")).toBe("Delhivery picked it up.");
    expect(pickupText(pickup({ courier: "" }), "arrived")).toBe("The courier picked it up.");
    expect(pickupText(pickup({ courier: "", pickup_on: "" }))).toBe("The courier collects it on a day not known yet.");
    expect(pickupText(pickup({ tracking: "" }))).toContain("Book again to go on.");
  });

  it("lets the people who pack book it with Shiprocket or type one booked by hand", () => {
    granted = ["orders.fulfil"];
    const onDone = vi.fn();
    render(<ReturnPickupPart order={order} request={request()} onDone={onDone} />);
    fireEvent.click(screen.getByRole("button", { name: "Book the return pickup" }));
    expect(book).toHaveBeenCalledWith({ id: "o1", number: "R-1001" }, expect.anything());
    // Booked, but Shiprocket did not book the pickup itself: the message says so instead of "booked".
    book.mock.calls[0][1].onSuccess(pickup({ pickup_on: "", pickup_error: "No courier was free." }));
    expect(onDone).toHaveBeenCalledWith(expect.stringContaining("the pickup itself was not"));
    expect(screen.getByRole("button", { name: "Booked by hand" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Ask for the pickup again" })).toBeNull();
  });

  it("offers a test order only the pickup booked by hand, and says why", () => {
    granted = ["orders.fulfil"];
    render(<ReturnPickupPart order={{ ...order, is_test: true }} request={request()} onDone={() => {}} />);
    expect(screen.queryByRole("button", { name: "Book the return pickup" })).toBeNull();
    expect(screen.getByText(/never goes to Shiprocket/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Booked by hand" })).toBeEnabled();
  });

  it("finishes a Shiprocket booking the store never heard of instead of offering a second pickup by hand", () => {
    granted = ["orders.fulfil"];
    render(<ReturnPickupPart order={order} request={request({ pickup: pickup() })} onDone={() => {}} />);
    expect(screen.getByRole("button", { name: "Book the return pickup" })).toBeEnabled();
    expect(screen.queryByRole("button", { name: "Booked by hand" })).toBeNull();
  });

  it("tells everyone else who books it, with no buttons", () => {
    granted = [];
    render(<ReturnPickupPart order={order} request={request()} onDone={() => {}} />);
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.getByText("Only owners, admins and operations book a return pickup.")).toBeInTheDocument();
  });

  it("shows a booked pickup and offers to ask again only when the pickup itself was not booked", () => {
    granted = ["orders.fulfil"];
    const failed = pickup({ pickup_on: "", pickup_error: "Shiprocket did not book the pickup." });
    const { rerender } = render(<ReturnPickupPart order={order} request={request({ state: "pickup_booked", pickup: failed })} onDone={() => {}} />);
    expect(screen.getByRole("alert")).toHaveTextContent("Shiprocket did not book the pickup.");
    expect(screen.getByText("SR123456789")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Ask for the pickup again" }));
    expect(again).toHaveBeenCalledWith({ id: "o1", number: "R-1001" }, expect.anything());

    rerender(<ReturnPickupPart order={order} request={request({ state: "on_its_way", pickup: pickup({ shiprocket: false, by: "" }) })} onDone={() => {}} />);
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.getByText(/booked by hand/)).toBeInTheDocument();
  });

  it("shows nothing once the request is past its pickup with none recorded", () => {
    granted = ["orders.fulfil"];
    const { container } = render(<ReturnPickupPart order={order} request={request({ state: "refused" })} onDone={() => {}} />);
    expect(container).toBeEmptyDOMElement();
  });
});
