import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import type { OrderRow } from "../api/schemas";
import { PackOutcome, PackTogether, ShipChosen } from "./pack-together";

const mutate = vi.fn();
const print = vi.fn();
const ship = vi.fn();
vi.mock("../api/hooks", () => ({
  usePackMany: () => ({ mutate, isPending: false }),
  usePrintTogether: () => ({ mutate: print, isPending: false, error: null }),
  useShiprocketFile: () => ({ mutate: ship, isPending: false, error: null }),
}));

const row = (id: string, number: string, version: number) =>
  ({ id, number, version, shopper: "Asha", pieces: 2 }) as OrderRow;
const orders = [row("o1", "NRV-1001", 3), row("o2", "NRV-1002", 5)];

describe("packing together (13b-4)", () => {
  it("names the gifts among the chosen, so no prices go in their boxes (U7)", () => {
    const { unmount } = render(<PackTogether orders={[{ ...orders[0], gift: true }, orders[1]]} onClose={() => {}} onDone={() => {}} />);
    expect(screen.getByText(/One is a gift: no prices go in its box/)).toBeInTheDocument();
    expect(screen.getByRole("checkbox", { name: /NRV-1001\s*Gift/ })).toBeInTheDocument();
    unmount();
    render(<PackTogether orders={orders} onClose={() => {}} onDone={() => {}} />);
    expect(screen.queryByText(/a gift/)).toBeNull();
  });

  it("opens Mark packed only once every order is ticked and the box is given, then sends each with its version", async () => {
    const user = userEvent.setup({ delay: null });
    render(
      <PackTogether orders={orders} onClose={() => {}} onDone={() => {}} />,
    );
    const submit = screen.getByRole("button", { name: "Mark 2 packed" });
    expect(submit).toBeDisabled();
    await user.click(screen.getByRole("checkbox", { name: /NRV-1001/ }));
    await user.click(screen.getByRole("checkbox", { name: /NRV-1002/ }));
    expect(submit).toBeDisabled();
    for (const [label, value] of [
      [/Weight/, "450"],
      [/Length/, "30"],
      [/Width/, "20"],
      [/Height/, "8"],
    ] as const) {
      await user.type(screen.getByLabelText(label), value);
    }
    expect(submit).toBeEnabled();
    await user.click(submit);
    expect(mutate).toHaveBeenCalledWith(
      {
        orders: [
          { id: "o1", version: 3 },
          { id: "o2", version: 5 },
        ],
        box: { weight_g: 450, length_cm: 30, width_cm: 20, height_cm: 8 },
      },
      expect.anything(),
    );
  });

  it("says how many were packed and names each one refused with why, to open it", async () => {
    const onOpen = vi.fn();
    render(
      <PackOutcome
        results={[
          { id: "o1", packed: true, version: 4 },
          {
            id: "o2",
            packed: false,
            code: "ON_HOLD",
            message: "This order is on hold.",
          },
        ]}
        orders={orders}
        onOpen={onOpen}
        onClose={() => {}}
      />,
    );
    expect(
      screen.getByText("1 order packed, 1 not packed"),
    ).toBeInTheDocument();
    expect(screen.getByText("This order is on hold.")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "NRV-1002" }));
    expect(onOpen).toHaveBeenCalledWith("o2");
    // The papers print for the packed orders only.
    await userEvent.click(
      screen.getByRole("button", { name: "Print the invoices" }),
    );
    expect(print).toHaveBeenCalledWith({ what: "invoices", ids: ["o1"] });
    await userEvent.click(
      screen.getByRole("button", { name: "Labels on the label printer" }),
    );
    expect(print).toHaveBeenCalledWith({ what: "4x6", ids: ["o1"] });
  });

  // 13b-4b: in Packed, the chosen orders download as Shiprocket's file, only for people who may see addresses.
  it("downloads the chosen packed orders for Shiprocket, and tells those who may not see addresses why", async () => {
    const onBook = vi.fn();
    const { rerender } = render(<ShipChosen ids={["o1", "o2"]} canContact onBook={onBook} />);
    await userEvent.click(screen.getByRole("button", { name: "Download for Shiprocket" }));
    expect(ship).toHaveBeenCalledWith(["o1", "o2"]);
    await userEvent.click(screen.getByRole("button", { name: "Book with Shiprocket" }));
    expect(onBook).toHaveBeenCalledOnce();
    rerender(<ShipChosen ids={["o1"]} canContact={false} onBook={onBook} />);
    expect(screen.getByRole("button", { name: "Download for Shiprocket" })).toBeDisabled();
    expect(screen.getByText(/only people who may see them download it/)).toBeInTheDocument();
  });
});
