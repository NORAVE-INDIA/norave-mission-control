import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { StockInDialog } from "./stock-in-dialog";

// The camera is not part of this test: the scanner shows its children, and codes are typed into the box.
vi.mock("@/components/shared/barcode-scanner", () => ({
  BarcodeScanner: ({ open, title, children }: { open: boolean; title: string; children: React.ReactNode }) =>
    open ? (
      <div role="dialog" aria-label={title}>
        {children}
      </div>
    ) : null,
}));
afterEach(() => vi.unstubAllGlobals());

const found = { code: "2000000000015", kind: "inhouse", status: "active", variant_id: "v1", sku: "CLB-32", size: "32", colour: "", variant_status: "active", product_id: "p1", product_name: "Classic Leather Belt", product_deleted: false };
const row = { variant_id: "v1", product_name: "Classic Leather Belt", size: "32", sku: "CLB-32", on_hand: 5, counted: 2, change: -3, reserved: 0 };

describe("Stock count", () => {
  it("compares the scanned pieces with stock, then applies the difference", async () => {
    const user = userEvent.setup();
    const onDone = vi.fn();
    const { calls } = stubApi([
      (url) => (url.includes("/v1/barcodes/") ? [200, found] : undefined),
      (url, init) => {
        if (!url.endsWith("/v1/stock/count") || init.method !== "POST") return undefined;
        const apply = JSON.parse(String(init.body)).apply;
        return [200, { rows: [row], not_scanned: [{ variant_id: "v2", product_name: "Classic Leather Belt", size: "34", sku: "CLB-34", on_hand: 4 }], applied: apply ? 1 : 0 }];
      },
    ]);
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { mutations: { retry: false } } })}>
        <StockInDialog mode="count" open onClose={() => {}} onDone={onDone} />
      </QueryClientProvider>,
    );
    const box = screen.getByLabelText("Type a barcode, or use a handheld scanner");
    for (let i = 0; i < 2; i++) {
      await user.type(box, "2000000000015");
      await user.click(screen.getByRole("button", { name: "Add" }));
      await screen.findByText(new RegExp(`${i + 1} counted`));
    }
    await user.click(screen.getByRole("button", { name: "Compare with stock" }));
    expect(await screen.findByText("5 to 2 (-3)")).toBeInTheDocument();
    const compare = calls.find((c) => c.url.endsWith("/v1/stock/count"));
    expect(JSON.parse(String(compare?.init.body))).toEqual({ items: [{ variant_id: "v1", counted: 2 }], apply: false });
    // A size with stock that was not scanned can be counted as none; the count is compared again.
    await user.click(screen.getByRole("button", { name: "Count as none" }));
    expect(await screen.findByText("Classic Leather Belt, 34: counted as none. Compare again.")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Compare with stock" }));
    await user.click(await screen.findByRole("button", { name: "Apply 1 change" }));
    await waitFor(() => expect(onDone).toHaveBeenCalledWith("Stock count saved: 1 size changed."));
    const applied = calls.filter((c) => c.url.endsWith("/v1/stock/count")).at(-1);
    expect(JSON.parse(String(applied?.init.body))).toEqual({
      items: [{ variant_id: "v1", counted: 2, on_hand: 5 }, { variant_id: "v2", counted: 0 }],
      apply: true,
    });
  });
});
