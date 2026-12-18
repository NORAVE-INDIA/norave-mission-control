import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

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
  id: "p9", number: "PO-0009", state: "ordered", vendor_id: "v1", vendor_name: "Agra Leather Works", vendor_active: true, bis: null, batch_id: "", batch_label: "",
  expected_on: "2026-12-24", late: false, note: "", ordered_at: "2026-12-06T06:00:00Z", ordered_by_name: "QA Finance", end_reason: "", ended_at: null,
  ended_by_name: "", version: 2, created_by_name: "QA Finance", created_at: "2026-12-06T06:00:00Z", updated_by_name: "QA Finance",
  updated_at: "2026-12-06T06:00:00Z", pieces: 12, received: 4, value_paise: null, money: null, can_receive: true, can_manage: false,
  lines: [{ variant_id: "s1", product_id: "h1", product_name: "Ranch Hat", sku: "HAT-M", size: "M", colour: "", quantity: 12, price_paise: null, received: 4, landed_paise: null }],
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

  it("makes a new order one question at a time: maker, sizes at their last price, ready day, and asks for the day before ordering", async () => {
    perms = ["purchases.view", "purchases.manage"];
    const user = userEvent.setup();
    const { calls } = stubApi([() => [200, form]]);
    show(<POSheet po={null} onClose={vi.fn()} onDone={vi.fn()} />);
    expect(await screen.findByRole("heading", { name: "Who makes it?" })).toBeInTheDocument();
    expect(screen.getByText("Question 1 of 5")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Next/ })).toBeDisabled();
    await user.click(screen.getByRole("radio", { name: /Agra Leather Works.*Made 1 of your sizes before/ }));
    await user.click(screen.getByRole("button", { name: /Next/ }));
    expect(await screen.findByRole("heading", { name: "Which sizes, and how many?" })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Add the size Agra Leather Works made" }));
    expect(screen.getByLabelText(/Price a piece/)).toHaveValue("450");
    expect(screen.getByText("Give each size its pieces and price.")).toBeInTheDocument();
    await user.type(screen.getByLabelText("Pieces"), "12");
    await user.click(screen.getByRole("button", { name: /Next/ }));
    expect(await screen.findByRole("heading", { name: "When will it be ready?" })).toBeInTheDocument();
    await user.click(screen.getByRole("radio", { name: /Not known yet/ }));
    await user.click(screen.getByRole("button", { name: /Next/ }));
    await user.click(await screen.findByRole("button", { name: /Next/ }));
    expect(await screen.findByRole("heading", { name: "Ready to send?" })).toBeInTheDocument();
    expect(screen.getByText("1 size, 12 pieces, ₹5,400 before GST")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Save and order" }));
    expect(await screen.findByText("Give the day the maker said it will be ready before ordering.")).toBeInTheDocument();
    expect(calls.some((c) => c.init.method === "POST")).toBe(false);
    await user.click(screen.getByRole("button", { name: "Change ready by" }));
    expect(await screen.findByRole("heading", { name: "When will it be ready?" })).toBeInTheDocument();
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

  it("asks before taking in more than ordered, then sends the same count again with the yes", async () => {
    perms = ["purchases.view", "stock.adjust"];
    const user = userEvent.setup();
    let tries = 0;
    const { calls } = stubApi([
      (url) => {
        if (!url.includes("/receive")) return undefined;
        tries += 1;
        return tries === 1
          ? [422, { error: { code: "OVER_ORDERED", message: "More pieces than were ordered. Check the counts, or take them in anyway.", fields: { "lines.0": "Only 8 more were ordered. Take in more anyway?" } } }]
          : [200, { ...ordered, received: 14, lines: [{ ...ordered.lines[0], received: 14 }] }];
      },
    ]);
    show(<POSheet po={ordered as never} onClose={vi.fn()} onDone={vi.fn()} />);
    await user.click(screen.getByRole("button", { name: "Receive pieces" }));
    const box = await screen.findByDisplayValue("8");
    await user.clear(box);
    await user.type(box, "10");
    await user.click(screen.getByRole("button", { name: "Bring into stock" }));
    expect(await screen.findByText("Only 8 more were ordered. Take in more anyway?")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Take them in anyway" }));
    await vi.waitFor(() => expect(tries).toBe(2));
    const sent = calls.filter((c) => c.url.includes("/receive")).map((c) => JSON.parse(String(c.init.body)));
    expect(sent[1].key).toBe(sent[0].key);
    expect(sent[0].over).toBe(false);
    expect(sent[1].over).toBe(true);
    expect(sent[1].lines).toEqual([{ variant_id: "s1", quantity: 10 }]);
  });

  it("never lets a size with no price go on as ₹0 by accident", async () => {
    perms = ["purchases.view", "purchases.manage"];
    const user = userEvent.setup();
    stubApi([() => [200, { ...form, sizes: [{ ...form.sizes[0], start_price_paise: null }] }]]);
    show(<POSheet po={null} onClose={vi.fn()} onDone={vi.fn()} />);
    await user.click(await screen.findByRole("radio", { name: /Agra Leather Works/ }));
    await user.click(screen.getByRole("button", { name: /Next/ }));
    await user.click(await screen.findByRole("combobox", { name: "Add a size" }));
    await user.click(await screen.findByRole("option", { name: /Ranch Hat, M/ }));
    await user.type(screen.getByLabelText("Pieces"), "5");
    expect(screen.getByText("Give each size its pieces and price.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Next/ })).toBeDisabled();
  });
});

const low = (over: Record<string, unknown> = {}) => ({
  variant_id: "s1", product_id: "h1", product_name: "Ranch Hat", sku: "HAT-M", size: "M", colour: "", available: 1, line: 3, sold_30: 4,
  on_order: 2, suggest: 1, vendor_id: "v1", vendor_name: "Agra Leather Works", start_price_paise: 45000, ...over,
});

describe("Running low", () => {
  beforeEach(() => {
    params.set("view", "low");
  });
  afterEach(() => {
    params.delete("view");
  });

  it("lets finance order more from the maker, starting a draft with how many bring each size back above its line", async () => {
    perms = ["purchases.view", "purchases.manage"];
    const user = userEvent.setup();
    stubApi([
      (url) => (url.includes("/v1/news") ? [200, { items: [], looked: {} }] : undefined),
      (url) => (url.includes("/running-low") ? [200, { items: [low(), low({ variant_id: "s2", sku: "HAT-L", size: "L", on_order: 5, suggest: 0 })], can_order: true }] : undefined),
      (url) => (url.includes("/purchase-orders/form") ? [200, form] : undefined),
      () => [200, { items: [], total: 0, amounts: true, can_manage: true }],
    ]);
    show(<PurchaseOrdersView />);
    const table = await screen.findByRole("table", { name: "Running low, Agra Leather Works" });
    expect(within(table).getByText("1 more")).toBeInTheDocument();
    expect(within(table).getByText("Covered by what is on order")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Order more, Agra Leather Works" }));
    const sizes = await screen.findByRole("list", { name: "Sizes on the order" });
    expect(within(sizes).getAllByRole("listitem")).toHaveLength(1);
    expect(within(sizes).getByLabelText("Pieces")).toHaveValue("1");
  });

  it("shows operations the sizes without Order more, and says when what is on order covers a maker's sizes", async () => {
    perms = ["purchases.view"];
    stubApi([
      (url) => (url.includes("/v1/news") ? [200, { items: [], looked: {} }] : undefined),
      (url) => (url.includes("/running-low") ? [200, { items: [low({ suggest: 0, start_price_paise: null })], can_order: false }] : undefined),
      () => [200, { items: [], total: 0, amounts: false, can_manage: false }],
    ]);
    show(<PurchaseOrdersView />);
    expect(await screen.findByText("What is on order covers these.")).toBeInTheDocument();
    expect(screen.getByText(/Owners, admins and finance order more\./)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Order more/ })).toBeNull();
  });
});

describe("Ordering footwear with no BIS licence", () => {
  it("asks first, and orders with the person's yes, or leaves the draft saved", async () => {
    perms = ["purchases.view", "purchases.manage", "costs.view"];
    const user = userEvent.setup();
    const draft = { ...ordered, state: "draft", version: 1, ordered_at: null, ordered_by_name: "", received: 0, can_manage: true, can_receive: false, expected_on: "2026-12-24",
      lines: [{ ...ordered.lines[0], price_paise: 45000, received: 0 }] };
    const { calls } = stubApi([
      (url, init) => {
        if (!url.includes("/order")) return undefined;
        const body = JSON.parse(String(init.body)) as { bis_ok: boolean };
        return body.bis_ok ? [200, { ...ordered, version: 3 }] : error(409, "BIS_ASK", "Agra Leather Works has no BIS licence in force today, and footwear must come from a BIS licensed maker. Order anyway?");
      },
      (url, init) => (init.method === "PUT" ? [200, { ...draft, version: 2 }] : undefined),
      (url) => (url.includes("/purchase-orders/form") ? [200, form] : undefined),
    ]);
    const onDone = vi.fn();
    show(<POSheet po={draft as never} onClose={vi.fn()} onDone={onDone} />);
    await user.click(await screen.findByRole("button", { name: "Save and order" }));
    const ask = await screen.findByRole("dialog", { name: "Order without a BIS licence?" });
    expect(within(ask).getByText(/no BIS licence in force today/)).toBeInTheDocument();
    await user.click(within(ask).getByRole("button", { name: "Order anyway" }));
    await vi.waitFor(() => expect(onDone).toHaveBeenCalledWith(expect.objectContaining({ state: "ordered" }), expect.stringContaining("no BIS licence on record")));
    const orders = calls.filter((c) => c.url.includes("/order")).map((c) => JSON.parse(String(c.init.body)) as { bis_ok: boolean });
    expect(orders.map((o) => o.bis_ok)).toEqual([false, true]);
  });
});

