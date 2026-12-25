import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import { BatchDetailView } from "./batch-detail-view";
import { BatchesView } from "./batches-view";
import { ProductBatchesSection } from "./product-batches-section";

let role = "owner";
vi.mock("@/features/auth/components/session-provider", () => ({
  // Like the server: everyone sees batches, only owners and admins change them.
  useSession: () => ({
    session: { user: { id: "u1", full_name: "Test Person", email: "t@example.invalid", role }, permissions: [] },
    can: (p: string) => (p === "batches.manage" ? role === "owner" || role === "admin" : p === "batches.view"),
  }),
}));
const push = vi.fn();
let search = new URLSearchParams();
vi.mock("next/navigation", () => ({ useRouter: () => ({ push, replace: vi.fn() }), usePathname: () => "/batches", useSearchParams: () => search }));

const batch = (over: Record<string, unknown> = {}) => ({
  id: "b1",
  product_id: "p1",
  product_name: "Ranch Hat",
  product_slug: "ranch-hat",
  number: 1,
  label: "Batch 01",
  pieces: 30,
  go_ahead: 20,
  held: 12,
  opens_on: "2026-11-16",
  closes_on: "2026-11-30",
  dispatch_by: "2027-01-15",
  first_dispatch_by: null,
  state: "open",
  taking: true,
  days_to_dispatch: 60,
  clock_red: false,
  actions: ["close", "go_ahead", "extend", "call_off"],
  version: 3,
  created_at: "2026-11-16T09:00:00Z",
  ...over,
});
const detail = (over: Record<string, unknown> = {}) => ({
  ...batch(),
  maker_name: "",
  cost_paise: null,
  notes: "",
  opened_at: "2026-11-16T09:30:00Z",
  closed_at: null,
  went_ahead_at: null,
  extended_at: null,
  arrived_at: null,
  dispatched_at: null,
  called_off_at: null,
  sizes: [{ variant_id: "v1", size: "M", colour: "", sku: "RH-M", held: 7 }],
  numbers: [{ no: 1, variant_id: "v1", size: "M", colour: "", order_id: "o1", state: "held", held_at: "2026-11-16T10:00:00Z", freed_at: null }],
  list_people: 9,
  list_untold: 4,
  ...over,
});

function show(ui: React.ReactNode) {
  render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>{ui}</QueryClientProvider>);
}

beforeEach(() => {
  role = "owner";
  push.mockReset();
  search = new URLSearchParams();
});
afterEach(() => vi.unstubAllGlobals());

