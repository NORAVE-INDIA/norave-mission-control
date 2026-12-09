import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import type { OrderRow } from "../api/schemas";
import { BookOutcome, BookTogether } from "./book-together";

const mutate = vi.fn();
vi.mock("../api/hooks", () => ({
  useBookMany: () => ({ mutate, isPending: false, error: null }),
  usePrintTogether: () => ({ mutate: vi.fn(), isPending: false, error: null }),
  useShiprocketFile: () => ({ mutate: vi.fn(), isPending: false, error: null }),
}));

const row = (id: string, number: string, version: number) => ({ id, number, version, shopper: "Asha", pieces: 1 }) as OrderRow;
const orders = [row("o1", "NRV-1001", 3), row("o2", "NRV-1002", 5), row("o3", "NRV-1003", 2)];

describe("booking together (5a3)", () => {
  it("says what booking costs, lists the orders and sends each with its version", async () => {
    render(<BookTogether orders={orders} onClose={() => {}} onDone={() => {}} />);
    expect(screen.getByText(/comes out of the Shiprocket wallet/)).toBeInTheDocument();
    expect(screen.getByRole("list", { name: "Orders to book" })).toHaveTextContent("NRV-1002");
    await userEvent.click(screen.getByRole("button", { name: "Book 3 orders" }));
    expect(mutate.mock.calls[0][0].orders).toEqual([
      { id: "o1", version: 3 },
      { id: "o2", version: 5 },
      { id: "o3", version: 2 },
    ]);
  });

  it("names each refused order with why, and opens it", async () => {
    const onOpen = vi.fn();
    render(
      <BookOutcome
        out={{ orders, left: [], stopped: "", results: [
          { id: "o1", booked: true },
          { id: "o2", booked: false, code: "NO_BOX", message: "NRV-1002 was packed without its box." },
          { id: "o3", booked: true },
        ] }}
        onOpen={onOpen}
        onClose={() => {}}
      />,
    );
    expect(screen.getByRole("heading")).toHaveTextContent("2 orders booked, 1 not booked");
    // The reason names the order, so the number is said once and is the link.
    expect(screen.getByRole("list", { name: "Not booked" })).toHaveTextContent(/^NRV-1002 was packed without its box\.$/);
    await userEvent.click(screen.getByRole("button", { name: "NRV-1002" }));
    expect(onOpen).toHaveBeenCalledWith("o2");
    expect(screen.getByText(/each shopper is emailed the tracking/)).toBeInTheDocument();
  });

  it("says a stop once, with how many wait in Packed", () => {
    const stop = "The Shiprocket wallet is too low. Add money in Shiprocket, then book the rest.";
    render(
      <BookOutcome
        out={{ orders, left: ["o3"], stopped: stop, results: [
          { id: "o1", booked: true },
          { id: "o2", booked: false, code: "WALLET_LOW", message: stop },
        ] }}
        onOpen={() => {}}
        onClose={() => {}}
      />,
    );
    expect(screen.getByRole("heading")).toHaveTextContent("1 order booked, 2 not booked");
    expect(screen.queryByRole("list", { name: "Not booked" })).not.toBeInTheDocument();
    expect(screen.getByRole("alert")).toHaveTextContent(`${stop} 2 orders wait in Packed.`);
  });

  it("says when there was not time to reach every order", () => {
    render(<BookOutcome out={{ orders, left: ["o2", "o3"], stopped: "", results: [{ id: "o1", booked: true }] }} onOpen={() => {}} onClose={() => {}} />);
    expect(screen.getByRole("alert")).toHaveTextContent("There was not time to book every order. 2 orders wait in Packed");
  });

  it("says plainly when nothing was booked", () => {
    render(<BookOutcome out={{ orders, left: [], stopped: "", results: [{ id: "o1", booked: false, message: "NRV-1001 is a test order." }] }} onOpen={() => {}} onClose={() => {}} />);
    expect(screen.getByRole("heading")).toHaveTextContent(/^1 order not booked$/);
    expect(screen.getByText("Nothing was booked.")).toBeInTheDocument();
  });
});
