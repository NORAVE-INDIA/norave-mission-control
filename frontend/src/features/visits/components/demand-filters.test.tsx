import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { FiltersPanel, storeFilterHref } from "./demand-filters";

afterEach(() => vi.restoreAllMocks());

describe("What shoppers filter by", () => {
  it("shows each choice with its visits and opens the store's shop page with that choice on", async () => {
    const open = vi.spyOn(window, "open").mockReturnValue(null);
    render(
      <FiltersPanel
        rows={[
          { kind: "offers", label: "Deals", query: "offers=1", visits: 9 },
          { kind: "price", label: "₹1,000 to ₹3,000", query: "max_price=3000&min_price=1000", visits: 1 },
        ]}
      />,
    );
    expect(screen.getByRole("button", { name: /Deals, 9 visits/ })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: /₹1,000 to ₹3,000, 1 visit/ }));
    expect(open).toHaveBeenCalledWith(expect.stringMatching(/\/shop\?max_price=3000&min_price=1000$/), "_blank", "noopener,noreferrer");
  });

  it("says so when nobody filtered, and waits in the shape of its bars", () => {
    const { rerender, container } = render(<FiltersPanel rows={undefined} />);
    expect(container.querySelector("ul[aria-hidden]")).not.toBeNull();
    rerender(<FiltersPanel rows={[]} />);
    expect(screen.getByText("Nobody filtered a list in these days.")).toBeInTheDocument();
  });

  it("builds the store address with or without a choice", () => {
    expect(storeFilterHref("https://norave.in", "offers=1")).toBe("https://norave.in/shop?offers=1");
    expect(storeFilterHref("https://norave.in", "")).toBe("https://norave.in/shop");
  });
});