describe("Batches", () => {
  it("lists batches with the count, the closing day and a red clock when the date is near", async () => {
    stubApi([
      (url) =>
        url.includes("/v1/batches?")
          ? [200, { total: 2, page: 1, size: 20, totals: { open: 1, reserved: 37, due: 1 }, items: [batch(), batch({ id: "b2", label: "Batch 02", product_name: "Classic Belt", state: "being_made", taking: false, held: 25, days_to_dispatch: 2, clock_red: true, actions: ["extend", "call_off", "arrive"] })] }]
          : undefined,
    ]);
    show(<BatchesView />);
    const table = await screen.findByRole("table", { name: "Batches" });
    expect(within(table).getByText("12 of 30 reserved")).toBeInTheDocument();
    expect(within(table).getAllByText("30 Nov 2026")).not.toHaveLength(0);
    expect(within(table).getByText("60 days left")).toBeInTheDocument();
    expect(within(table).getByText("2 days left").className).toContain("text-danger");
    expect(within(table).getByText("Being made")).toBeInTheDocument();
    // Pieces reserved in batches still moving.
    expect(screen.getByText("37")).toBeInTheDocument();
    await userEvent.click(within(table).getByText("Classic Belt"));
    expect(push).toHaveBeenCalledWith("/batches/b2");
  });

  it("says so when there are none", async () => {
    stubApi([(url) => (url.includes("/v1/batches?") ? [200, { items: [], total: 0, page: 1, size: 20, totals: { open: 0, reserved: 0, due: 0 } }] : undefined)]);
    show(<BatchesView />);
    expect(await screen.findByText("No batches yet")).toBeInTheDocument();
  });

  it("opens each tile's own list, says when it is empty and goes back to every batch", async () => {
    search = new URLSearchParams("show=due");
    window.history.replaceState(null, "", "/batches?show=due");
    const { calls } = stubApi([(url) => (url.includes("/v1/batches?") ? [200, { items: [], total: 0, page: 1, size: 20, show: "due", totals: { open: 2, reserved: 9, due: 0 } }] : undefined)]);
    show(<BatchesView />);
    expect(await screen.findByText("Nothing is due soon")).toBeInTheDocument();
    expect(calls.some((c) => c.url.includes("show=due"))).toBe(true);
    expect(screen.getByRole("link", { name: /Open now/ })).toHaveAttribute("href", "/batches?show=open");
    expect(screen.getByRole("link", { name: /Pieces reserved/ })).toHaveAttribute("href", "/batches?show=moving");
    expect(screen.getByRole("button", { name: "Due in 3 days or late" })).toHaveAttribute("aria-pressed", "true");
    await userEvent.click(screen.getByRole("button", { name: "Show every batch" }));
    expect(window.location.search).toBe("");
  });

  it("never shows a page of another list under the chosen chip, only its skeleton, while the tiles stay", async () => {
    search = new URLSearchParams("show=open");
    // The answer names the list it is (every batch here), as a page kept from before a tile was tapped would.
    stubApi([(url) => (url.includes("/v1/batches?") ? [200, { items: [batch()], total: 1, page: 1, size: 20, show: "", totals: { open: 1, reserved: 12, due: 0 } }] : undefined)]);
    show(<BatchesView />);
    expect(await screen.findByText("12")).toBeInTheDocument();
    expect(screen.queryByRole("table", { name: "Batches" })).toBeNull();
    expect(screen.queryByText("Ranch Hat")).toBeNull();
  });

  it("lists every batch for a show it does not know, never sending it on", async () => {
    search = new URLSearchParams("show=late");
    const { calls } = stubApi([(url) => (url.includes("/v1/batches?") ? [200, { items: [batch()], total: 1, page: 1, size: 20, totals: { open: 1, reserved: 12, due: 0 } }] : undefined)]);
    show(<BatchesView />);
    expect(await screen.findByRole("table", { name: "Batches" })).toBeInTheDocument();
    expect(calls.some((c) => c.url.includes("show="))).toBe(false);
    expect(screen.getByRole("button", { name: "Every batch" })).toHaveAttribute("aria-pressed", "true");
  });
});

describe("Planning a batch from its product", () => {
  it("closes the form before opening the batch, so Back does not find it open", async () => {
    const user = userEvent.setup();
    stubApi([
      (_url, init) => (init.method === "POST" ? [200, detail({ id: "b9", state: "planned" })] : undefined),
      (url) => (url.includes("/v1/batches?") ? [200, { total: 0, page: 1, size: 100, totals: { open: 0, reserved: 0, due: 0 }, items: [] }] : undefined),
    ]);
    show(<ProductBatchesSection productId="p1" productName="Ranch Hat" live deleted={false} />);
    await user.click(screen.getByRole("button", { name: "Plan a batch" }));
    await user.type(screen.getByLabelText("Pieces in the batch"), "30");
    await user.type(screen.getByLabelText("Made once this many are reserved"), "20");
    await user.click(screen.getByRole("button", { name: "Plan batch" }));
    await waitFor(() => expect(push).toHaveBeenCalledWith("/batches/b9"));
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
  });
});

