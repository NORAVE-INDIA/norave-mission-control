import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { OrdersPart } from "./orders-part";

const order = { id: "o1", number: "NRV-1001", status: "shipped", test: false, total_paise: 249900, paid_at: "2026-12-02T09:30:00Z", return_state: "", return_exchange: false };

describe("OrdersPart", () => {
  it("shows the count, what they spent and each order opening the order", () => {
    render(<OrdersPart orders={{ count: 1, spent_paise: 249900, recent: [order, { ...order, id: "o2", number: "NRV-1002", test: true }] }} />);
    expect(screen.getByText("1 order")).toBeInTheDocument();
    expect(screen.getAllByText("₹2,499").length).toBeGreaterThan(0);
    const list = screen.getByRole("list", { name: "Orders of this person" });
    expect(within(list).getByRole("link", { name: /NRV-1001/ })).toHaveAttribute("href", "/orders?open=o1");
    expect(within(list).getByText("Test")).toBeInTheDocument();
    expect(within(list).getAllByText(/On its way, 2 Dec 2026, ₹2,499/)).toHaveLength(2);
  });

  it("marks an order with a return or exchange in progress", () => {
    render(<OrdersPart orders={{ count: 1, spent_paise: null, recent: [{ ...order, status: "delivered", return_state: "asked", return_exchange: true }] }} />);
    expect(screen.getByText("Asked to exchange")).toBeInTheDocument();
  });

  it("says why there is no money, and when nothing was bought", () => {
    render(<OrdersPart orders={{ count: 0, spent_paise: null, recent: [] }} />);
    expect(screen.getByText("Only owners, admins and finance see money")).toBeInTheDocument();
    expect(screen.getByText("Has not paid for an order yet.")).toBeInTheDocument();
    expect(screen.queryByText(/₹/)).toBeNull();
  });
});
