import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import { sideStatus } from "../lib/made-for";
import { product, sessionFor } from "../test/fixtures";
import { StoreSides } from "./store-sides";

let granted: string[] = [];
const push = vi.fn();
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push }) }));
vi.mock("@/features/site/api/hooks", () => ({ useSite: () => ({ isPending: false, data: { women: { state: "everyone" } } }) }));

type Props = Partial<React.ComponentProps<typeof StoreSides>>;
function show(props: Props = {}) {
  const p = props.product ?? product({ status: "active", made_for: "men" });
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <StoreSides product={p} madeFor={p.made_for} onMadeFor={() => {}} dirty={false} categories={["c1", "c2"]} {...props} />
    </QueryClientProvider>,
  );
  const [men, women] = screen.getAllByRole("listitem");
  return { men, women };
}

beforeEach(() => {
  granted = ["catalog.view", "catalog.manage"];
  push.mockReset();
});
afterEach(() => vi.unstubAllGlobals());

describe("StoreSides", () => {
  it("makes the women's version of a men's piece after asking, in the same categories, and opens it", async () => {
    const { calls } = stubApi([
      (url, init) => (url.endsWith("/v1/products/p1/duplicate?for=women") && init.method === "POST" ? [201, product({ id: "hers", made_for: "women" })] : undefined),
      (url, init) => (url.includes("/categories/") && init.method === "PUT" ? [200, { items: [] }] : undefined),
    ]);
    const user = userEvent.setup();
    const { men, women } = show();
    expect(within(men).getByText("Shows here.")).toBeInTheDocument();
    expect(within(women).getByText("Not here.")).toBeInTheDocument();
    expect(within(men).queryByRole("button")).not.toBeInTheDocument();
    await user.click(within(women).getByRole("button", { name: "Make a women's version" }));
    await user.click(within(await screen.findByRole("dialog", { name: "Make a women's version?" })).getByRole("button", { name: "Make it" }));
    await waitFor(() => expect(push).toHaveBeenCalledWith("/products/hers"));
    expect(calls.filter((c) => c.init.method === "PUT").map((c) => c.url.replace(/.*\/v1/, ""))).toEqual(["/products/hers/categories/c1", "/products/hers/categories/c2"]);
  });

  it("two quick taps make one version", async () => {
    const { calls } = stubApi([
      (url, init) => (url.includes("/duplicate") && init.method === "POST" ? [201, product({ id: "hers", made_for: "women" })] : undefined),
      (url, init) => (url.includes("/categories/") && init.method === "PUT" ? [200, { items: [] }] : undefined),
    ]);
    show();
    fireEvent.click(screen.getByRole("button", { name: "Make a women's version" }));
    const makeIt = await screen.findByRole("button", { name: "Make it" });
    fireEvent.click(makeIt);
    fireEvent.click(makeIt);
    await waitFor(() => expect(push).toHaveBeenCalled());
    expect(calls.filter((c) => c.init.method === "POST")).toHaveLength(1);
  });

  it("says when a category did not take the version, with the way to it, and waits for the categories to load", async () => {
    stubApi([
      (url, init) => (url.includes("/duplicate") && init.method === "POST" ? [201, product({ id: "hers", made_for: "women" })] : undefined),
      (url, init) => (url.includes("/categories/") && init.method === "PUT" ? (url.endsWith("c1") ? error(409, "CONFLICT", "Changed.") : [200, { items: [] }]) : undefined),
    ]);
    const user = userEvent.setup();
    show();
    await user.click(screen.getByRole("button", { name: "Make a women's version" }));
    await user.click(await screen.findByRole("button", { name: "Make it" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("The version was made, but one category did not take it.");
    expect(screen.getByRole("link", { name: "Open it" })).toHaveAttribute("href", "/products/hers");
    expect(push).not.toHaveBeenCalled();
  });

  it("makes nothing before the categories are known", () => {
    stubApi([]);
    show({ categories: undefined });
    expect(screen.getByRole("button", { name: "Make a women's version" })).toBeDisabled();
  });

  it("a piece for everyone shows in both, says they share one page, and offers no version", () => {
    stubApi([]);
    const { men, women } = show({ product: product({ status: "active", made_for: "everyone" }) });
    for (const row of [men, women]) expect(within(row).getByText("Shows here.")).toBeInTheDocument();
    expect(screen.getByText(/Both stores show the same page/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /version/ })).not.toBeInTheDocument();
  });

  it("follows the choice before it is saved, and waits for the save before a version can be made", () => {
    stubApi([]);
    const { men } = show({ madeFor: "women", dirty: true });
    expect(within(men).getByText("Not here.")).toBeInTheDocument();
    expect(screen.getByText(/Save, then publish, and shoppers see the change/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /version/ })).not.toBeInTheDocument();
  });

  it("holds the version while something else on the page is not saved, and says so", () => {
    stubApi([]);
    show({ dirty: true });
    expect(screen.getByRole("button", { name: "Make a women's version" })).toBeDisabled();
    expect(screen.getByText("Save your changes first.")).toBeInTheDocument();
  });

  it("a viewer sees where it shows and can change nothing", () => {
    granted = ["catalog.view"];
    stubApi([]);
    show({ onMadeFor: undefined });
    for (const r of screen.getAllByRole("radio")) expect(r).toBeDisabled();
    expect(screen.queryByRole("button", { name: /version/ })).not.toBeInTheDocument();
  });
});

describe("sideStatus", () => {
  it("until everyone can open the women's store, the one shop still shows her pieces", () => {
    expect(sideStatus({ madeFor: "women", side: "men", women: "team", live: true })).toBe("Here for now, until the women's store opens to everyone.");
    expect(sideStatus({ madeFor: "women", side: "women", women: "team", live: true })).toBe("Only the team sees the women's store for now.");
    expect(sideStatus({ madeFor: "women", side: "men", women: "everyone", live: true })).toBe("Not here.");
    expect(sideStatus({ madeFor: "men", side: "men", women: "everyone", live: false })).toBe("Shows here once it is published.");
  });
});
