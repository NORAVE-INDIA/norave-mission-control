import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import { product, variant } from "../test/fixtures";
import { ProductGlance } from "./product-glance";

const price = (paise: number, kind = "regular") => ({ price_paise: paise, mrp_paise: paise, kind, starts_at: "2026-11-01T10:00:00Z" });

describe("ProductGlance", () => {
  it("adds up what can be sold, names the sizes running short and shows the price range", () => {
    render(
      <ProductGlance
        product={product({
          sell_state: "ready",
          variants: [
            variant({ id: "a", sku: "A", size: "S", colour: "", stock_on_hand: 6, reserved: 1, available: 5, stock_state: "ok", price: price(649900) }),
            variant({ id: "b", sku: "B", size: "M", colour: "", stock_on_hand: 1, available: 1, stock_state: "low", price: price(749900) }),
            variant({ id: "c", sku: "C", size: "L", colour: "", stock_on_hand: 0, available: 0, stock_state: "none", price: price(749900) }),
            variant({ id: "d", sku: "D", size: "XL", colour: "", status: "archived", stock_on_hand: 9, available: 9, stock_state: "ok" }),
          ],
        })}
      />,
    );
    expect(screen.getByRole("button", { name: /Price/ })).toHaveTextContent("₹6,499 to ₹7,499");
    // The archived size is left out of every count.
    expect(screen.getByRole("button", { name: /Available/ })).toHaveTextContent("6");
    expect(screen.getByText("1 low, 1 out of stock")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Variants/ })).toHaveTextContent("S, M, L");
    expect(screen.getByRole("button", { name: /Sold as/ })).toHaveTextContent("Ready to ship");
  });

  it("says when a size has no price before it says there is a sale, and when there is no price at all", () => {
    const { rerender } = render(<ProductGlance product={product({ variants: [variant({ id: "a", sku: "A", price: price(100000, "sale") }), variant({ id: "b", sku: "B", price: null })] })} />);
    expect(screen.getByText("1 without a price")).toBeInTheDocument();
    rerender(<ProductGlance product={product({ variants: [variant({ id: "a", sku: "A", price: null })] })} />);
    expect(screen.getByRole("button", { name: /Price/ })).toHaveTextContent("No price yet");
    expect(screen.getByText("Set one in Prices")).toBeInTheDocument();
  });

  it("opens Set price and each size's stock right on the tile for someone allowed, and only goes to the section for others", async () => {
    const user = userEvent.setup();
    const p = product({ variants: [variant({ id: "a", sku: "A", size: "S", colour: "", stock_on_hand: 4, available: 4, price: price(649900) }), variant({ id: "b", sku: "B", size: "M", colour: "", stock_on_hand: 2, available: 2, price: price(649900) })] });
    const { unmount } = render(
      <QueryClientProvider client={new QueryClient()}>
        <ProductGlance product={p} canPrice canStock />
      </QueryClientProvider>,
    );
    await user.click(screen.getByRole("button", { name: /Available/ }));
    const panel = await screen.findByRole("dialog", { name: "Stock" });
    expect(within(panel).getAllByRole("button", { name: /on hand/ }).map((b) => b.textContent)).toEqual([expect.stringContaining("S"), expect.stringContaining("M")]);
    await user.click(within(panel).getByRole("button", { name: /^M/ }));
    expect(within(panel).getByText("M")).toBeInTheDocument();
    await user.keyboard("{Escape}");
    await user.click(screen.getByRole("button", { name: /Price/ }));
    expect(await screen.findByRole("dialog", { name: "Set price" })).toBeInTheDocument();
    unmount();

    render(<ProductGlance product={p} />);
    expect(screen.getByRole("button", { name: /Price/ })).toHaveTextContent("Go to Prices");
    expect(screen.getByRole("button", { name: /Available/ })).toHaveTextContent("Go to Stock");
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });
});
