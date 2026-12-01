import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubApi } from "@/test/api-mock";

import { GstReturnsView, recentMonths } from "./gst-returns-view";

vi.mock("next/navigation", () => ({ useRouter: () => ({ replace: vi.fn() }), usePathname: () => "/invoices/gst-returns", useSearchParams: () => new URLSearchParams() }));
afterEach(() => vi.unstubAllGlobals());

const tax = { taxable_paise: 100000, igst_paise: 5000, cgst_paise: 0, sgst_paise: 0 };
const MONTH = {
  month: "2026-12",
  invoices: 1,
  total: tax,
  b2b: [],
  b2cl: [],
  b2cs: [{ place_of_supply: "07", place_name: "Delhi", rate_bp: 500, ...tax }],
  nil: [],
  hsn_b2b: [],
  hsn_b2c: [{ hsn: "6505", description: "Hats", unit: "NOS", quantity: 1, rate_bp: 500, total_paise: 105000, ...tax }],
  docs: [{ nature: "Receipt voucher", from: "RCT-26-27-00001", to: "RCT-26-27-00003", total: 3, cancelled: 0 }],
  gstr3b: { taxable: tax, nil_paise: 0, unregistered: [{ place_of_supply: "07", place_name: "Delhi", taxable_paise: 100000, igst_paise: 5000 }] },
};

describe("GST returns", () => {
  it("offers this month and the eleven before it, newest first, never before 2025", () => {
    const m = recentMonths(new Date("2026-12-02T10:00:00Z"));
    expect(m[0]).toEqual({ value: "2026-12", label: "December 2026" });
    expect(m).toHaveLength(12);
    expect(recentMonths(new Date("2025-02-10T10:00:00Z")).map((x) => x.value)).toEqual(["2025-02", "2025-01"]);
  });

  it("leads with the month's tiles, then 3B and the GSTR-1 tables, with none shown plainly", async () => {
    stubApi([(url) => (url.includes("/v1/finance/gst-returns?month=") ? ([200, MONTH] as [number, unknown]) : undefined)]);
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <GstReturnsView />
      </QueryClientProvider>,
    );
    expect(screen.getByLabelText("Loading the month")).toBeInTheDocument();
    expect(await screen.findByText("GST on sales")).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "GSTR-3B" })).toBeInTheDocument();
    const small = screen.getByRole("region", { name: "Other shopper sales" });
    expect(within(small).getAllByText("07 Delhi").length).toBeGreaterThan(0);
    expect(within(screen.getByRole("region", { name: "Business buyers" })).getByText("None this month.")).toBeInTheDocument();
    expect(within(screen.getByRole("region", { name: "Documents issued" })).getAllByText("RCT-26-27-00001").length).toBeGreaterThan(0);
    expect(screen.getByRole("button", { name: "Download GSTR-1 files" })).toBeEnabled();
  });
});
