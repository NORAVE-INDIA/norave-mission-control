import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { StockBadge, leftText, stockLabel } from "./stock-badge";

describe("stock badge", () => {
  it("words each state", () => {
    expect(stockLabel("none")).toBe("No stock");
    expect(stockLabel("low")).toBe("Low stock");
    expect(stockLabel("ok")).toBe("In stock");
    expect(stockLabel("no_variants")).toBe("No variants");
  });
  it("says how many are left for low and no stock only", () => {
    expect(leftText("none", 0)).toBe("0 left");
    expect(leftText("low", 3)).toBe("3 left");
    expect(leftText("ok", 40)).toBe("");
    expect(leftText("low")).toBe("");
  });
  it("renders the words", () => {
    render(<StockBadge state="low" />);
    expect(screen.getByText("Low stock")).toBeInTheDocument();
  });
});
