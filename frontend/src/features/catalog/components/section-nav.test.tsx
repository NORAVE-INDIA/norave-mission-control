import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import { sectionsFor } from "../lib/readiness";
import { SectionMenu } from "./section-nav";

describe("SectionMenu", () => {
  it("names the heading and section you are in, opens every section under its heading, and closes on a pick", async () => {
    const user = userEvent.setup();
    render(<SectionMenu active="seo" sections={sectionsFor(() => false)} />);
    const trigger = screen.getByRole("button", { name: /Shopper details, SEO/ });
    await user.click(trigger);
    const menu = await screen.findByRole("dialog", { name: "Sections" });
    expect(within(menu).getByText("Essentials")).toBeInTheDocument();
    expect(within(menu).getByText("Stock and batches")).toBeInTheDocument();
    // A heading holding one section is named by the section alone, never twice.
    expect(within(menu).getAllByText("Tax and legal")).toHaveLength(1);
    expect(within(menu).queryByRole("link", { name: "Purchase cost" })).not.toBeInTheDocument();
    expect(within(menu).getByRole("link", { name: "SEO" })).toHaveAttribute("aria-current", "location");
    await user.click(within(menu).getByRole("link", { name: "Stock" }));
    expect(screen.queryByRole("dialog", { name: "Sections" })).not.toBeInTheDocument();
  });

  it("shows a lone section without its heading's name on the button", () => {
    render(<SectionMenu active="amazon" sections={sectionsFor(() => false)} />);
    expect(screen.getByRole("button")).toHaveTextContent(/^Amazon$/);
  });
});
