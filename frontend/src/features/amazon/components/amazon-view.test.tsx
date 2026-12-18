import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { stubApi, type Reply } from "@/test/api-mock";

import { AmazonView } from "./amazon-view";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }), usePathname: () => "/amazon", useSearchParams: () => new URLSearchParams() }));
afterEach(() => vi.unstubAllGlobals());
beforeEach(() => {
  granted = ["amazon.view", "amazon.check"];
});

const CHECK = { id: "c1", source: "api", file_name: null, status: "done", listings: 4, products: 2, differing: 1, error: null, created_by_name: "Simran Dhindsa", created_at: "2026-11-12T10:15:00Z" };
const summary = (body: object) => (url: string): Reply | undefined => (url.endsWith("/v1/amazon/summary") ? [200, { connected: false, stale: false, last_check: null, products: 0, differs: 0, match: 0, not_on_amazon: 0, ...body }] : undefined);
const products = (url: string): Reply | undefined =>
  url.includes("/v1/amazon/products?") ? [200, { items: [{ product_id: "p1", name: "Classic Leather Belt", asin: "B0TEST0001", state: "differs", sizes: 2, differing_sizes: 1, missing_sizes: 0, differences: [{ key: "price", label: "Price a shopper pays" }] }], total: 1, page: 1, size: 20 }] : undefined;

function show() {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <AmazonView />
    </QueryClientProvider>,
  );
}

describe("AmazonView", () => {
  it("opens each count's own list from its tile once there is a check", async () => {
    stubApi([summary({ connected: true, last_check: CHECK, products: 2, differs: 1, match: 1 }), products]);
    show();
    expect(await screen.findByRole("link", { name: /Differ from Amazon/ })).toHaveAttribute("href", "/amazon?state=differs");
    expect(screen.getByRole("link", { name: /Match Amazon/ })).toHaveAttribute("href", "/amazon?state=match");
    expect(screen.getByRole("link", { name: /Not on Amazon/ })).toHaveAttribute("href", "/amazon?state=not_on_amazon");
  });

  it("offers Try again when the check did not load, never tiles saying no check yet", async () => {
    stubApi([(u) => (u.endsWith("/v1/amazon/summary") ? [503, { error: { code: "DOWN", message: "Mission Control could not be reached." } }] : undefined), products]);
    show();
    expect(await screen.findByText("The Amazon check did not load")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
    expect(screen.queryByText("No check yet")).not.toBeInTheDocument();
  });

  it("before any check, says so and offers the upload to people who may check", async () => {
    stubApi([summary({}), (u) => (u.includes("/v1/amazon/products?") ? [200, { items: [], total: 0, page: 1, size: 20 }] : undefined)]);
    show();
    expect(await screen.findByText(/Upload the All Listings Report from Seller Central, or connect Amazon/)).toBeInTheDocument();
    expect(screen.getAllByRole("button", { name: /Upload report/ }).length).toBeGreaterThan(0);
    expect(screen.getByText(/Amazon is not connected yet/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Check now/ })).not.toBeInTheDocument();
  });

  it("shows the counts and the products that differ, with what differs", async () => {
    stubApi([summary({ connected: true, last_check: CHECK, products: 2, differs: 1, match: 1 }), products]);
    show();
    expect(await screen.findAllByText("Classic Leather Belt")).not.toHaveLength(0);
    expect(screen.getAllByText("Price a shopper pays").length).toBeGreaterThan(0);
    expect(screen.getByText(/Last check 12 Nov 2026, 3:45 PM, read from Amazon by Simran Dhindsa/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Check now/ })).toBeInTheDocument();
  });

  it("reads Amazon by itself when the last read is old, only for people who may check", async () => {
    const run = vi.fn((): Reply => [201, CHECK]);
    stubApi([summary({ connected: true, stale: true, last_check: CHECK, products: 2, differs: 1, match: 1 }), products, (u, init) => (u.endsWith("/v1/amazon/checks/run") && init.method === "POST" ? run() : undefined)]);
    show();
    await waitFor(() => expect(run).toHaveBeenCalledTimes(1));
  });

  it("never runs a check for a viewer", async () => {
    granted = ["amazon.view"];
    const run = vi.fn((): Reply => [201, CHECK]);
    stubApi([summary({ connected: true, stale: true, last_check: CHECK, products: 2, differs: 1, match: 1 }), products, (u) => (u.endsWith("/v1/amazon/checks/run") ? run() : undefined)]);
    show();
    expect(await screen.findAllByText("Classic Leather Belt")).not.toHaveLength(0);
    expect(run).not.toHaveBeenCalled();
    expect(screen.queryByRole("button", { name: /Upload report/ })).not.toBeInTheDocument();
  });
});
