import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { stubApi, type Reply } from "@/test/api-mock";

import { sessionFor } from "../test/fixtures";
import { TrendingView } from "./trending-view";

let granted: string[] = [];
let address = "";
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }), usePathname: () => "/trending", useSearchParams: () => new URLSearchParams(address) }));

const RAIL = { enabled: true, eyebrow: "Trending", heading: "On the rail this week", updated_by_name: "Test Person", updated_at: "2026-11-12T09:00:00Z" };
const item = (id: string, name: string, onStore = true) => ({ product_id: id, name, slug: id, status: onStore ? "live" : "draft", image_url: null, on_store: onStore, starred_by_name: "Test Person", starred_at: "2026-11-12T09:00:00Z" });

function page(items: unknown[], rail = RAIL): Reply {
  return [200, { rail, items, max: 12 }];
}

function show() {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <TrendingView />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  address = "";
  granted = ["catalog.view", "catalog.manage"];
});
afterEach(() => vi.unstubAllGlobals());

describe("TrendingView", () => {
  it("shows a skeleton while loading", () => {
    stubApi([() => new Promise<Reply>(() => undefined)]);
    show();
    expect(screen.getByLabelText("Loading")).toHaveAttribute("aria-busy", "true");
    expect(screen.queryByText("Nothing is starred yet")).not.toBeInTheDocument();
  });

  it("shows an empty state with a way to add products", async () => {
    stubApi([() => page([])]);
    show();
    expect(await screen.findByText("Nothing is starred yet")).toBeInTheDocument();
    // The heading row and the empty state both offer it, like the clothing rail.
    expect(screen.getAllByRole("button", { name: "Add products" })).toHaveLength(2);
    expect(screen.getByText("0 of 12")).toBeInTheDocument();
  });

  it("lists the starred products in order with the count", async () => {
    stubApi([() => page([item("a", "Ranch Hat"), item("b", "Chelsea Boot"), item("c", "Leather Belt")])]);
    show();
    const list = await screen.findByRole("list", { name: "Starred products, in rail order" });
    const names = within(list).getAllByRole("listitem").map((li) => within(li).getByRole("link").textContent);
    expect(names).toEqual([expect.stringContaining("Ranch Hat"), expect.stringContaining("Chelsea Boot"), expect.stringContaining("Leather Belt")]);
    expect(screen.getByText("3 of 12")).toBeInTheDocument();
  });

  it("move down sends the new order, and move up at the top is not possible", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(u, init) => (u.endsWith("/v1/trending/order") && init.method === "PUT" ? [204, null] : undefined), () => page([item("a", "Ranch Hat"), item("b", "Chelsea Boot")])]);
    show();
    expect(await screen.findByRole("button", { name: "Move Ranch Hat up" })).toBeDisabled();
    await user.click(screen.getByRole("button", { name: "Move Ranch Hat down" }));
    await waitFor(() => expect(calls.some((c) => c.url.endsWith("/v1/trending/order"))).toBe(true));
    const sent = calls.find((c) => c.url.endsWith("/v1/trending/order"));
    expect(JSON.parse(String(sent?.init.body))).toEqual({ ids: ["b", "a"] });
  });

  it("move up sends the new order", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(u, init) => (u.endsWith("/v1/trending/order") && init.method === "PUT" ? [204, null] : undefined), () => page([item("a", "Ranch Hat"), item("b", "Chelsea Boot")])]);
    show();
    await user.click(await screen.findByRole("button", { name: "Move Chelsea Boot up" }));
    await waitFor(() => expect(calls.some((c) => c.url.endsWith("/v1/trending/order"))).toBe(true));
    expect(JSON.parse(String(calls.find((c) => c.url.endsWith("/v1/trending/order"))?.init.body))).toEqual({ ids: ["b", "a"] });
  });

  it("shows the server's message when the order is stale", async () => {
    const user = userEvent.setup();
    stubApi([
      (u, init) => (u.endsWith("/v1/trending/order") && init.method === "PUT" ? [409, { error: { code: "STALE_ORDER", message: "The list changed. Reload and try again." } }] : undefined),
      () => page([item("a", "Ranch Hat"), item("b", "Chelsea Boot")]),
    ]);
    show();
    await user.click(await screen.findByRole("button", { name: "Move Ranch Hat down" }));
    expect(await screen.findByText("The list changed. Reload and try again.")).toBeInTheDocument();
  });

  it("unstar takes a product off and says so", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([(u, init) => (u.endsWith("/v1/trending/products/a") && init.method === "DELETE" ? [204, null] : undefined), () => page([item("a", "Ranch Hat")])]);
    show();
    await user.click(await screen.findByRole("button", { name: "Unstar Ranch Hat" }));
    expect(await screen.findByText("Ranch Hat is off the trending rail.")).toBeInTheDocument();
    expect(calls.some((c) => c.init.method === "DELETE")).toBe(true);
  });

  it("marks a product that is not on the store", async () => {
    stubApi([() => page([item("a", "Ranch Hat"), item("b", "Draft Wallet", false)])]);
    show();
    await screen.findByText("Draft Wallet");
    expect(screen.getAllByText("Not on the store")).toHaveLength(1);
  });

  it("saves the rail words and shows the saved message", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([
      (u, init) => (u.endsWith("/v1/trending/rail") && init.method === "PUT" ? [200, { ...RAIL, heading: "New heading", updated_at: "2026-11-13T09:00:00Z" }] : undefined),
      () => page([]),
    ]);
    show();
    const save = await screen.findByRole("button", { name: "Save" });
    expect(save).toBeDisabled();
    const heading = screen.getByLabelText("Heading");
    await user.clear(heading);
    await user.type(heading, "New heading");
    expect(save).toBeEnabled();
    await user.click(save);
    expect(await screen.findByText("Saved. The rail shows on the home page.")).toBeInTheDocument();
    const sent = calls.find((c) => c.url.endsWith("/v1/trending/rail"));
    expect(JSON.parse(String(sent?.init.body))).toEqual({ enabled: true, eyebrow: "Trending", heading: "New heading" });
  });

  it("says the rail is hidden after switching it off", async () => {
    const user = userEvent.setup();
    stubApi([(u, init) => (u.endsWith("/v1/trending/rail") && init.method === "PUT" ? [200, { ...RAIL, enabled: false, updated_at: "2026-11-13T09:00:00Z" }] : undefined), () => page([])]);
    show();
    await user.click(await screen.findByRole("switch", { name: "Show the rail on the home page" }));
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("Saved. The rail is hidden from the home page.")).toBeInTheDocument();
  });

  it("shows the field message from a refused save", async () => {
    const user = userEvent.setup();
    stubApi([(u, init) => (u.endsWith("/v1/trending/rail") && init.method === "PUT" ? [400, { error: { code: "VALIDATION", message: "Check the fields.", fields: { heading: "Give the rail a heading." } } }] : undefined), () => page([])]);
    show();
    const heading = await screen.findByLabelText("Heading");
    await user.clear(heading);
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("Give the rail a heading.")).toBeInTheDocument();
  });

  it("is read only without catalog.manage", async () => {
    granted = ["catalog.view"];
    stubApi([() => page([item("a", "Ranch Hat"), item("b", "Chelsea Boot")])]);
    show();
    await screen.findByText("Ranch Hat");
    expect(screen.queryByRole("button", { name: "Unstar Ranch Hat" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Move Ranch Hat down" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Save" })).not.toBeInTheDocument();
    expect(screen.getByText("Only owners, admins and editors change the rail, its words and its products.")).toBeInTheDocument();
    expect(screen.getByLabelText("Heading")).toBeDisabled();
  });

  it("the women's rail has its own pieces and words, no clothing rail, and marks a piece made for men since", async () => {
    address = "side=women";
    const user = userEvent.setup();
    const site = { women: { state: "off" } };
    const { calls } = stubApi([
      (u, init) => (u.endsWith("/v1/trending/order?side=women") && init.method === "PUT" ? [204, null] : undefined),
      (u) => (u.endsWith("/v1/trending?side=women") ? page([{ ...item("a", "Blush Boot"), made_for: "women" }, { ...item("b", "Ranch Hat", false), made_for: "men", wrong_side: true }]) : undefined),
      (u) => (u.endsWith("/v1/site") ? [200, site] : undefined),
    ]);
    show();
    expect(await screen.findByText("Blush Boot")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Women" })).toHaveAttribute("aria-current", "page");
    expect(screen.getByRole("link", { name: "Men" })).toHaveAttribute("href", "/trending");
    expect(screen.queryByRole("radio", { name: /Clothing rail/ })).not.toBeInTheDocument();
    expect(screen.getByRole("switch", { name: "Show the rail on the women's front page" })).toBeInTheDocument();
    expect(screen.getByText("Made for men")).toBeInTheDocument();
    expect(screen.queryByText("Not on the store")).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Move Blush Boot down" }));
    await waitFor(() => expect(calls.some((c) => c.init.method === "PUT" && c.url.endsWith("/v1/trending/order?side=women"))).toBe(true));
  });

  it("offers Try again when the rail does not load", async () => {
    stubApi([() => [500, { error: { code: "INTERNAL", message: "Something went wrong." } }]]);
    show();
    expect(await screen.findByText("The rail did not load")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
  });

  it("toggles the home page to the clothing rail and shows its own products", async () => {
    const user = userEvent.setup();
    const clothing = [{ product_id: "c1", name: "Rail Jacket", slug: "c1", status: "live", image_url: null, on_store: true, added_by_name: "Test Person", added_at: "2026-11-13T09:00:00Z", pictures: { hang: "hanger", front: { asset_id: "a1", thumb_url: null }, back: null, side: null } }];
    let style = "hanging";
    const { calls } = stubApi([
      (u, init) => {
        if (!(u.endsWith("/v1/trending/style") && init.method === "PUT")) return undefined;
        style = "clothing";
        return [200, { ...RAIL, style }];
      },
      (u) => (u.endsWith("/v1/trending") ? [200, { rail: { ...RAIL, style }, items: [item("p1", "Ranch Hat")], clothing, max: 12 }] : undefined),
    ]);
    show();
    expect(await screen.findByText("Ranch Hat")).toBeInTheDocument();
    expect(screen.getByRole("radio", { name: /Hanging rail/ })).toHaveAttribute("aria-checked", "true");
    await user.click(screen.getByRole("radio", { name: /Clothing rail/ }));
    expect(await screen.findByText("Rail Jacket")).toBeInTheDocument();
    expect(screen.getByText("1 cut-out, on a shoulder hanger")).toBeInTheDocument();
    expect(screen.queryByText("Ranch Hat")).not.toBeInTheDocument();
    expect(await screen.findByText("The home page shows the clothing rail.")).toBeInTheDocument();
    const sent = calls.find((c) => c.url.endsWith("/v1/trending/style"));
    expect(JSON.parse(String(sent?.init.body))).toEqual({ style: "clothing" });
  });

  it("saves what a clothing rail piece hangs from", async () => {
    const user = userEvent.setup();
    const rail = { ...RAIL, style: "clothing" };
    const piece = { product_id: "c1", name: "Rail Jacket", slug: "c1", status: "live", image_url: null, on_store: true, added_by_name: "Test Person", added_at: "2026-11-13T09:00:00Z", pictures: { hang: "strap", front: { asset_id: "a1", thumb_url: null }, back: null, side: null } };
    const { calls } = stubApi([
      (u, init) => (u.endsWith("/v1/clothing-rail/products/c1/pictures") && init.method === "PUT" ? [200, { hang: "hanger", front: { asset_id: "a1", thumb_url: null }, back: null, side: null }] : undefined),
      (u) => (u.endsWith("/v1/trending") ? [200, { rail, items: [], clothing: [piece], max: 12 }] : undefined),
    ]);
    show();
    await user.click(await screen.findByRole("button", { name: "Rail pictures for Rail Jacket" }));
    await user.click(screen.getByLabelText("Hangs from"));
    await user.click(await screen.findByRole("option", { name: /Shoulder hanger/ }));
    await user.click(screen.getByRole("button", { name: "Save pictures" }));
    expect(await screen.findByText("Rail pictures for Rail Jacket are saved.")).toBeInTheDocument();
    const sent = calls.find((c) => c.url.endsWith("/pictures"));
    expect(JSON.parse(String(sent?.init.body))).toEqual({ hang: "hanger", front: "a1", back: "", side: "" });
  });

  it("says when the clothing rail is empty and hides the controls from someone who may only look", async () => {
    granted = ["catalog.view"];
    stubApi([(u) => (u.endsWith("/v1/trending") ? [200, { rail: { ...RAIL, style: "clothing" }, items: [], clothing: [], max: 12 }] : undefined)]);
    show();
    expect(await screen.findByText("Nothing hangs on the clothing rail yet")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Add products" })).not.toBeInTheDocument();
    expect(screen.getByRole("radio", { name: /Clothing rail/ })).toBeDisabled();
  });
});
