import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

let allowed = true;
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => ({ can: () => allowed }) }));

import { BarcodesTile } from "./barcodes-tile";

let asked = 0;
function show(none: number) {
  asked = 0;
  vi.stubGlobal("fetch", () => {
    asked++;
    return Promise.resolve(new Response(JSON.stringify({ items: [], total: none, counts: { none, inhouse: 0, gs1: 0, replaced: 0 } }), { status: 200 }));
  });
  return render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <BarcodesTile />
    </QueryClientProvider>,
  );
}

afterEach(() => {
  vi.unstubAllGlobals();
  allowed = true;
});

describe("BarcodesTile", () => {
  it("shows the sizes without a barcode and opens them", async () => {
    show(38);
    const link = await screen.findByRole("link");
    expect(link).toHaveAttribute("href", "/barcodes?tab=none");
    expect(link).toHaveTextContent("38");
  });

  it("is gone once every size has a barcode", async () => {
    const { container } = show(0);
    await waitFor(() => expect(asked).toBe(1));
    // Let the answer be read before checking nothing is drawn.
    await new Promise((r) => setTimeout(r, 20));
    expect(container).toBeEmptyDOMElement();
  });

  it("is gone for a role that does not see products, and never asks", async () => {
    allowed = false;
    const { container } = show(5);
    await new Promise((r) => setTimeout(r, 20));
    expect(container).toBeEmptyDOMElement();
    expect(asked).toBe(0);
  });
});
