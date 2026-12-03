import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { variant } from "../test/fixtures";
import { PrintLabelsDialog } from "./print-labels-dialog";

// Each test starts on a fresh device: the dialog remembers the sheet and layout last printed.
afterEach(() => {
  vi.unstubAllGlobals();
  localStorage.clear();
});

const priced = { mrp_paise: 179900, price_paise: 149900, kind: "regular" as const, starts_at: "2026-12-01T00:00:00Z" };

function show(variants: ReturnType<typeof variant>[]) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false } } })}>
      <PrintLabelsDialog productId="p1" productName="Ranch Hat" variants={variants} open onClose={() => {}} />
    </QueryClientProvider>,
  );
}

describe("PrintLabelsDialog", () => {
  it("sends the sheet, what each sticker shows, the stickers to skip and each size's copies", async () => {
    const user = userEvent.setup();
    const fetchMock = vi.fn<(url: string, init: RequestInit) => Promise<Response>>(() =>
      Promise.resolve(new Response(new Blob(["%PDF"]), { status: 200, headers: { "Content-Disposition": 'attachment; filename="Labels-ranch-hat.pdf"' } })),
    );
    vi.stubGlobal("fetch", fetchMock);
    vi.stubGlobal("URL", Object.assign(URL, { createObjectURL: () => "blob:x", revokeObjectURL: () => {} }));
    show([
      variant({ id: "m", size: "M", stock_on_hand: 3, barcode: { code: "4006381333931", kind: "gs1" }, price: priced }),
      variant({ id: "l", size: "L", stock_on_hand: 0, barcode: { code: "2000000000015", kind: "inhouse" }, price: priced }),
      variant({ id: "s", size: "S", barcode: null }),
    ]);
    expect(screen.getByText(/S Tan has no barcode yet/)).toBeInTheDocument();
    await user.click(screen.getByRole("radio", { name: /Barcode and SKU/ }));
    const start = screen.getByLabelText("Start at sticker");
    await user.clear(start);
    await user.type(start, "8");
    await user.click(screen.getByRole("button", { name: "Print labels" }));
    await waitFor(() => expect(fetchMock).toHaveBeenCalled());
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toContain("/v1/products/p1/labels");
    expect(init.method).toBe("POST");
    expect(JSON.parse(String(init.body))).toEqual({
      sheet: "a4",
      show: "code",
      skip: 7,
      sizes: [
        { variant_id: "m", copies: 3 },
        { variant_id: "l", copies: 1 },
      ],
    });
  });

  it("opens on the sheet and layout this device printed last", () => {
    localStorage.setItem("norave.labels.choice", JSON.stringify({ sheet: "roll", show: "bars" }));
    show([variant({ id: "m", size: "M", stock_on_hand: 1, barcode: { code: "4006381333931", kind: "gs1" }, price: priced })]);
    expect(screen.getByRole("radio", { name: /label printer/i })).toHaveAttribute("aria-checked", "true");
    expect(screen.getByRole("radio", { name: /Barcode only/ })).toHaveAttribute("aria-checked", "true");
  });

  it("names a size without an MRP before printing the full label, and lets the barcode and SKU print", async () => {
    const user = userEvent.setup();
    show([variant({ id: "m", size: "M", barcode: { code: "4006381333931", kind: "gs1" }, price: null })]);
    expect(screen.getByText(/M Tan has no MRP yet/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Print labels" })).toBeDisabled();
    await user.click(screen.getByRole("radio", { name: /Barcode and SKU/ }));
    expect(screen.queryByText(/has no MRP yet/)).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Print labels" })).toBeEnabled();
  });
});
