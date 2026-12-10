import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { TABS, TAB_GROUPS } from "../lib/orders";
import { OrderTabs } from "./order-tabs";

describe("the Orders lists", () => {
  it("puts every list in one named group, each with its icon and a quiet count, and a tap opens it", async () => {
    const onChange = vi.fn();
    render(<OrderTabs value="paid" counts={{ paid: 1284, refunded: 2 }} onChange={onChange} />);

    const sending = screen.getByRole("group", { name: "Orders: Sending" });
    const closed = screen.getByRole("group", { name: "Orders: Delivered and closed" });
    expect(within(sending).getAllByRole("button").map((b) => b.textContent)).toEqual(["To pack, 1,284", "Asked to cancel", "Packed", "On hold", "On its way"]);
    expect(within(closed).getAllByRole("button").map((b) => b.textContent)).toEqual(["Delivered", "Return requests", "Cancelled", "Returned", "Refunded, 2", "All"]);
    expect(screen.getAllByRole("button")).toHaveLength(TABS.length);
    for (const b of screen.getAllByRole("button")) expect(b.querySelector("svg")).not.toBeNull();
    expect(new Set(TABS.map((t) => t.group))).toEqual(new Set(TAB_GROUPS.map((g) => g.group)));

    expect(screen.getByRole("button", { name: /To pack/ })).toHaveAttribute("aria-pressed", "true");
    await userEvent.click(screen.getByRole("button", { name: /To pack/ }));
    expect(onChange).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole("button", { name: /Refunded/ }));
    expect(onChange).toHaveBeenCalledWith("refunded");
  });
});
