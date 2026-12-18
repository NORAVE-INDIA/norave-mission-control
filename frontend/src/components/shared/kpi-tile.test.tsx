import { Wallet } from "lucide-react";
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { KpiTile } from "./kpi-tile";

describe("KpiTile", () => {
  it("opens the page its number comes from", () => {
    render(<KpiTile icon={Wallet} href="/orders?status=paid" label="To pack" value="3" />);
    expect(screen.getByRole("link", { name: /To pack/ })).toHaveAttribute("href", "/orders?status=paid");
  });

  it("is plain when the person may not open that page", () => {
    render(<KpiTile icon={Wallet} label="Open complaints" value="2" />);
    expect(screen.queryByRole("link")).toBeNull();
    expect(screen.getByText("2")).toBeInTheDocument();
  });

  it("still opens its page when the number could not load", () => {
    render(<KpiTile icon={Wallet} href="/live" label="Live now" value={null} emptyText="Could not load" />);
    expect(screen.getByRole("link", { name: /Could not load/ })).toHaveAttribute("href", "/live");
  });
});
