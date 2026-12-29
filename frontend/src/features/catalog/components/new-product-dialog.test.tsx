import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import { product } from "../test/fixtures";
import { NewProductDialog } from "./new-product-dialog";

const push = vi.fn();
vi.mock("next/navigation", () => ({ useRouter: () => ({ push, replace: vi.fn() }), usePathname: () => "/products", useSearchParams: () => new URLSearchParams() }));

const col = (id: string, name: string, status = "active") => ({ id, name, slug: id, status, position: 0, product_count: 0, cover_thumb_url: null, updated_at: "2026-12-18T10:00:00Z", deleted_at: null, has_unpublished_changes: false });
const made = product({ id: "new1", name: "Black Croc Leather Belt", sell_state: "notify", version: 1 });

function show() {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <NewProductDialog open onOpenChange={() => {}} />
    </QueryClientProvider>,
  );
}

function api(refuse?: string) {
  return stubApi([
    (url) => (url.includes("/v1/collections") ? [200, { items: [col("c1", "Belts"), col("c2", "Gifts", "draft"), col("c3", "Old", "archived")] }] : undefined),
    (url) => (url.includes("/v1/sub-brands") ? [200, { items: [] }] : undefined),
    (url, init) => (url.endsWith("/v1/products") && init.method === "POST" ? [201, made] : undefined),
    (url, init) => (url.includes("/categories/") && init.method === "PUT" ? (url.endsWith(refuse ?? "-") ? error(409, "CONFLICT", "Changed.") : [200, { items: [] }]) : undefined),
    (url, init) => (url.endsWith("/v1/products/new1") && init.method === "PATCH" ? [200, { ...made, sell_state: "preorder", version: 2 }] : undefined),
  ]);
}

beforeEach(() => push.mockReset());
afterEach(() => vi.unstubAllGlobals());

async function walk(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole("button", { name: "Next" }));
  expect(await screen.findByText("Give the product a name.")).toBeInTheDocument();
  await user.type(screen.getByLabelText("Name"), "Black Croc Leather Belt");
  await user.click(screen.getByRole("button", { name: "Next" }));
  // Nobody is chosen for you: going on without a choice asks for one.
  expect(await screen.findByRole("radio", { name: /^Women/ })).not.toBeChecked();
  expect(screen.getByRole("radio", { name: /^Men/ })).not.toBeChecked();
  await user.click(screen.getByRole("button", { name: "Next" }));
  expect(await screen.findByText("Choose who it is for.")).toBeInTheDocument();
  await user.click(screen.getByRole("radio", { name: /^Women/ }));
  await user.click(screen.getByRole("button", { name: "Next" }));
  const list = await screen.findByRole("list", { name: "Categories" });
  // Archived categories are never offered.
  expect(within(list).queryByRole("button", { name: /Old/ })).not.toBeInTheDocument();
  await user.click(within(list).getByRole("button", { name: /Belts/ }));
  await user.click(within(list).getByRole("button", { name: /Gifts/ }));
  expect(within(list).getByRole("button", { name: /Belts/ })).toHaveAttribute("aria-pressed", "true");
  await user.click(screen.getByRole("button", { name: "Next" }));
  await user.click(await screen.findByRole("radio", { name: /Pre-order/ }));
  await user.click(screen.getByRole("button", { name: "Create product" }));
}

describe("NewProductDialog", () => {
  it("walks name, categories and how it is sold, then lands the draft in both categories and opens it", async () => {
    const { calls } = api();
    const user = userEvent.setup();
    show();
    await walk(user);
    await waitFor(() => expect(push).toHaveBeenCalledWith("/products/new1"));
    const sent = calls.filter((c) => c.init.method && c.init.method !== "GET").map((c) => `${c.init.method} ${c.url.replace(/.*\/v1/, "")}`);
    expect(sent).toEqual(["POST /products", "PUT /products/new1/categories/c1", "PUT /products/new1/categories/c2", "PATCH /products/new1"]);
    expect(JSON.parse(String(calls.find((c) => c.init.method === "PATCH")?.init.body))).toEqual({ version: 1, sell_state: "preorder", made_for: "women" });
  });

  it("goes back a step without losing what was chosen", async () => {
    api();
    const user = userEvent.setup();
    show();
    await user.type(screen.getByLabelText("Name"), "Belt");
    await user.click(screen.getByRole("button", { name: "Next" }));
    await user.click(await screen.findByRole("radio", { name: /^Everyone/ }));
    await user.click(screen.getByRole("button", { name: "Next" }));
    await user.click(within(await screen.findByRole("list", { name: "Categories" })).getByRole("button", { name: /Belts/ }));
    await user.click(screen.getByRole("button", { name: "Back" }));
    expect(await screen.findByRole("radio", { name: /^Everyone/ })).toBeChecked();
    await user.click(screen.getByRole("button", { name: "Back" }));
    expect(await screen.findByLabelText("Name")).toHaveValue("Belt");
    await user.click(screen.getByRole("button", { name: "Next" }));
    await screen.findByRole("radio", { name: /^Everyone/ });
    await user.click(screen.getByRole("button", { name: "Next" }));
    expect(within(await screen.findByRole("list", { name: "Categories" })).getByRole("button", { name: /Belts/ })).toHaveAttribute("aria-pressed", "true");
  });

  it("says which part did not take when a category refuses, and opens the product to finish", async () => {
    api("/categories/c2");
    const user = userEvent.setup();
    show();
    await walk(user);
    expect(await screen.findByRole("alert")).toHaveTextContent("It was made, but Gifts did not change. Open it to finish there.");
    expect(push).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Open the product" }));
    expect(push).toHaveBeenCalledWith("/products/new1");
  });
});
