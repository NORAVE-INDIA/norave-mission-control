import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { UserRound } from "lucide-react";
import { describe, expect, it, vi } from "vitest";

vi.mock("next/navigation", () => ({ usePathname: () => "/orders" }));

import { PageHeader } from "./page-header";
import { splitNote } from "./page-header-parts";

describe("splitNote", () => {
  it("keeps the first sentence and the rest apart", () => {
    expect(splitNote("Codes shoppers type in the bag. A code is live as soon as it is saved.")).toEqual(["Codes shoppers type in the bag.", "A code is live as soon as it is saved."]);
    expect(splitNote("One line only")).toEqual(["One line only", ""]);
    expect(splitNote("Prices like ₹1,499.")).toEqual(["Prices like ₹1,499.", ""]);
  });
});

describe("PageHeader", () => {
  it("shows the page's menu icon and one line, with the rest behind More (E10a)", async () => {
    const { container } = render(<PageHeader title="Orders" description="Every order. Paid ones first, then the rest." />);
    expect(screen.getByRole("heading", { name: "Orders" })).toBeInTheDocument();
    expect(container.querySelector("svg")).not.toBeNull();
    expect(screen.getByText("Every order.")).toBeInTheDocument();
    expect(screen.queryByText("Paid ones first, then the rest.")).toBeNull();
    const more = screen.getByRole("button", { name: /More/ });
    expect(more).toHaveAttribute("aria-expanded", "false");
    await userEvent.click(more);
    expect(screen.getByText("Paid ones first, then the rest.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Less/ })).toHaveAttribute("aria-expanded", "true");
  });

  it("takes its own icon for a page outside the menu (E10e)", () => {
    const { container } = render(<PageHeader title="Your account" icon={UserRound} />);
    expect(container.querySelector("svg.lucide-user-round")).not.toBeNull();
  });

  it("has no More for a one sentence note", () => {
    render(<PageHeader title="Orders" description="Every order." />);
    expect(screen.queryByRole("button")).toBeNull();
  });
});
