import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import { BatchDetailView } from "./batch-detail-view";
import { BatchesView } from "./batches-view";

let role = "owner";
vi.mock("@/features/auth/components/session-provider", () => ({
  // Like the server: everyone sees batches, only owners and admins change them.
  useSession: () => ({
    session: { user: { id: "u1", full_name: "Test Person", email: "t@example.invalid", role }, permissions: [] },
    can: (p: string) => (p === "batches.manage" ? role === "owner" || role === "admin" : p === "batches.view"),
  }),
}));
const push = vi.fn();
vi.mock("next/navigation", () => ({ useRouter: () => ({ push, replace: vi.fn() }), usePathname: () => "/batches", useSearchParams: () => new URLSearchParams() }));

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
      (url) => (url.endsWith("/call-off") ? error(409, "PIECES_RESERVED", "12 pieces are reserved. Calling off a batch with reservations refunds every order, and that comes with checkout.") : undefined),
      (url) => (url.endsWith("/v1/batches/b1") ? [200, detail()] : undefined),
    ]);
    show(<BatchDetailView id="b1" />);
    await userEvent.click(await screen.findByRole("button", { name: "Call off" }));
    const dialog = await screen.findByRole("dialog");
    await userEvent.type(within(dialog).getByLabelText("Why"), "Maker let us down");
    await userEvent.click(within(dialog).getByRole("button", { name: "Call off" }));
    expect(await within(dialog).findByText(/12 pieces are reserved/)).toBeInTheDocument();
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
