import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { error, stubApi } from "@/test/api-mock";

import { VendorsView } from "./vendors-view";

const perms = vi.hoisted(() => ({ list: ["vendors.view", "vendors.manage", "expenses.view"] }));
const address = vi.hoisted(() => ({ q: "" }));
vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn(), replace: (url: string) => (address.q = url.split("?")[1] ?? "") }),
  usePathname: () => "/vendors",
  useSearchParams: () => new URLSearchParams(address.q),
}));
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => ({ can: (p: string) => perms.list.includes(p) }) }));

const list = {
  items: [
    { id: "v1", name: "Agra Leather Works", gstin: "09AAGCP2846L1ZY", makes: "Belts and wallets", phone: "+91 98765 43210", active: true },
    { id: "v2", name: "Old Tannery", gstin: "", makes: "", phone: "", active: false },
  ],
  total: 2,
};
const vendor = (over: Record<string, unknown> = {}) => ({
  id: "v1", name: "Agra Leather Works", gstin: "09AAGCP2846L1ZY", makes: "Belts and wallets", phone: "", email: "", notes: "", active: true,
  lead_id: "", lead_name: "", version: 1, created_by_name: "QA Owner", created_at: "2026-12-05T10:00:00Z", updated_by_name: "QA Owner",
  updated_at: "2026-12-05T10:00:00Z", spend: { total_paise: 125000, expenses: 1, recent: [{ id: "e1", expense_date: "2026-12-05", total_paise: 125000, category_name: "Stock", description: "Belts" }] },
  purchase_orders: null, can_change: true, ...over,
});

function show() {
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <VendorsView />
    </QueryClientProvider>,
  );
}

afterEach(() => {
  vi.unstubAllGlobals();
  address.q = "";
  perms.list = ["vendors.view", "vendors.manage", "expenses.view"];
});

// Phase 11a: the vendors, a switched off one marked; finance adds one, and a name already taken offers to open that
// vendor; someone who only reads vendors is told who changes them and has no save.
describe("VendorsView", () => {
  it("lists vendors and adds one, offering the vendor that already has the name", async () => {
    const user = userEvent.setup();
    const { calls } = stubApi([
      (url, init) => (init.method === "POST" ? error(422, "VALIDATION", "Please check the highlighted fields.", { name: "There is already a vendor with this name.", other_id: "v1" }) : undefined),
      () => [200, list],
    ]);
    show();
    const table = await screen.findByRole("table", { name: "Vendors" });
    expect(within(table).getByText("Agra Leather Works")).toBeInTheDocument();
    expect(within(table).getByText("Switched off")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "New vendor" }));
    await user.type(screen.getByLabelText("Name"), "agra leather works");
    await user.click(screen.getByRole("button", { name: "Add vendor" }));
    expect(await screen.findByText("There is already a vendor with this name.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Open that vendor" })).toBeInTheDocument();
    const body = JSON.parse(String(calls.find((c) => c.init.method === "POST")!.init.body));
    expect(body).toMatchObject({ version: 0, name: "agra leather works", active: true });
  });

  it("shows what was spent, and tells someone who only reads who changes vendors", async () => {
    perms.list = ["vendors.view"];
    address.q = "vendor=v1";
    stubApi([(url) => (url.includes("/v1/vendors/v1") ? [200, vendor({ can_change: false, spend: null })] : [200, list])]);
    show();
    expect(await screen.findByText("Only owners, admins and finance add or change vendors.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Save vendor" })).toBeNull();
    expect(screen.queryByText("Spent with them")).toBeNull();
    expect(screen.getByText("Owners, admins and finance add vendors.")).toBeInTheDocument();
  });

  it("links the latest expenses with a vendor for people who see expenses", async () => {
    address.q = "vendor=v1";
    stubApi([(url) => (url.includes("/v1/vendors/v1") ? [200, vendor()] : [200, list])]);
    show();
    expect(await screen.findByText("Spent with them")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /Belts/ })).toHaveAttribute("href", "/expenses?expense=e1");
  });
});
