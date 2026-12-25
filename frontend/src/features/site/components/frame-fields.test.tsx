import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { sessionFor } from "@/features/catalog/test/fixtures";

import { frameSchema } from "../api/schemas";
import { FRAME_KEYS } from "../lib/brand-form";
import { FrameFields } from "./frame-fields";

vi.mock("@/features/auth/components/session-provider", () => ({ useSession: () => sessionFor("content.edit") }));

describe("New store words", () => {
  it("shows every word once, under the heading of where the new store shows it", () => {
    const blank = frameSchema.parse({});
    const { container } = render(<FrameFields values={blank} errors={{}} disabled={false} onChange={() => {}} defaults={{ ...blank, dock_offers: "Deals", delivery_read: "Read in full", preorder_promise: "Paid in full today. If the batch is not made, every rupee comes back to you." }} />);
    const shown = [...container.querySelectorAll("[data-site-field]")].map((el) => el.getAttribute("data-site-field"));
    expect(shown.sort()).toEqual(FRAME_KEYS.map((k) => `frame.${k}`).sort());
    for (const g of ["Dock and search", "Home page", "Notes on a piece", "Product page, Delivery and returns", "Pre-orders", "Journal"]) expect(screen.getByRole("group", { name: g })).toBeInTheDocument();
    expect(screen.getByLabelText("Deals button")).toHaveAttribute("placeholder", "Deals");
    expect(screen.getByLabelText("Words before the links")).toHaveAttribute("placeholder", "Read in full");
  });

  it("gives the pre-order promise two lines, so the whole sentence shows, and keeps it to one line of words (U6)", () => {
    const onChange = vi.fn();
    render(<FrameFields values={frameSchema.parse({})} errors={{}} disabled={false} onChange={onChange} />);
    const box = screen.getByLabelText("Pre-order promise");
    expect(box.tagName).toBe("TEXTAREA");
    expect(screen.getByText(/0 of 120/)).toBeInTheDocument();
    fireEvent.change(box, { target: { value: "Paid in full today.\nEvery rupee back." } });
    expect(onChange).toHaveBeenCalledWith(expect.objectContaining({ preorder_promise: "Paid in full today. Every rupee back." }));
  });
});
