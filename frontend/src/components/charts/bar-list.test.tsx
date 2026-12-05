import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { BarList } from "./bar-list";

const items = [
  { key: "m", label: "Marketing", value: 120000, valueText: "₹1,200", hint: "1 expense" },
  { key: "s", label: "Software and tools", value: 75000, valueText: "₹750", hint: "2 expenses" },
];

describe("BarList", () => {
  it("names each bar with its amount and opens it on a tap", async () => {
    const onSelect = vi.fn();
    render(<BarList label="Spent by category" items={items} onSelect={onSelect} />);
    expect(screen.getByRole("list", { name: "Spent by category" })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Software and tools, ₹750, 2 expenses" }));
    expect(onSelect).toHaveBeenCalledWith("s");
  });

  it("marks the chosen bar", () => {
    render(<BarList label="Spent by category" items={items} selected="m" onSelect={() => {}} />);
    expect(screen.getByRole("button", { name: /Marketing/ })).toHaveAttribute("aria-pressed", "true");
    expect(screen.getByRole("button", { name: /Software/ })).toHaveAttribute("aria-pressed", "false");
  });
});
