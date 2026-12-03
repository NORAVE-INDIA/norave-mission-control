import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "../test/fixtures";
import { ProductsView } from "./products-view";

let granted: string[] = [];
let search = "";
const replace = vi.fn();
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace }), usePathname: () => "/products", useSearchParams: () => new URLSearchParams(search) }));

const ROW = { id: "p1", name: "Classic felt hat", slug: "classic-felt-hat", status: "draft", sub_brand_name: null, image_url: null, variant_count: 6, price_min_paise: 149900, price_max_paise: 189900, on_sale: true, available_total: 3, stock_state: "low", updated_at: "2026-11-12T09:35:00Z", deleted_at: null };
const NO_VARIANTS = { ...ROW, id: "p2", name: "Plain wallet", slug: "plain-wallet", variant_count: 0, price_min_paise: null, price_max_paise: null, on_sale: false, available_total: 0, stock_state: "no_variants" };
let asked: string[] = [];

function answer(items: unknown[], total = items.length) {
  vi.stubGlobal(
    "fetch",
    vi.fn((url: string) => {
      asked.push(String(url));
      const body = String(url).includes("/v1/products") ? { items, total, page: 1, size: 20 } : { items: [] };
      return Promise.resolve(new Response(JSON.stringify(body), { status: 200 }));
    }),
  );
}

function show() {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <ProductsView />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  granted = ["catalog.view"];
  search = "";
  asked = [];
  replace.mockClear();
});
afterEach(() => vi.unstubAllGlobals());

describe("ProductsView", () => {
  it("shows price ranges, Sale, No price yet, and the stock words with how many are left", async () => {
    answer([ROW, NO_VARIANTS]);
    show();
    expect(await screen.findAllByText("₹1,499 to ₹1,899")).not.toHaveLength(0);
    expect(screen.getAllByText("Sale").length).toBeGreaterThan(0);
    expect(screen.getAllByText("No price yet").length).toBeGreaterThan(0);
    expect(screen.getAllByText("Low stock").length).toBeGreaterThan(0);
    expect(screen.getAllByText("3 left").length).toBeGreaterThan(0);
    expect(screen.getAllByText("No variants").length).toBeGreaterThan(0);
    expect(screen.getAllByText("Draft").length).toBeGreaterThan(0);
  });

  it("reads page, size, search, filters and sort from the address and sends them to the server", async () => {
    search = "page=2&size=50&q=hat&stock=low&sort=stock";
    answer([ROW], 120);
    show();
    await screen.findAllByText("Classic felt hat");
    const url = asked.find((u) => u.includes("/v1/products?")) ?? "";
    expect(url).toContain("page=2");
    expect(url).toContain("size=50");
    expect(url).toContain("q=hat");
    expect(url).toContain("stock=low");
    expect(url).toContain("sort=stock");
    expect(screen.getByLabelText("Search products by name, web address, SKU or barcode")).toHaveValue("hat");
  });

  it("changing the stock filter writes it to the address and goes back to page one", async () => {
    search = "page=3";
    answer([ROW], 100);
    const user = userEvent.setup();
    show();
    await screen.findAllByText("Classic felt hat");
    await user.click(screen.getByRole("combobox", { name: "Filter by stock" }));
    await user.click(await screen.findByRole("option", { name: "No stock" }));
    await waitFor(() => expect(replace).toHaveBeenCalledWith("/products?stock=none", { scroll: false }));
  });

  it("an empty catalog: owners are invited to add the first product, viewers are told to ask", async () => {
    answer([]);
    granted = ["catalog.view", "catalog.manage"];
    show();
    expect(await screen.findByText("No products yet")).toBeInTheDocument();
    expect(screen.getAllByRole("button", { name: "New product" }).length).toBeGreaterThan(0);
  });

  it("a viewer sees no New product button and the ask message", async () => {
    answer([]);
    show();
    expect(await screen.findByText("Ask an owner or admin to add the first product.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "New product" })).not.toBeInTheDocument();
  });

  it("a search with no match offers Clear filters", async () => {
    search = "q=zzz";
    answer([]);
    const user = userEvent.setup();
    show();
    expect(await screen.findByText("No products match")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Clear filters" }));
    expect(replace).toHaveBeenCalledWith("/products", { scroll: false });
  });

  it("an error shows the message with Try again", async () => {
    vi.stubGlobal("fetch", vi.fn(() => Promise.resolve(new Response(JSON.stringify({ error: { code: "INTERNAL", message: "Something broke." } }), { status: 500 }))));
    show();
    expect(await screen.findByText("The products did not load")).toBeInTheDocument();
    expect(screen.getByText("Something broke.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
  });

  it("trash rows offer Restore to people who can manage", async () => {
    search = "view=trash";
    answer([{ ...ROW, deleted_at: "2026-11-10T09:35:00Z" }]);
    granted = ["catalog.view", "catalog.manage"];
    show();
    expect((await screen.findAllByRole("button", { name: "Restore" })).length).toBeGreaterThan(0);
  });

  it("has the five status tabs, and Published writes status=active to the address", async () => {
    answer([ROW]);
    show();
    await screen.findAllByText("Classic felt hat");
    for (const name of ["All", "Draft", "Published", "Archived", "Trash"]) expect(screen.getByRole("tab", { name })).toBeInTheDocument();
    await userEvent.setup().click(screen.getByRole("tab", { name: "Published" }));
    expect(replace).toHaveBeenCalledWith("/products?status=active", { scroll: false });
  });

  it("asks the server for the status in the address", async () => {
    search = "status=archived";
    answer([]);
    show();
    await waitFor(() => expect(asked.some((u) => u.includes("status=archived"))).toBe(true));
  });

  it("marks a live product with changes waiting, in words", async () => {
    answer([{ ...ROW, status: "active", has_unpublished_changes: true }, { ...NO_VARIANTS, status: "active" }]);
    show();
    expect((await screen.findAllByText("Published with changes")).length).toBeGreaterThan(0);
    expect(screen.getAllByText("Has changes").length).toBeGreaterThan(0);
    expect(screen.getAllByText("Published").length).toBeGreaterThan(0);
  });
});
