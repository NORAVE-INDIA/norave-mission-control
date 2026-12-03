import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { variant } from "../test/fixtures";
import { StockAdjuster } from "./stock-adjuster";

afterEach(() => vi.unstubAllGlobals());

function show(v = variant({ stock_on_hand: 5, available: 5, stock_state: "ok" })) {
  const onClose = vi.fn();
  const onDone = vi.fn();
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false } } })}>
      <StockAdjuster productId="p1" variant={v} onClose={onClose} onDone={onDone} />
    </QueryClientProvider>,
  );
  return { onClose, onDone };
}

const OK = { stock_on_hand: 25, delta: 20, reserved: 0, available: 25, stock_state: "ok" };

describe("StockAdjuster", () => {
  it("shows the result as you type", async () => {
    const user = userEvent.setup();
    show();
    await user.type(screen.getByLabelText("Quantity"), "20");
    expect(screen.getByText("Stock will be 25 (was 5)")).toBeInTheDocument();
  });

  it("keeps what is on hand in view, and the quick amounts and steppers add to the quantity", async () => {
    const user = userEvent.setup();
    show();
    expect(screen.getByText("On hand now")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "+10" }));
    await user.click(screen.getByRole("button", { name: "One more" }));
    expect(screen.getByLabelText("Quantity")).toHaveValue("11");
    expect(screen.getByText("Stock will be 16 (was 5)")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "One less" }));
    expect(screen.getByLabelText("Quantity")).toHaveValue("10");
  });

  it("offers the reason only when adding, and closes on Cancel or Esc", async () => {
    const user = userEvent.setup();
    const { onClose } = show();
    expect(screen.getByRole("radio", { name: "Restock" })).toBeChecked();
    await user.click(screen.getByRole("radio", { name: "Remove" }));
    expect(screen.queryByRole("radiogroup", { name: "Reason" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "+10" })).toBeInTheDocument();
    await user.click(screen.getByRole("radio", { name: "Set exact number" }));
    expect(screen.queryByRole("button", { name: "+10" })).not.toBeInTheDocument();
    await user.keyboard("{Escape}");
    expect(onClose).toHaveBeenCalledTimes(1);
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    expect(onClose).toHaveBeenCalledTimes(2);
  });

  it("warns when removing more than is in stock", async () => {
    const user = userEvent.setup();
    show();
    await user.click(screen.getByRole("radio", { name: "Remove" }));
    await user.type(screen.getByLabelText("Quantity"), "9");
    expect(screen.getByText(/You cannot remove more than is in stock/)).toBeInTheDocument();
  });

  it("pre fills Opening stock when there is none, and does not ask for a note for Add with Restock", async () => {
    show(variant({ stock_on_hand: 0, available: 0, stock_state: "none" }));
    expect(screen.getByLabelText(/Note/)).toHaveValue("Opening stock");
    expect(screen.getByText("Note (optional)")).toBeInTheDocument();
  });

  it("asks for a note when removing", async () => {
    const user = userEvent.setup();
    show();
    await user.click(screen.getByRole("radio", { name: "Remove" }));
    await user.type(screen.getByLabelText("Quantity"), "1");
    await user.click(screen.getByRole("button", { name: "Save stock" }));
    expect(await screen.findByText("Say why, in at least 3 letters.")).toBeInTheDocument();
  });

  it("a lost connection says nothing changed, and the retry sends the same Idempotency-Key", async () => {
    const user = userEvent.setup();
    const fetchMock = vi.fn().mockRejectedValueOnce(new TypeError("offline")).mockResolvedValueOnce(new Response(JSON.stringify(OK), { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);
    const { onDone, onClose } = show();
    await user.type(screen.getByLabelText("Quantity"), "20");
    await user.click(screen.getByRole("button", { name: "Save stock" }));
    expect(await screen.findByText(/Nothing was changed/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Save stock" }));
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    const keys = fetchMock.mock.calls.map((c) => ((c[1] as RequestInit).headers as Record<string, string>)["Idempotency-Key"]);
    expect(keys).toHaveLength(2);
    expect(keys[0]).toBe(keys[1]);
    expect(JSON.parse(String((fetchMock.mock.calls[1][1] as RequestInit).body))).toEqual({ mode: "add", quantity: 20, reason: "restock" });
    expect(onDone).toHaveBeenCalledWith("Stock for M Tan is now 25.");
  });

  it("a changed quantity after a failed try sends a new Idempotency-Key", async () => {
    const user = userEvent.setup();
    const fetchMock = vi.fn().mockRejectedValueOnce(new TypeError("offline")).mockResolvedValueOnce(new Response(JSON.stringify(OK), { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);
    const { onClose } = show();
    await user.type(screen.getByLabelText("Quantity"), "20");
    await user.click(screen.getByRole("button", { name: "Save stock" }));
    expect(await screen.findByText(/Nothing was changed/)).toBeInTheDocument();
    await user.clear(screen.getByLabelText("Quantity"));
    await user.type(screen.getByLabelText("Quantity"), "30");
    await user.click(screen.getByRole("button", { name: "Save stock" }));
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    const keys = fetchMock.mock.calls.map((c) => ((c[1] as RequestInit).headers as Record<string, string>)["Idempotency-Key"]);
    expect(keys[0]).not.toBe(keys[1]);
  });

  it("puts the in-carts message on the quantity", async () => {
    const user = userEvent.setup();
    vi.stubGlobal("fetch", vi.fn(() => Promise.resolve(new Response(JSON.stringify({ error: { code: "BELOW_RESERVED", message: "2 units are in customers' carts right now. Wait for them or set a higher number." } }), { status: 422 }))));
    show();
    await user.click(screen.getByRole("radio", { name: "Set exact number" }));
    await user.type(screen.getByLabelText("New stock number"), "1");
    await user.type(screen.getByLabelText(/Note/), "Counted");
    await user.click(screen.getByRole("button", { name: "Save stock" }));
    expect(await screen.findByText(/2 units are in customers' carts/)).toBeInTheDocument();
    expect(screen.getByLabelText("New stock number")).toBeInvalid();
  });
});
