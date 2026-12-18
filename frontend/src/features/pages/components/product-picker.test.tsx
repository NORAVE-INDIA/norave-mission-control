import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { ProductPicker } from "./product-picker";

const LINKS = {
  items: [
    { kind: "page", label: "Shop", href: "/shop" },
    { kind: "category", label: "Belts", href: "/collections/belts" },
    { kind: "product", label: "Classic belt", href: "/products/classic-belt", thumb_url: "https://media.example/belt.jpg" },
    { kind: "product", label: "Prairie hat", href: "/products/prairie-hat" },
  ],
};

function show(value: string, onChange = vi.fn()) {
  stubApi([(url) => (url.includes("/v1/site/links") ? [200, LINKS] : undefined)]);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <ProductPicker value={value} disabled={false} onChange={onChange} />
    </QueryClientProvider>,
  );
  return onChange;
}
afterEach(() => vi.unstubAllGlobals());

describe("the product picker", () => {
  it("shows the chosen product by its name, not its address", async () => {
    show("classic-belt");
    expect(await screen.findByText("Classic belt")).toBeInTheDocument();
  });

  it("warns when the saved product is no longer on the store", async () => {
    show("cowboy-hat-brown");
    expect(await screen.findByText(/This piece is not on the store now/)).toBeInTheDocument();
    expect(screen.getByText("A piece not on the store now")).toBeInTheDocument();
  });

  it("lists only products and hands back the chosen one's address name", async () => {
    const onChange = show("");
    await userEvent.click(screen.getByRole("button", { name: /Product/ }));
    const dialog = await screen.findByRole("dialog", { name: "Choose the product" });
    expect(within(dialog).queryByText("Belts")).toBeNull();
    expect(within(dialog).queryByText("Shop")).toBeNull();
    await userEvent.click(await within(dialog).findByRole("button", { name: /Prairie hat/ }));
    expect(onChange).toHaveBeenCalledWith("prairie-hat");
  });
});
