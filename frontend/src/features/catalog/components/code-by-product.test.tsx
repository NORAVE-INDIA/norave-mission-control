import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import { sessionFor } from "../test/fixtures";
import { CodeByProduct } from "./code-by-product";

let perms = ["catalog.view", "price.change"];
let params = new URLSearchParams();
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...perms) }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }), usePathname: () => "/discounts/by-product", useSearchParams: () => params }));

// The browser scrolls the board's parts into view; jsdom has no scrolling, so it is counted instead.
const scrolled = vi.fn();
beforeAll(() => {
  Element.prototype.scrollIntoView = scrolled;
});

afterEach(() => {
  vi.unstubAllGlobals();
  perms = ["catalog.view", "price.change"];
  params = new URLSearchParams();
  scrolled.mockClear();
});

const HAT = "11111111-1111-4111-8111-111111111111";
const BELT = "22222222-2222-4222-8222-222222222222";
const sizes = [
  { product_id: HAT, product_name: "Hat", variant_id: "h1", label: "M", price_paise: 260000, thumb_url: null },
  { product_id: BELT, product_name: "Belt", variant_id: "b1", label: "32", price_paise: 120000, thumb_url: null },
];

function show(answer: (body: Record<string, unknown>) => [number, unknown]) {
  const api = stubApi([
    (url) => (url.includes("/v1/discounts/pickable") ? [200, { items: sizes }] : undefined),
    (url, init) => (url.endsWith("/v1/discounts") && init.method === "POST" ? answer(JSON.parse(String(init.body))) : undefined),
  ]);
  render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}><CodeByProduct /></QueryClientProvider>);
  return api;
}

