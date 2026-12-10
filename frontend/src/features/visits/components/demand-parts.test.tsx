import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { ReviewsCell, starsText } from "./demand-parts";

let catalog = true;
vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => ({ can: (p: string) => p !== "catalog.view" || catalog }) }));

describe("the Reviews column on Demand", () => {
  it("says the average in words, nothing without reviews", () => {
    expect(starsText(4.66)).toBe("4.7 on average");
    expect(starsText(null)).toBe("");
  });

  it("opens the piece's shown reviews for someone who may see them", () => {
    catalog = true;
    render(<ReviewsCell id="p1" reviews={3} stars={4.7} thin={false} />);
    expect(screen.getByRole("link", { name: "Open the 3 shown reviews, 4.7 on average" })).toHaveAttribute("href", "/reviews?tab=shown&product=p1");
    expect(screen.getByText("4.7 on average")).toBeInTheDocument();
  });

  it("is a plain number without reviews or without the Reviews page", () => {
    catalog = true;
    const { rerender } = render(<ReviewsCell id="p1" reviews={0} stars={null} thin={false} />);
    expect(screen.queryByRole("link")).toBeNull();
    catalog = false;
    rerender(<ReviewsCell id="p1" reviews={2} stars={5} thin={false} />);
    expect(screen.queryByRole("link")).toBeNull();
    expect(screen.getByText("5.0 on average")).toBeInTheDocument();
  });
});
