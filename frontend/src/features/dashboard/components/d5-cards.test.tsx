import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";
import { needsLook } from "@/features/system/components/system-line";
import { type Route, stubApi } from "@/test/api-mock";

import { StockCard } from "./stock-card";
import { changeHref, TeamActivity } from "./team-activity";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }), usePathname: () => "/", useSearchParams: () => new URLSearchParams() }));

function show(ui: React.ReactNode) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(<QueryClientProvider client={qc}>{ui}</QueryClientProvider>);
}

afterEach(() => vi.unstubAllGlobals());

const batch = (id: string, state: string) => ({
  id, product_id: "p1", product_name: `Ranch Hat ${id}`, product_slug: "ranch-hat", number: 1, label: "Batch 1", pieces: 20, go_ahead: 10, held: 4,
  opens_on: "2026-12-01", closes_on: "2026-12-20", dispatch_by: "2027-01-10", first_dispatch_by: null, state, taking: state === "open",
  days_to_dispatch: 33, clock_red: false, actions: [], version: 1, created_at: "2026-12-01T00:00:00Z",
});
const stockRoutes: Route[] = [
  (u: string) =>
    u.includes("/v1/batches?")
      ? ([200, { items: [batch("a", "open"), batch("b", "dispatched"), batch("c", "being_made")], total: 3, page: 1, size: 20, totals: { open: 1, reserved: 8, due: 0 } }])
      : undefined,
  (u: string) => (u.includes("/v1/purchase-orders/running-low") ? ([200, { items: [], can_order: false }]) : undefined),
  (u: string) => (u.includes("/v1/purchase-orders?") ? ([200, { items: [], total: 2, amounts: false, can_manage: false }]) : undefined),
  (u: string) => (u.includes("/v1/barcodes?") ? ([200, { items: [], total: 5, counts: { none: 5, inhouse: 0, gs1: 0, replaced: 0 } }]) : undefined),
];

describe("Stock and batches (D5)", () => {
  it("lists only the moving batches, each opening itself, with every supply line for a buyer", async () => {
    granted = ["batches.view", "purchases.view", "catalog.view"];
    stubApi([...stockRoutes]);
    show(<StockCard />);
    expect((await screen.findByText("Ranch Hat a")).closest("a")).toHaveAttribute("href", "/batches/a");
    expect(screen.getByText("Ranch Hat c")).toBeInTheDocument();
    expect(screen.queryByText("Ranch Hat b")).toBeNull();
    // Each figure opens the batches it counts; none is due here, so the due figure stays away.
    expect(screen.getByText("1 taking pre-orders").closest("a")).toHaveAttribute("href", "/batches?show=open");
    expect(screen.getByText("8 pieces reserved").closest("a")).toHaveAttribute("href", "/batches?show=moving");
    expect(screen.queryByText(/due soon or late/)).toBeNull();
    expect((await screen.findByText("Orders on the way")).closest("a")).toHaveAttribute("href", "/purchase-orders?state=ordered");
    expect(await screen.findByText("2")).toBeInTheDocument();
    expect(screen.getByText("Without a barcode").closest("a")).toHaveAttribute("href", "/barcodes?tab=none");
  });

  it("leaves out the purchase lines for someone who may not look at purchase orders", async () => {
    granted = ["batches.view", "catalog.view"];
    const { calls } = stubApi([...stockRoutes]);
    show(<StockCard />);
    expect(await screen.findByText("Ranch Hat a")).toBeInTheDocument();
    expect(screen.queryByText("Sizes running low")).toBeNull();
    expect(screen.queryByText("Orders on the way")).toBeNull();
    expect(calls.some((c) => c.url.includes("/purchase-orders"))).toBe(false);
  });
});

const entry = (id: string, entity: string, action: string, via: string | null = null) => ({
  id, created_at: "2026-12-08T10:00:00Z", actor_label: "Akash", action, entity, entity_id: "x1", before: null, after: null, via,
});

describe("Team activity (D5)", () => {
  it("lists changes only, naming the app, each opening its record", async () => {
    granted = ["audit.view"];
    stubApi([
      (u) =>
        u.includes("/v1/audit?")
          ? [200, { items: [entry("1", "session", "auth.signed_in"), entry("2", "order", "order.held", "Claude Code"), entry("3", "mcp_tool", "mcp.tool_used"), entry("4", "mcp_approval", "mcp.approval_approved")], total: 3, page: 1, size: 100 }]
          : undefined,
    ]);
    show(<TeamActivity />);
    const line = await screen.findByText(/Akash, through Claude Code/);
    expect(line.closest("a")).toHaveAttribute("href", "/orders?open=x1");
    expect(screen.getAllByRole("listitem")).toHaveLength(1);
  });

  it("is not shown to people who may not read the audit log", () => {
    granted = ["dashboard.view"];
    const { container } = show(<TeamActivity />);
    expect(container).toBeEmptyDOMElement();
  });

  it("opens a record, else its page, else the log", () => {
    expect(changeHref({ entity: "product", entity_id: "p 1" })).toBe("/products/p%201");
    expect(changeHref({ entity: "media_asset", entity_id: "m1" })).toBe("/media");
    expect(changeHref({ entity: "product", entity_id: null })).toBe("/audit");
    expect(changeHref({ entity: "variant", entity_id: "v1" })).toBe("/audit");
  });
});

describe("System line (D5)", () => {
  it("names what needs a look, and nothing when all is fine", () => {
    expect(needsLook({ statusFailed: false })).toEqual([]);
    expect(needsLook({ statusFailed: true })).toEqual(["The server"]);
    // A check that could not be read is never "All fine".
    expect(needsLook({ statusFailed: false, servicesFailed: true, jobsFailed: true, outboxFailed: true })).toEqual(["Outside services", "Scheduled jobs", "Store updates"]);
    expect(
      needsLook({
        statusFailed: false,
        services: { can_fix: false, services: [{ key: "r", name: "Razorpay", state: "problem", what: "", count: 0 }, { key: "e", name: "Email", state: "ok", what: "", count: 0 }] },
        jobs: { scheduled: true, stopped_since: null, jobs: [{ name: "b", title: "Backups", every: "backup", last_ms: 0, last_outcome: "failed", last_reason: "", failed_day: 1 }] },
        outbox: { dead: 1, needs_attention: false },
      }),
    ).toEqual(["Razorpay", "Backups", "Store updates"]);
  });
});
