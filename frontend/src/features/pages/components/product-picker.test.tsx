import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { ProductPicker } from "./product-picker";

vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => ({ can: () => true, user: null }) }));

const PRODUCTS = { items: [{ id: "x1", name: "Classic belt", slug: "classic-belt", status: "active", variant_count: 1, available_total: 3, stock_state: "ok", updated_at: "2026-11-01T10:00:00Z" }], total: 1, page: 1, size: 100 };
const reply = (url: string) => (url.includes("/v1/products") ? ([200, PRODUCTS] as [number, unknown]) : undefined);

function show(value: string) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <ProductPicker value={value} disabled={false} onChange={() => {}} />
    </QueryClientProvider>,
  );
}
afterEach(() => vi.unstubAllGlobals());

describe("the product picker", () => {
  it("says the products are loading, not that one must be chosen", () => {
    stubApi([() => new Promise(() => {})]);
    show("");
    expect(screen.getByRole("combobox")).toHaveTextContent("Loading products");
  });

  it("names a saved product that is not listed instead of showing a bare address", async () => {
    stubApi([reply]);
    show("cowboy-hat-brown");
    await waitFor(() => expect(screen.getByRole("combobox")).toBeEnabled());
    expect(screen.getByRole("combobox")).toHaveTextContent("Not in the list: cowboy-hat-brown");
  });
});
