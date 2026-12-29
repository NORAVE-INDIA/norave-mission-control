import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import { product, sessionFor } from "../test/fixtures";
import { WhereItShows } from "./where-it-shows";

let granted: string[] = [];
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn() }) }));
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));

const cat = (id: string, name: string, more: Partial<{ status: string; in: boolean; on_store: boolean; waiting: boolean }> = {}) => ({ id, name, status: "active", in: false, on_store: false, waiting: false, ...more });
const looks = (n: number) => ({ looks: Array.from({ length: n }, (_, i) => ({ id: `l${i}`, title: `Look ${i}`, visible: true, alt_text: "", thumb_url: null })) });

function show(p = product({ status: "active" })) {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <WhereItShows product={p} />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  granted = ["catalog.view", "catalog.manage"];
});
afterEach(() => vi.unstubAllGlobals());

describe("WhereItShows", () => {
  it("lists the categories it is in, says which wait for publish, and adds one from the list of the rest", async () => {
    let items = [cat("c1", "Belts", { in: true, on_store: true }), cat("c2", "Gifts", { in: true, waiting: true }), cat("c3", "Hats"), cat("c4", "Old", { status: "archived" })];
    const { calls } = stubApi([
      (url, init) => {
        if (!url.includes("/categories")) return undefined;
        if (init.method === "PUT") items = items.map((c) => (c.id === "c3" ? { ...c, in: true, waiting: true } : c));
        return [200, { items }];
      },
      (url) => (url.endsWith("/looks") ? [200, looks(2)] : undefined),
    ]);
    const user = userEvent.setup();
    show();
    const list = await screen.findByRole("list", { name: "Categories it is in" });
    expect(within(list).getByRole("link", { name: "Belts" })).toHaveAttribute("href", "/collections/c1");
    expect(within(list).getByText("waits for publish")).toBeInTheDocument();
    expect(await screen.findByRole("button", { name: "In 2 looks" })).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Add to a category" }));
    const panel = await screen.findByRole("dialog", { name: "Add to a category" });
    // Only the ones it is not in, never an archived one.
    expect(within(panel).getAllByRole("button").map((b) => b.getAttribute("aria-label") ?? b.textContent)).toEqual(["Close", "Hats"]);
    await user.click(within(panel).getByRole("button", { name: /Hats/ }));
    await waitFor(() => expect(within(list).getByRole("link", { name: "Hats" })).toBeInTheDocument());
    expect(calls.some((c) => c.init.method === "PUT" && c.url.endsWith("/categories/c3"))).toBe(true);
  });

  it("warns when a live piece is in no category on the store, and says why the controls are missing for a viewer", async () => {
    granted = ["catalog.view"];
    stubApi([(url) => (url.includes("/categories") ? [200, { items: [cat("c1", "Belts", { in: true, waiting: true })] }] : undefined), (url) => (url.endsWith("/looks") ? [200, looks(0)] : undefined)]);
    show();
    expect(await screen.findByText(/in no category there/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Take it out/ })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Add to a category" })).not.toBeInTheDocument();
    expect(screen.getByText("Only owners, admins and editors change where it shows.")).toBeInTheDocument();
    expect(await screen.findByRole("button", { name: "In no look" })).toBeInTheDocument();
  });

  it("takes it out of a category, and says so plainly when the server refuses", async () => {
    stubApi([(url, init) => (url.includes("/categories") ? (init.method === "DELETE" ? error(409, "CONFLICT", "That category changed.") : [200, { items: [cat("c1", "Belts", { in: true, on_store: true })] }]) : undefined)]);
    const user = userEvent.setup();
    show();
    await user.click(await screen.findByRole("button", { name: "Take it out of Belts" }));
    expect(await screen.findByText(/Belts did not change\./)).toHaveAttribute("role", "alert");
  });
});
