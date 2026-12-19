import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { FormProvider, useForm, useWatch } from "react-hook-form";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { toFormValues } from "../lib/product-form";
import { product, sessionFor } from "../test/fixtures";
import { roomText } from "./add-products-dialog";
import { WearWithSection } from "./wear-with-section";

const perms = vi.hoisted(() => ({ list: ["catalog.view", "catalog.manage"] }));
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...perms.list) }));
afterEach(() => {
  vi.unstubAllGlobals();
  perms.list = ["catalog.view", "catalog.manage"];
});

const saved = product({ pairs: [{ product_id: "belt", name: "Black Croc Belt", slug: "black-croc-belt", status: "archived", image_url: null, on_store: false }] });

function Value() {
  return <output data-testid="pairs">{useWatch({ name: "pairs" })}</output>;
}

function Form() {
  const form = useForm({ defaultValues: toFormValues(saved) });
  return (
    <FormProvider {...form}>
      <WearWithSection product={saved} disabled={false} />
      <Value />
    </FormProvider>
  );
}

function show() {
  const api = stubApi([
    (url) => (url.endsWith("/v1/ai") ? [200, { ready: true }] : undefined),
    (url, init) => (url.endsWith("/v1/products/p1/pair-ideas") && init.method === "POST" ? [200, { ideas: [{ product_id: "hat", name: "Desert Hat", why: "A hat finishes the look." }] }] : undefined),
  ]);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <Form />
    </QueryClientProvider>,
  );
  return api;
}

describe("Wear it with", () => {
  it("shows a saved pick that left the store, and adds an AI idea only when tapped", async () => {
    const user = userEvent.setup();
    const { calls } = show();
    expect(screen.getByText("Black Croc Belt")).toBeInTheDocument();
    expect(screen.getByText("Not on the store now")).toBeInTheDocument();
    expect(calls.some((c) => c.url.endsWith("/pair-ideas"))).toBe(false);
    await user.click(await screen.findByRole("button", { name: "Suggest with AI" }));
    const ideas = await screen.findByRole("list", { name: "Ideas from AI" });
    expect(within(ideas).getByText("A hat finishes the look.")).toBeInTheDocument();
    expect(JSON.parse(String(calls.find((c) => c.url.endsWith("/pair-ideas"))?.init.body))).toEqual({ have: ["belt"] });
    await user.click(screen.getByRole("button", { name: "Add Desert Hat" }));
    expect(screen.getByTestId("pairs")).toHaveTextContent("belt,hat");
    await waitFor(() => expect(screen.queryByRole("button", { name: "Add Desert Hat" })).toBeNull());
    expect(screen.getByText("No more ideas. Add pieces from the list instead.")).toBeInTheDocument();
  });

  it("removes a pick", async () => {
    const user = userEvent.setup();
    show();
    await user.click(screen.getByRole("button", { name: "Remove Black Croc Belt" }));
    expect(screen.getByTestId("pairs")).toHaveTextContent("");
    expect(screen.getByText(/Nothing picked yet/)).toBeInTheDocument();
  });

  it("tells a role that may not change products why, with no buttons", () => {
    perms.list = ["catalog.view"];
    show();
    expect(screen.getByText("Only owners, admins and editors change products.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Add pieces|Suggest with AI|Remove/ })).toBeNull();
  });
});

// The picker's limit counts this product too, so its message says how many more fit, never the raw limit.
describe("roomText", () => {
  it("says how many more fit", () => {
    expect(roomText(3)).toBe("Only 3 more fit here.");
    expect(roomText(1)).toBe("Only 1 more fits here.");
    expect(roomText(0)).toBe("It is full. Remove one first.");
  });
});