describe("code by product", () => {
  it("gives each tapped product its own saving and sends one code carrying them all", async () => {
    const user = userEvent.setup();
    let sent: Record<string, unknown> = {};
    show((body) => {
      sent = body;
      return [201, { id: "d9", code: "EACH", kind: "flat", value: 300, applies_to: "each", target_count: 2, targets: [], min_order_rupees: 0, max_uses: null, max_per_person: 1, starts_at: null, ends_at: null, first_order_only: false, active: true, creator: "", note: "", version: 1, updated_by_name: "QA Owner", updated_at: "2026-12-09T00:00:00Z", uses: 0, batch_size: null, codes_used: 0, for_person: null, emailed_to: "", email_problem: "" }];
    });
    await user.click(await screen.findByRole("button", { name: /^Hat/ }));
    // A new product starts at 10% off; switch the hat to ₹300 off each piece.
    await user.click(screen.getByRole("radio", { name: /Rupees/ }));
    const hatAmount = screen.getByLabelText("Rupees off each Hat");
    await user.clear(hatAmount);
    await user.type(hatAmount, "300");
    // The belt starts with the saving changed last.
    await user.click(screen.getByRole("button", { name: /^Belt/ }));
    expect(screen.getByLabelText("Rupees off each Belt")).toHaveValue("300");
    await user.click(within(screen.getByRole("group", { name: "Quick amounts for Belt" })).getByRole("button", { name: "₹500" }));
    await user.type(screen.getByLabelText("Code"), "each");
    await user.click(screen.getByRole("button", { name: "Make code" }));
    await screen.findByRole("heading", { name: "Code made" });
    expect(sent).toMatchObject({
      code: "EACH",
      applies_to: "each",
      targets: [
        { product_id: HAT, kind: "flat", value: 300 },
        { product_id: BELT, kind: "flat", value: 500 },
      ],
    });
  });

  it("finds a product on the code from the panel, so one from an earlier search can still be changed", async () => {
    const user = userEvent.setup();
    const { calls } = show(() => [500, {}]);
    await user.click(await screen.findByRole("button", { name: /^Hat/ }));
    await user.click(screen.getByRole("button", { name: "Show Hat on the board" }));
    expect(screen.getByRole("searchbox", { name: "Search products by name or SKU" })).toHaveValue("Hat");
    await waitFor(() => expect(calls.some((c) => c.url.includes("/v1/discounts/pickable?q=Hat"))).toBe(true));
  });

  it("shows a refusal for one product on its card and in the code's list, and brings the list into view", async () => {
    const user = userEvent.setup();
    show(() => error(422, "VALIDATION", "Check the code.", { "targets.0": "Give it a saving." }));
    await user.click(await screen.findByRole("button", { name: /^Hat/ }));
    await user.type(screen.getByLabelText("Code"), "each");
    await user.click(screen.getByRole("button", { name: "Make code" }));
    expect(await screen.findAllByText("Give it a saving.")).toHaveLength(2);
    expect(within(screen.getByRole("list", { name: "Products on the code" })).getByText("Give it a saving.")).toBeInTheDocument();
    expect(scrolled).toHaveBeenCalled();
  });

  it("asks before leaving with products chosen but no code made, and lets an untouched board go", async () => {
    const user = userEvent.setup();
    show(() => [500, {}]);
    const back = await screen.findByRole("link", { name: "Back to the codes" });
    await user.click(await screen.findByRole("button", { name: /^Hat/ }));
    await user.click(back);
    expect(await screen.findByText("Leave without saving?")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    await user.click(screen.getByRole("button", { name: /^Hat/ }));
    await user.click(back);
    expect(screen.queryByText("Leave without saving?")).not.toBeInTheDocument();
  });

  it("takes a product off the code from the list, even one the board no longer shows", async () => {
    const user = userEvent.setup();
    show(() => [500, {}]);
    await user.click(await screen.findByRole("button", { name: /^Hat/ }));
    await user.click(screen.getByRole("button", { name: "Take Hat off the code" }));
    expect(screen.getByText("Tap a product to give it its own saving.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /^Hat/ })).toHaveAttribute("aria-pressed", "false");
  });

  it("starts a newly tapped product with the saving set last, even after that product is taken off", async () => {
    const user = userEvent.setup();
    show(() => [500, {}]);
    await user.click(await screen.findByRole("button", { name: /^Hat/ }));
    await user.click(screen.getByRole("radio", { name: /Rupees/ }));
    await user.click(within(screen.getByRole("group", { name: "Quick amounts for Hat" })).getByRole("button", { name: "₹500" }));
    await user.click(screen.getByRole("button", { name: /^Hat/ }));
    await user.click(screen.getByRole("button", { name: /^Belt/ }));
    expect(screen.getByLabelText("Rupees off each Belt")).toHaveValue("500");
  });

  it("sends a code with one saving for what it covers to its own sheet instead of changing it here", async () => {
    params = new URLSearchParams("code=d1");
    stubApi([
      (url) =>
        url.endsWith("/v1/discounts/d1")
          ? [200, { id: "d1", code: "WELCOME10", kind: "percent", value: 10, applies_to: "all", target_count: 0, targets: [], min_order_rupees: 0, max_uses: null, max_per_person: 1, starts_at: null, ends_at: null, first_order_only: false, active: true, creator: "", note: "", version: 1, updated_by_name: "QA Owner", updated_at: "2026-12-09T00:00:00Z", uses: 0, batch_size: null, codes_used: 0, for_person: null }]
          : undefined,
    ]);
    render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}><CodeByProduct /></QueryClientProvider>);
    expect(await screen.findByText(/changed in its own sheet/)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Open the code" })).toHaveAttribute("href", "/discounts?code=d1");
    expect(screen.queryByRole("button", { name: /^Hat/ })).not.toBeInTheDocument();
  });

  it("waits for the shopper when the code is for one shopper, so it never goes out to anyone", async () => {
    const user = userEvent.setup();
    show(() => [500, {}]);
    await user.click(await screen.findByRole("button", { name: /^Hat/ }));
    await user.click(screen.getByRole("radio", { name: /One shopper/ }));
    expect(screen.getByText("Choose the shopper first.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Make code" })).toBeDisabled();
  });

  it("tells a role that may not change prices why the board is read only", async () => {
    perms = ["catalog.view"];
    show(() => [500, {}]);
    expect(await screen.findByText("Only owners and admins change prices and codes.")).toBeInTheDocument();
    await waitFor(() => expect(screen.getByRole("button", { name: /^Hat/ })).toBeDisabled());
  });
});
