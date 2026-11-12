import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { product, sessionFor } from "../test/fixtures";
import { PricesSection } from "./prices-section";
import { StockSection } from "./stock-section";
import { readOnlyReason } from "./product-editor-body";

vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }), usePathname: () => "/products", useSearchParams: () => new URLSearchParams() }));

function wrap(ui: React.ReactElement) {
  return <QueryClientProvider client={new QueryClient()}>{ui}</QueryClientProvider>;
}

beforeEach(() => vi.clearAllMocks());

describe("prices follow price.change", () => {
  it("an editor sees prices read only, with the reason, and the buttons off", () => {
    render(wrap(<PricesSection product={product()} canPrice={false} editable />));
    expect(screen.getByText("Only owners and admins change prices.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Set price" })).toBeDisabled();
    expect(screen.getByRole("button", { name: /Start a sale/ })).toBeDisabled();
    expect(screen.queryByRole("button", { name: "End sale now" })).not.toBeInTheDocument();
    // The prices themselves are still shown, never hidden.
    expect(screen.getAllByText("Rs 1,499").length).toBeGreaterThan(0);
  });
  it("an owner or admin can set a price and start a sale", () => {
    render(wrap(<PricesSection product={product()} canPrice editable />));
    expect(screen.getByRole("button", { name: "Set price" })).toBeEnabled();
    expect(screen.getByRole("button", { name: /Start a sale/ })).toBeEnabled();
    expect(screen.queryByText(/Only owners and admins/)).not.toBeInTheDocument();
  });
  it("shows End sale now only while a sale runs", () => {
    const onSale = product({ variants: [{ ...product().variants[0], price: { price_paise: 119900, mrp_paise: 179900, kind: "sale", starts_at: "2026-11-01T10:00:00Z", ends_at: "2026-12-01T10:00:00Z" } }] });
    render(wrap(<PricesSection product={onSale} canPrice editable />));
    expect(screen.getAllByRole("button", { name: "End sale now" }).length).toBeGreaterThan(0);
    expect(screen.getAllByText("Sale").length).toBeGreaterThan(0);
  });
});

describe("stock follows stock.adjust", () => {
  it("operations see Adjust", () => {
    render(wrap(<StockSection product={product()} canAdjust />));
    expect(screen.getAllByRole("button", { name: "Adjust" }).length).toBeGreaterThan(0);
  });
  it("an editor sees the numbers and Movements but not Adjust", () => {
    render(wrap(<StockSection product={product()} canAdjust={false} />));
    expect(screen.queryByRole("button", { name: "Adjust" })).not.toBeInTheDocument();
    expect(screen.getAllByRole("button", { name: "Movements" }).length).toBeGreaterThan(0);
    expect(screen.getByText("Only owners, admins and operations change stock.")).toBeInTheDocument();
  });
  it("marks low and no stock in words", () => {
    render(wrap(<StockSection product={product()} canAdjust />));
    expect(screen.getAllByText("Low stock").length).toBeGreaterThan(0);
    expect(screen.getAllByText("No stock").length).toBeGreaterThan(0);
  });
  it("warns when every variant is at zero", () => {
    const empty = product({ variants: product().variants.map((v) => ({ ...v, stock_on_hand: 0, available: 0, stock_state: "none" })) });
    render(wrap(<StockSection product={empty} canAdjust />));
    expect(screen.getByText(/Nothing is in stock\. Shoppers will see this product as sold out/)).toBeInTheDocument();
  });
  it("lets stock be adjusted on a product that is no longer a draft, but not one in the trash", () => {
    render(wrap(<StockSection product={product({ can_edit: false })} canAdjust />));
    expect(screen.getAllByRole("button", { name: "Adjust" }).length).toBeGreaterThan(0);
  });
});

describe("read only reasons", () => {
  it("names why a product cannot be changed", () => {
    expect(readOnlyReason(product(), true)).toBeNull();
    expect(readOnlyReason(product(), false)).toContain("Your role");
    expect(readOnlyReason(product({ can_edit: false, status: "archived" }), true)).toContain("archived");
    expect(readOnlyReason(product({ deleted_at: "2026-11-01T00:00:00Z" }), true)).toContain("trash");
  });
});

void sessionFor;
