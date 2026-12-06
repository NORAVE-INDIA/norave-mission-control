import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { product } from "../test/fixtures";
import { CostsSection } from "./costs-section";

afterEach(() => vi.unstubAllGlobals());

// Finance: sees costs and money, so the section links to what the product earned (13b).
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => ({ can: () => true }) }));

const row = (over: Record<string, unknown>) => ({
  id: "c1", variant_id: "v1", cost_paise: 85000, vendor_id: "ven1", vendor_name: "Agra Tannery", starts_on: "2026-12-01", ends_on: "", note: "",
  created_by_name: "Simran", created_at: "2026-12-01T06:00:00Z", replaced_at: null, ...over,
});

const costs = {
  items: [
    row({}),
    row({ id: "c0", cost_paise: 90000, starts_on: "2026-12-01", replaced_at: "2026-12-01T07:00:00Z" }),
    row({ id: "c-1", cost_paise: 80000, starts_on: "2026-11-01", ends_on: "2026-12-01", vendor_name: "" }),
  ],
  vendors: [{ id: "ven1", name: "Agra Tannery" }],
  can_manage: true,
};

function show(answer: (init?: RequestInit) => Response) {
  const fetchMock = vi.fn((_url: string, init?: RequestInit) => Promise.resolve(answer(init)));
  vi.stubGlobal("fetch", fetchMock);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false }, mutations: { retry: false } } })}>
      <CostsSection product={product()} />
    </QueryClientProvider>,
  );
  return fetchMock;
}

const ok = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

describe("CostsSection", () => {
  it("shows each size's cost in force, its vendor and since when, and Not set for a size without one", async () => {
    show(() => ok(costs));
    const table = await screen.findByRole("table", { name: "Purchase cost by size" });
    expect(within(table).getByText("₹850")).toBeInTheDocument();
    expect(within(table).getByText("Agra Tannery")).toBeInTheDocument();
    expect(within(table).getByText("1 Dec 2026")).toBeInTheDocument();
    expect(within(table).getByText("Not set")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "See what it earned" }).getAttribute("href")).toBe("/margin?range=365&by=sizes&product=p1");
  });

  it("History lists every cost of the size, the corrected one marked", async () => {
    const user = userEvent.setup();
    show(() => ok(costs));
    const table = await screen.findByRole("table", { name: "Purchase cost by size" });
    await user.click(within(table).getAllByRole("button", { name: "History" })[0]);
    const list = await screen.findByRole("list", { name: "Purchase cost history" });
    expect(within(list).getAllByRole("listitem")).toHaveLength(3);
    expect(within(list).getByText("Corrected")).toBeInTheDocument();
    expect(within(list).getByText("From 1 Nov 2026 until 1 Dec 2026")).toBeInTheDocument();
  });

  it("Set cost sends the sizes, the cost in paise, the vendor and the day, and shows a refusal on the From field", async () => {
    const user = userEvent.setup();
    const fetchMock = show((init) =>
      init?.method === "POST" ? ok({ error: { code: "VALIDATION", message: "Please check the highlighted fields.", fields: { starts_on: "NRV-HAT-M-TAN already has a cost from 1 Dec 2026. Pick that day or a later one." } } }, 422) : ok(costs),
    );
    await screen.findByRole("table", { name: "Purchase cost by size" });
    await user.click(screen.getByRole("button", { name: "Set cost" }));
    await user.type(screen.getByLabelText("Cost of one piece"), "875");
    await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Set cost" }));
    expect(await screen.findByText(/already has a cost from 1 Dec 2026/)).toBeInTheDocument();
    const post = fetchMock.mock.calls.find(([, init]) => init?.method === "POST");
    const body = JSON.parse(String(post?.[1]?.body));
    expect(body).toMatchObject({ variant_ids: ["v1", "v2"], cost_paise: 87500, vendor_id: "ven1", note: "" });
    expect(body.starts_on).toMatch(/^\d{4}-\d{2}-\d{2}$/);
  });
});
