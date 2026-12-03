import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { TrackingBack } from "./tracking-back";

type Done<T> = { onSuccess: (out: T) => void };
const match = vi.fn((_text: string, opts: Done<unknown>) =>
  opts.onSuccess({
    orders: [
      { number: "NRV-1001", id: "o1", version: 4, tracking: "SR123456", ok: true },
      { number: "NRV-1002", tracking: "SR999999", ok: false, message: "Not waiting in Packed." },
    ],
  }),
);
const print = vi.fn();
const dispatch = vi.fn(async () => ({ orders: [{ id: "o1", dispatched: true }] }));
vi.mock("../api/hooks", () => ({
  useMatchTracking: () => ({ mutate: match, isPending: false, error: null }),
  useDispatchMany: () => ({ mutateAsync: dispatch, isPending: false, error: null }),
  usePrintTogether: () => ({ mutate: print, isPending: false, error: null }),
}));

describe("tracking numbers back (13b-4c)", () => {
  it("matches the pasted lines, names the ones that cannot go, then dispatches only the matched ones", async () => {
    const user = userEvent.setup({ delay: null });
    render(<TrackingBack />);
    await user.click(screen.getByRole("button", { name: "Tracking numbers from Shiprocket" }));
    expect(screen.getByRole("button", { name: "Match" })).toBeDisabled();
    await user.type(screen.getByLabelText("Order numbers and tracking numbers"), "NRV-1001 SR123456");
    await user.click(screen.getByRole("button", { name: "Match" }));
    expect(screen.getByText("SR123456")).toBeInTheDocument();
    expect(screen.getByText("Not waiting in Packed.")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Dispatch 1 order" }));
    expect(dispatch).toHaveBeenCalledWith([{ id: "o1", version: 4, tracking: "SR123456" }]);
    expect(await screen.findByText(/1 order dispatched with Shiprocket/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Print the handover list" }));
    expect(print).toHaveBeenCalledWith({ what: "handover", ids: ["o1"] });
  });
});
