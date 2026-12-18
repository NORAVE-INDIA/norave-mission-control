import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import { AddToCategory } from "./add-to-category";

const summary = (id: string, name: string, status = "active") => ({ id, name, slug: id, status, position: 0, updated_at: "2026-12-18T00:00:00Z" });
const detail = (id: string, name: string, productIds: string[]) => ({
  id, name, slug: id, status: "active", version: 1,
  products: productIds.map((p, i) => ({ id: p, name: p, slug: p, stock_state: "ok", position: i })),
});
const item = (id: string) => ({ id, name: `Piece ${id}`, slug: id, status: "active", variant_count: 1, available_total: 3, stock_state: "ok", updated_at: "2026-12-18T00:00:00Z" });

function show(homeless = false) {
  const onDone = vi.fn();
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <AddToCategory homeless={homeless} onDone={onDone} />
    </QueryClientProvider>,
  );
  return onDone;
}

afterEach(() => vi.unstubAllGlobals());

describe("AddToCategory", () => {
  it("adds the ticked products after the ones the category already holds, and says it waits for publish", async () => {
    const { calls } = stubApi([
      (url) => (url.includes("/v1/collections?") ? [200, { items: [summary("c1", "Belts"), summary("c2", "Old", "archived")] }] : undefined),
      (url, init) => (url.endsWith("/v1/collections/c1/products") && init.method === "PUT" ? [200, detail("c1", "Belts", JSON.parse(String(init.body)).product_ids)] : undefined),
      (url) => (url.endsWith("/v1/collections/c1") ? [200, detail("c1", "Belts", ["p1"])] : undefined),
      (url) => (url.includes("/v1/products?") ? [200, { items: [item("p1"), item("p2"), item("p3")], total: 3, page: 1, size: 20 }] : undefined),
    ]);
    const user = userEvent.setup();
    const onDone = show();
    await user.click(screen.getByRole("button", { name: "Add to a category" }));
    const menu = await screen.findByRole("dialog", { name: "Add to a category" });
    // Never an archived category.
    await waitFor(() => expect(within(menu).queryByRole("button", { name: /Old/ })).not.toBeInTheDocument());
    await user.click(await within(menu).findByRole("button", { name: /Belts/ }));

    const pick = await screen.findByRole("dialog", { name: "Add to Belts" });
    expect(await within(pick).findByText("Already in Belts")).toBeInTheDocument();
    await user.click(within(pick).getByRole("checkbox", { name: /Piece p3/ }));
    await user.click(within(pick).getByRole("checkbox", { name: /Piece p2/ }));
    await user.click(within(pick).getByRole("button", { name: "Add 2 products" }));

    await waitFor(() => expect(onDone).toHaveBeenCalledWith("2 products added to Belts. They show on the store once Belts is published."));
    const put = calls.find((c) => c.init.method === "PUT");
    expect(JSON.parse(String(put?.init.body))).toEqual({ product_ids: ["p1", "p3", "p2"] });
  });

  it("starts on the products in no category when the list is filtered to them, and says so when the save is refused", async () => {
    const { calls } = stubApi([
      (url) => (url.includes("/v1/collections?") ? [200, { items: [summary("c1", "Belts", "draft")] }] : undefined),
      (url, init) => (url.endsWith("/products") && init.method === "PUT" ? error(409, "CONFLICT", "That category changed.") : undefined),
      (url) => (url.endsWith("/v1/collections/c1") ? [200, detail("c1", "Belts", [])] : undefined),
      (url) => (url.includes("/v1/products?") ? [200, { items: [item("p9")], total: 1, page: 1, size: 20 }] : undefined),
    ]);
    const user = userEvent.setup();
    const onDone = show(true);
    await user.click(screen.getByRole("button", { name: "Add to a category" }));
    await user.click(await screen.findByRole("button", { name: /Belts/ }));
    const pick = await screen.findByRole("dialog", { name: "Add to Belts" });
    expect(within(pick).getByRole("radio", { name: /In no category/ })).toHaveAttribute("aria-checked", "true");
    await user.click(await within(pick).findByRole("checkbox", { name: /Piece p9/ }));
    expect(calls.some((c) => c.url.includes("/v1/products?") && c.url.includes("collection=none"))).toBe(true);
    await user.click(within(pick).getByRole("button", { name: "Add product" }));
    await waitFor(() => expect(onDone).toHaveBeenCalledWith(expect.stringContaining("Belts did not change.")));
  });
});
