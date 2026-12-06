import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { POSheet } from "./po-sheet";
import { PurchaseOrdersView } from "./purchase-orders-view";

let perms: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => ({ can: (p: string) => perms.includes(p) }) }));
const params = new URLSearchParams();
vi.mock("@/features/amazon/lib/use-list-params", () => ({ useListParams: () => ({ params, page: 1, size: 20, go: vi.fn() }) }));

const row = (over: Record<string, unknown> = {}) => ({
  id: "p1", number: "PO-0007", state: "ordered", vendor_name: "Agra Leather Works", batch_label: "Chelsea Boot, Batch 02", expected_on: "2026-12-01",
  late: true, lines: 2, pieces: 36, value_paise: null, ...over,
});
const form = {
  vendors: [{ id: "v1", name: "Agra Leather Works" }],
  batches: [],
  sizes: [{ variant_id: "s1", product_id: "h1", product_name: "Ranch Hat", sku: "HAT-M", size: "M", colour: "", orderable: true, start_price_paise: 45000, cost_vendor_id: "v1" }],
};

function show(ui: React.ReactNode) {
  render(<QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>{ui}</QueryClientProvider>);
}

const ordered = {
  id: "p9", number: "PO-0009", state: "ordered", vendor_id: "v1", vendor_name: "Agra Leather Works", vendor_active: true, batch_id: "", batch_label: "",
  expected_on: "2026-12-24", late: false, note: "", ordered_at: "2026-12-06T06:00:00Z", ordered_by_name: "QA Finance", end_reason: "", ended_at: null,
  ended_by_name: "", version: 2, created_by_name: "QA Finance", created_at: "2026-12-06T06:00:00Z", updated_by_name: "QA Finance",
  updated_at: "2026-12-06T06:00:00Z", pieces: 12, received: 4, value_paise: null, can_receive: true, can_manage: false,
  lines: [{ variant_id: "s1", product_id: "h1", product_name: "Ranch Hat", sku: "HAT-M", size: "M", colour: "", quantity: 12, price_paise: null, received: 4 }],
};

describe("Purchase orders", () => {
  beforeEach(() => {
    perms = [];
  });

  it("shows operations each order with its state and late mark, without prices or New purchase order", async () => {
    perms = ["purchases.view"];
    stubApi([
      (url) => (url.includes("/v1/news") ? [200, { items: [], looked: {} }] : undefined),
      () => [200, { items: [row()], total: 1, amounts: false, can_manage: false }],
    ]);
    show(<PurchaseOrdersView />);
    const table = await screen.findByRole("table", { name: "Purchase orders" });
    expect(within(table).getByText("PO-0007")).toBeInTheDocument();
    expect(within(table).getByText("Late")).toBeInTheDocument();
    expect(within(table).queryByText("Value")).toBeNull();
    expect(screen.queryByRole("button", { name: "New purchase order" })).toBeNull();
    expect(screen.getByText("Owners, admins and finance make purchase orders.")).toBeInTheDocument();
  });

  it("starts a new line at the size's price, and asks for the ready day before ordering, sending nothing", async () => {
    perms = ["purchases.view", "purchases.manage"];
    const user = userEvent.setup();
    const { calls } = stubApi([() => [200, form]]);
    show(<POSheet po={null} onClose={vi.fn()} onDone={vi.fn()} />);
    await user.click(await screen.findByRole("combobox", { name: "Add a size" }));
    await user.click(await screen.findByRole("option", { name: /Ranch Hat, M/ }));
    expect(screen.getByLabelText(/Price a piece/)).toHaveValue("450");
    await user.click(screen.getByRole("button", { name: "Save and order" }));
    expect(await screen.findByText("Give the day the maker said it will be ready before ordering.")).toBeInTheDocument();
    expect(calls.some((c) => c.init.method === "POST")).toBe(false);
  });

  it("lets operations receive what is still to come, with one key, and shows what came in", async () => {
    perms = ["purchases.view", "stock.adjust"];
    const user = userEvent.setup();
    const { calls } = stubApi([() => [200, { ...ordered, received: 12, state: "received", lines: [{ ...ordered.lines[0], received: 12 }] }]]);
    const onDone = vi.fn();
    show(<POSheet po={ordered as never} onClose={vi.fn()} onDone={onDone} />);
    expect(screen.getByText("4 of 12 in")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Cancel order" })).toBeNull();
    await user.click(screen.getByRole("button", { name: "Receive pieces" }));
    expect(await screen.findByDisplayValue("8")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Bring into stock" }));
    await vi.waitFor(() => expect(onDone).toHaveBeenCalled());
    const body = JSON.parse(String(calls.find((c) => c.url.includes("/receive"))?.init.body));
    expect(body.lines).toEqual([{ variant_id: "s1", quantity: 8 }]);
    expect(body.over).toBe(false);
    expect(body.key).toMatch(/^[0-9a-f-]{36}$/);
  });

  it("never saves a size with no price as ₹0 by accident", async () => {
    perms = ["purchases.view", "purchases.manage"];
    const user = userEvent.setup();
    const { calls } = stubApi([() => [200, { ...form, sizes: [{ ...form.sizes[0], start_price_paise: null }] }]]);
    show(<POSheet po={null} onClose={vi.fn()} onDone={vi.fn()} />);
    await user.click(await screen.findByRole("combobox", { name: "Add a size" }));
    await user.click(await screen.findByRole("option", { name: /Ranch Hat, M/ }));
    await user.click(screen.getByRole("button", { name: "Save draft" }));
    expect(await screen.findByText("Give the price a piece before GST, or 0.")).toBeInTheDocument();
    expect(calls.some((c) => c.init.method === "POST")).toBe(false);
  });
});
