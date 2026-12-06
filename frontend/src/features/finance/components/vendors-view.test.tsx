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
    { id: "v1", name: "Agra Leather Works", gstin: "09AAGCP2846L1ZY", makes: "Belts and wallets", phone: "+91 98765 43210", active: true, bis: { state: "ending", until: "2026-12-20" } },
    { id: "v2", name: "Old Tannery", gstin: "", makes: "", phone: "", active: false, bis: null },
  ],
  total: 2,
};
const vendor = (over: Record<string, unknown> = {}) => ({
  id: "v1", name: "Agra Leather Works", gstin: "09AAGCP2846L1ZY", makes: "Belts and wallets", phone: "", email: "", notes: "", active: true,
  lead_id: "", lead_name: "", version: 1, created_by_name: "QA Owner", created_at: "2026-12-05T10:00:00Z", updated_by_name: "QA Owner",
  updated_at: "2026-12-05T10:00:00Z", spend: { total_paise: 125000, expenses: 1, recent: [{ id: "e1", expense_date: "2026-12-05", total_paise: 125000, category_name: "Stock", description: "Belts" }] },
  purchase_orders: null, can_change: true, licences: null, bis: null, can_change_licences: false, ...over,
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

  it("lists BIS licences with their state and file, and adds one in a form for people who change them", async () => {
    address.q = "vendor=v1";
    const user = userEvent.setup();
    const licence = { id: "l1", number: "CM/L 1234567", standard: "IS 17043", covers: "Leather boots", valid_from: "2026-01-01", valid_until: "2026-12-20",
      state: "ending", file_kind: "pdf", file_name: "licence.pdf", version: 1, created_by_name: "QA Finance", created_at: "2026-12-06T06:00:00Z",
      updated_by_name: "QA Finance", updated_at: "2026-12-06T06:00:00Z" };
    const { calls } = stubApi([
      (url, init) => (url.includes("/licences") && init.method === "POST" ? error(422, "VALIDATION", "Please check the highlighted fields.", { number: "This licence number is already on Old Tannery." }) : undefined),
      (url) => (url.includes("/v1/vendors/v1") ? [200, vendor({ licences: [licence], bis: { state: "ending", until: "2026-12-20" }, can_change_licences: true })] : [200, list]),
    ]);
    show();
    const part = await screen.findByRole("region", { name: "BIS licences" });
    expect(within(part).getByText("CM/L 1234567")).toBeInTheDocument();
    expect(within(part).getByText("Ending soon")).toBeInTheDocument();
    expect(within(part).getByRole("link", { name: /Open the licence/ })).toHaveAttribute("href", expect.stringContaining("/v1/vendors/v1/licences/l1/file"));
    expect(screen.getAllByText("BIS ending").length).toBeGreaterThan(0);
    await user.click(within(part).getByRole("button", { name: "Add a licence" }));
    const dialog = await screen.findByRole("dialog", { name: /Add a BIS licence/ });
    await user.type(within(dialog).getByLabelText("Licence number"), "cm/l 1234567");
    await user.click(within(dialog).getByRole("button", { name: "Add licence" }));
    expect(await within(dialog).findByText("This licence number is already on Old Tannery.")).toBeInTheDocument();
    expect(calls.some((c) => c.url.endsWith("/v1/vendors/v1/licences") && c.init.method === "POST")).toBe(true);
  });

  it("shows operations the licences without a way to change them", async () => {
    perms.list = ["vendors.view", "purchases.view"];
    address.q = "vendor=v1";
    stubApi([(url) => (url.includes("/v1/vendors/v1") ? [200, vendor({ can_change: false, spend: null, licences: [], bis: { state: "none", until: "" } })] : [200, list])]);
    show();
    const part = await screen.findByRole("region", { name: "BIS licences" });
    expect(within(part).getByText(/No BIS licence on record/)).toBeInTheDocument();
    expect(within(part).getByText("Owners, admins and finance add and change licences.")).toBeInTheDocument();
    expect(within(part).queryByRole("button", { name: "Add a licence" })).toBeNull();
  });
});
