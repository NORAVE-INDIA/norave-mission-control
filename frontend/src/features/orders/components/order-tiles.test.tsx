import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";

import type { OrdersToday } from "../api/schemas";
import { OrderTiles, waited } from "./order-tiles";

let granted: string[] = [];
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor(...granted) }));
let data: OrdersToday | undefined;
vi.mock("../api/hooks", () => ({ useOrdersToday: () => ({ data, error: null }) }));

const base: OrdersToday = { orders: 3, money_paise: null, month_paise: null, to_pack: 2, oldest_wait_days: 4, late: 1, on_road_long: 0, road_days: 7, refunds: 1, refunds_paise: null };

beforeEach(() => {
  granted = ["orders.view"];
  data = base;
});

describe("OrderTiles", () => {
  it("shows money to the people who may see it", () => {
    granted = ["orders.view", "money.view"];
    data = { ...base, money_paise: 449700, month_paise: 1299900, refunds_paise: 149900 };
    render(<OrderTiles />);
    expect(screen.getByText("₹4,497")).toBeInTheDocument();
    expect(screen.getByText("₹12,999")).toBeInTheDocument();
    expect(screen.getByText("₹1,499")).toBeInTheDocument();
    expect(screen.getByText("The oldest paid 4 days ago")).toBeInTheDocument();
  });

  it("tells the others why the money is not shown, and still shows the counts", () => {
    render(<OrderTiles />);
    expect(screen.getAllByText("Only owners, admins and finance see money")).toHaveLength(2);
    expect(screen.queryByText(/₹/)).toBeNull();
    expect(screen.getByText("3")).toBeInTheDocument();
  });

  it("says when the queue is empty", () => {
    data = { ...base, to_pack: 0 };
    render(<OrderTiles />);
    expect(screen.getByText("Nothing waiting")).toBeInTheDocument();
  });

  it("counts the wait in days", () => {
    expect([0, 1, 12].map(waited)).toEqual(["today", "yesterday", "12 days ago"]);
  });
});
