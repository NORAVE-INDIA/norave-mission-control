import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { product } from "../test/fixtures";
import { PriceDialog } from "./price-dialog";

afterEach(() => vi.unstubAllGlobals());

function show(kind: "regular" | "sale", p = product({ gst_rate_percent: 5, gst_over_rate_percent: 18, gst_band_limit_paise: 250000 })) {
  const onClose = vi.fn();
  const onDone = vi.fn();
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false } } })}>
      <PriceDialog product={p} kind={kind} onClose={onClose} onDone={onDone} />
    </QueryClientProvider>,
  );
  return { onClose, onDone };
}

describe("PriceDialog", () => {
  it("says at once when the price is above the MRP, and when it has more than two decimals", async () => {
    const user = userEvent.setup();
    show("regular");
    await user.type(screen.getByLabelText("Price"), "2000");
    await user.type(screen.getByLabelText("MRP"), "1500");
    expect(screen.getAllByRole("alert").some((a) => a.textContent === "The price cannot be above the MRP.")).toBe(true);
    await user.clear(screen.getByLabelText("Price"));
    await user.type(screen.getByLabelText("Price"), "12.345");
    expect(screen.getAllByRole("alert").some((a) => /at most two decimals/.test(a.textContent ?? ""))).toBe(true);
  });

  it("warns near the GST band edge, ₹2,625 to ₹2,950", async () => {
    const user = userEvent.setup();
    show("regular");
    await user.type(screen.getByLabelText("Price"), "2700");
    expect(screen.getByText(/where the GST rate changes/)).toBeInTheDocument();
  });

  it("a sale shows the discount against the regular price and refuses a price at or above it", async () => {
    const user = userEvent.setup();
    show("sale", product({ variants: [product().variants[0]] }));
    await user.type(screen.getByLabelText("Sale price"), "1199");
    expect(screen.getByText(/Compared with the regular price of ₹1,499\. That is 20% off\./)).toBeInTheDocument();
    await user.clear(screen.getByLabelText("Sale price"));
    await user.type(screen.getByLabelText("Sale price"), "1499");
    expect(screen.getByText("The sale price must be below the regular price.")).toBeInTheDocument();
  });

  it("says every schedule takes effect when published", () => {
    show("regular");
    expect(screen.getByText("Takes effect when you publish.")).toBeInTheDocument();
  });

  it("sends one request with an Idempotency-Key, and a double click makes only one", async () => {
    const user = userEvent.setup();
    const fetchMock = vi.fn(() => new Promise<Response>((resolve) => setTimeout(() => resolve(new Response(JSON.stringify({ created: [{}, {}] }), { status: 201 })), 30)));
    vi.stubGlobal("fetch", fetchMock);
    const { onDone, onClose } = show("regular");
    await user.type(screen.getByLabelText("Price"), "1499");
    await user.type(screen.getByLabelText("MRP"), "1799");
    const save = screen.getByRole("button", { name: "Set price" });
    await user.dblClick(save);
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toContain("/v1/products/p1/prices");
    expect((init.headers as Record<string, string>)["Idempotency-Key"]).toMatch(/^[0-9a-f-]{36}$/);
    expect(JSON.parse(String(init.body))).toMatchObject({ kind: "regular", price_paise: 149900, mrp_paise: 179900, starts_at: null, variant_ids: ["v1", "v2"] });
    expect(onDone).toHaveBeenCalledWith(expect.stringContaining("Price set for 2 variants"));
  });

  it("says a price that starts now on a live product is live now, not switched on later", async () => {
    const user = userEvent.setup();
    vi.stubGlobal("fetch", vi.fn(() => Promise.resolve(new Response(JSON.stringify({ created: [{}] }), { status: 201 }))));
    const { onDone } = show("regular", product({ status: "active", gst_rate_percent: 5, gst_over_rate_percent: 18, gst_band_limit_paise: 250000 }));
    await user.type(screen.getByLabelText("Price"), "1499");
    await user.type(screen.getByLabelText("MRP"), "1799");
    await user.click(screen.getByRole("button", { name: "Set price" }));
    await waitFor(() => expect(onDone).toHaveBeenCalledWith(expect.stringContaining("Live on the store now.")));
  });

  it("a changed price after a refusal sends a new Idempotency-Key", async () => {
    const user = userEvent.setup();
    const refuse = () => Promise.resolve(new Response(JSON.stringify({ error: { code: "PRICE_TOO_HIGH", message: "Too high." } }), { status: 422 }));
    const fetchMock = vi.fn(refuse);
    vi.stubGlobal("fetch", fetchMock);
    show("regular");
    await user.type(screen.getByLabelText("Price"), "1499");
    await user.type(screen.getByLabelText("MRP"), "1799");
    await user.click(screen.getByRole("button", { name: "Set price" }));
    await screen.findByText("Too high.");
    await user.click(screen.getByRole("button", { name: "Set price" }));
    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2));
    await user.clear(screen.getByLabelText("Price"));
    await user.type(screen.getByLabelText("Price"), "1599");
    await user.click(screen.getByRole("button", { name: "Set price" }));
    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(3));
    const keys = fetchMock.mock.calls.map((c) => ((c as unknown as [string, RequestInit])[1].headers as Record<string, string>)["Idempotency-Key"]);
    expect(keys[0]).toBe(keys[1]);
    expect(keys[2]).not.toBe(keys[1]);
  });

  it("puts a server refusal on the price field", async () => {
    const user = userEvent.setup();
    vi.stubGlobal("fetch", vi.fn(() => Promise.resolve(new Response(JSON.stringify({ error: { code: "PRICE_TOO_HIGH", message: "The most is ₹10,00,000." } }), { status: 422 }))));
    show("regular");
    await user.type(screen.getByLabelText("Price"), "1499");
    await user.type(screen.getByLabelText("MRP"), "1799");
    await user.click(screen.getByRole("button", { name: "Set price" }));
    expect(await screen.findByText("The most is ₹10,00,000.")).toBeInTheDocument();
    expect(screen.getByLabelText("Price")).toBeInvalid();
  });
});