describe("A batch", () => {
  it("shows only the actions the state allows, with the list and the numbers", async () => {
    stubApi([(url) => (url.endsWith("/v1/batches/b1") ? [200, detail()] : undefined)]);
    show(<BatchDetailView id="b1" />);
    expect(await screen.findByRole("button", { name: "Close reservations" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Open reservations" })).toBeNull();
    expect(screen.getByText("9 on the list, 4 not told yet.")).toBeInTheDocument();
    expect(screen.getByRole("table", { name: "Piece numbers" })).toBeInTheDocument();
  });

  it("shows a viewer no buttons", async () => {
    role = "viewer";
    stubApi([(url) => (url.endsWith("/v1/batches/b1") ? [200, detail()] : undefined)]);
    show(<BatchDetailView id="b1" />);
    expect(await screen.findByText("Ranch Hat, Batch 01")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Close reservations" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Call off" })).toBeNull();
  });

  it("opens a planned batch with the version on screen, after saying what follows", async () => {
    const planned = detail({ state: "planned", taking: false, actions: ["edit", "open", "call_off"], held: 0, numbers: [], opened_at: null });
    const { calls } = stubApi([
      (url, init) => (url.endsWith("/v1/batches/b1/open") && init.method === "POST" ? [200, { ...planned, state: "open", taking: true, actions: ["close"], version: 4 }] : undefined),
      (url) => (url.endsWith("/v1/batches/b1") ? [200, planned] : undefined),
    ]);
    show(<BatchDetailView id="b1" />);
    await userEvent.click(await screen.findByRole("button", { name: "Open reservations" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText(/turns Pre-order on the store straight away/)).toBeInTheDocument();
    expect(within(dialog).getByText(/4 people on its Notify me list have not been told yet/)).toBeInTheDocument();
    await userEvent.click(within(dialog).getByRole("button", { name: "Open reservations" }));
    await waitFor(() => expect(calls.some((c) => c.url.endsWith("/open"))).toBe(true));
    const sent = calls.find((c) => c.url.endsWith("/open"));
    expect(JSON.parse(String(sent?.init.body))).toEqual({ version: 3 });
    expect(await screen.findByRole("status")).toHaveTextContent("Batch 01");
  });

  it("puts a refused call off on the screen in the server's words", async () => {
    stubApi([
      (url) => (url.endsWith("/call-off") ? error(409, "BAD_TRANSITION", "This batch is dispatched, so that cannot be done.") : undefined),
      (url) => (url.endsWith("/v1/batches/b1") ? [200, detail({ held: 0 })] : undefined),
    ]);
    show(<BatchDetailView id="b1" />);
    await userEvent.click(await screen.findByRole("button", { name: "Call off" }));
    const dialog = await screen.findByRole("dialog");
    await userEvent.type(within(dialog).getByLabelText("Why"), "Maker let us down");
    await userEvent.click(within(dialog).getByRole("button", { name: "Call off" }));
    expect(await within(dialog).findByText(/so that cannot be done/)).toBeInTheDocument();
  });

  it("refunds every order of a batch with reserved pieces in rounds, then calls it off", async () => {
    let round = 0;
    const { calls } = stubApi([
      (url) => (url.endsWith("/close") ? [200, detail({ state: "closed", held: 3, version: 4 })] : undefined),
      (url) => (url.endsWith("/refund-orders") ? [200, ++round === 1 ? { refunded: 2, left: 1, failed: [] } : { refunded: 1, left: 0, failed: [] }] : undefined),
      (url) => (url.endsWith("/call-off") ? [200, detail({ state: "called_off", actions: [], held: 0 })] : undefined),
      (url) => (url.endsWith("/v1/batches/b1") ? [200, detail({ held: 3 })] : undefined),
    ]);
    show(<BatchDetailView id="b1" />);
    await userEvent.click(await screen.findByRole("button", { name: "Call off" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText(/3 reserved pieces belong to paid orders/)).toBeInTheDocument();
    await userEvent.type(within(dialog).getByLabelText("Why"), "Maker let us down");
    await userEvent.click(within(dialog).getByRole("button", { name: "Call off and refund" }));
    expect(await screen.findByText(/called off and its orders are refunded/)).toBeInTheDocument();
    const urls = calls.map((c) => c.url).filter((u) => /\/(close|refund-orders|call-off)$/.test(u));
    expect(urls.map((u) => u.split("/").pop())).toEqual(["close", "refund-orders", "refund-orders", "call-off"]);
    expect(JSON.parse(String(calls.find((c) => c.url.endsWith("/refund-orders"))?.init.body))).toEqual({ reason: "Maker let us down" });
  });

  it("stops and names the order when a refund will not go through", async () => {
    const { calls } = stubApi([
      (url) => (url.endsWith("/close") ? [200, detail({ state: "closed", held: 1 })] : undefined),
      (url) => (url.endsWith("/refund-orders") ? [200, { refunded: 0, left: 1, failed: [{ number: "NRV-1042", message: "It may be packed already." }] }] : undefined),
      (url) => (url.endsWith("/v1/batches/b1") ? [200, detail({ held: 1 })] : undefined),
    ]);
    show(<BatchDetailView id="b1" />);
    await userEvent.click(await screen.findByRole("button", { name: "Call off" }));
    const dialog = await screen.findByRole("dialog");
    await userEvent.type(within(dialog).getByLabelText("Why"), "Maker let us down");
    await userEvent.click(within(dialog).getByRole("button", { name: "Call off and refund" }));
    expect(await within(dialog).findByText(/NRV-1042: It may be packed already/)).toBeInTheDocument();
    expect(calls.some((c) => c.url.endsWith("/call-off"))).toBe(false);
  });

  it("refunds a payment that came in after the page loaded and calls off on its own", async () => {
    let tries = 0;
    const { calls } = stubApi([
      (url) => (url.endsWith("/call-off") ? (++tries === 1 ? error(409, "PIECES_RESERVED", "1 pieces are still reserved, so their orders are refunded first. Try calling off again.") : [200, detail({ state: "called_off", actions: [], held: 0 })]) : undefined),
      (url) => (url.endsWith("/refund-orders") ? [200, { refunded: 1, left: 0, failed: [] }] : undefined),
      (url) => (url.endsWith("/v1/batches/b1") ? [200, detail({ held: 0 })] : undefined),
    ]);
    show(<BatchDetailView id="b1" />);
    await userEvent.click(await screen.findByRole("button", { name: "Call off" }));
    const dialog = await screen.findByRole("dialog");
    await userEvent.type(within(dialog).getByLabelText("Why"), "Maker let us down");
    await userEvent.click(within(dialog).getByRole("button", { name: "Call off" }));
    expect(await screen.findByText(/called off and its orders are refunded/)).toBeInTheDocument();
    const urls = calls.map((c) => c.url).filter((u) => /\/(close|refund-orders|call-off)$/.test(u));
    expect(urls.map((u) => u.split("/").pop())).toEqual(["call-off", "refund-orders", "call-off"]);
  });

  it("refuses an arrival with fewer good pieces than reserved before sending it", async () => {
    const { calls } = stubApi([(url) => (url.endsWith("/v1/batches/b1") ? [200, detail({ state: "being_made", actions: ["extend", "call_off", "arrive"] })] : undefined)]);
    show(<BatchDetailView id="b1" />);
    await userEvent.click(await screen.findByRole("button", { name: "Batch arrived" }));
    const dialog = await screen.findByRole("dialog");
    const field = within(dialog).getByLabelText("M, 7 reserved");
    await userEvent.clear(field);
    await userEvent.type(field, "5");
    await userEvent.click(within(dialog).getByRole("button", { name: "Save arrival" }));
    expect(await within(dialog).findByText("7 are reserved, so at least that many are needed.")).toBeInTheDocument();
    expect(calls.some((c) => c.url.endsWith("/arrive"))).toBe(false);
  });
});
