import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";

import { monthStart, OrdersExport } from "./orders-export";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
const mutate = vi.fn();
vi.mock("../api/hooks", () => ({ useDownloadOrders: () => ({ mutate, reset: vi.fn(), isPending: false, error: null }) }));

beforeEach(() => {
  granted = ["orders.view"];
  mutate.mockReset();
});

describe("OrdersExport", () => {
  it("tells people without orders.export why there is no download", () => {
    render(<OrdersExport />);
    expect(screen.getByText("Only owners, admins and finance download orders.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Download/ })).toBeNull();
  });

  it("downloads this month without test orders, or with them when ticked", async () => {
    granted = ["orders.view", "orders.export"];
    render(<OrdersExport />);
    await userEvent.click(screen.getByRole("button", { name: "Download for the CA" }));
    await userEvent.click(screen.getByRole("checkbox", { name: "Include test orders" }));
    await userEvent.click(screen.getByRole("button", { name: "Download" }));
    const [ask] = mutate.mock.calls[0];
    expect(ask.withTest).toBe(true);
    expect(ask.from).toBe(monthStart(ask.to));
    expect(ask.from.endsWith("-01")).toBe(true);
  });
});
