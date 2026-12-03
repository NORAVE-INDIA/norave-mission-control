import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@/lib/api/client";

import type { BarcodeLookup } from "../api/schemas";
import { DEFAULT_FILTERS } from "../lib/product-filters";
import { ProductsToolbar } from "./products-toolbar";

const push = vi.fn();
const lookup = vi.fn<(code: string) => Promise<BarcodeLookup>>();
let scanned = "";
vi.mock("next/navigation", () => ({ useRouter: () => ({ push }) }));
vi.mock("../api/hooks", () => ({ useSubBrands: () => ({ data: { items: [] } }) }));
vi.mock("../api/collection-hooks", () => ({ useCollections: () => ({ data: { items: [] } }) }));
vi.mock("../lib/find-barcode", async (orig) => ({ ...(await orig<typeof import("../lib/find-barcode")>()), lookupBarcode: (c: string) => lookup(c) }));
vi.mock("@/components/shared/barcode-scanner", () => ({
  BarcodeScanner: ({ open, onRead }: { open: boolean; onRead: (c: string) => void }) =>
    open ? (
      <button type="button" onClick={() => onRead(scanned)}>
        Read
      </button>
    ) : null,
}));

const FOUND: BarcodeLookup = {
  code: "2000000000015", kind: "inhouse", status: "active", retired_at: null, replaced_by: null, variant_id: "v1", sku: "NRV-HAT-M",
  size: "M", colour: "", variant_status: "active", product_id: "p1", product_name: "Ranch Felt Cowboy Hat", product_deleted: false,
};

function show() {
  const onChange = vi.fn();
  render(<ProductsToolbar filters={DEFAULT_FILTERS} onChange={onChange} />);
  return { onChange, box: screen.getByRole("searchbox", { name: /barcode/ }) };
}

beforeEach(() => {
  push.mockReset();
  lookup.mockReset();
});

describe("Products search and barcodes", () => {
  it("a typed barcode opens its product, and is not searched as a name", async () => {
    const user = userEvent.setup();
    lookup.mockResolvedValue(FOUND);
    const { onChange, box } = show();
    await user.type(box, "2000000000015");
    await waitFor(() => expect(push).toHaveBeenCalledWith("/products/p1"));
    expect(onChange).not.toHaveBeenCalledWith({ q: "2000000000015" });
  });

  it("a typed number that is no one's barcode, or whose look up fails, is searched as usual", async () => {
    const user = userEvent.setup();
    lookup.mockRejectedValueOnce(new ApiError(404, "NOT_FOUND", "No size has this barcode yet."));
    const { onChange, box } = show();
    await user.type(box, "4006381333931");
    await waitFor(() => expect(onChange).toHaveBeenCalledWith({ q: "4006381333931" }));
    expect(push).not.toHaveBeenCalled();
  });

  it("a scan with no match says so plainly, and typing a name clears the line", async () => {
    const user = userEvent.setup();
    lookup.mockRejectedValue(new ApiError(404, "NOT_FOUND", "x"));
    scanned = "4006381333931";
    const { box } = show();
    await user.click(screen.getByRole("button", { name: "Find by scanning a barcode" }));
    await user.click(screen.getByRole("button", { name: "Read" }));
    expect(await screen.findByText("No size has this barcode yet.")).toBeInTheDocument();
    await user.type(box, "hat");
    await waitFor(() => expect(screen.queryByText("No size has this barcode yet.")).not.toBeInTheDocument());
  });

  it("a slow answer after the person moved on is dropped", async () => {
    const user = userEvent.setup();
    let answer: (b: BarcodeLookup) => void = () => {};
    lookup.mockReturnValue(new Promise((ok) => (answer = ok)));
    const { onChange, box } = show();
    await user.type(box, "2000000000015");
    await waitFor(() => expect(lookup).toHaveBeenCalled());
    await user.clear(box);
    await user.type(box, "belt");
    // The new search is committed (after the search box's short pause), and only then does the old answer arrive.
    await waitFor(() => expect(onChange).toHaveBeenCalledWith({ q: "belt" }));
    answer(FOUND);
    await new Promise((r) => setTimeout(r, 50));
    expect(push).not.toHaveBeenCalled();
  });
});
