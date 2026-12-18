import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { PaymentMark } from "./order-parts";

describe("PaymentMark", () => {
  it("names the method once paid, and keeps the whole sentence for screen readers (E10b)", () => {
    const { container } = render(<PaymentMark status="captured" method="test" />);
    expect(container.textContent).toContain("Simulator");
    expect(screen.getByText("Paid by the simulator")).toHaveClass("sr-only");
  });

  it("says a failed or missing payment plainly", () => {
    const { container, rerender } = render(<PaymentMark status="failed" method="" />);
    expect(container.textContent).toContain("Failed");
    rerender(<PaymentMark status="" method="" />);
    expect(container.textContent).toContain("Not paid");
  });
});
