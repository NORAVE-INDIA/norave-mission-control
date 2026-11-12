import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import type { DiffChange } from "@/features/publish/api/schemas";

import { DiffView } from "./diff-view";

const text: DiffChange = { field: "description", label: "Description", kind: "text", before: "Old words", after: "New words" };
const img = (id: string, alt: string) => ({ asset_id: id, alt_text: alt, thumb_url: `https://img.test/${id}.webp` });

describe("DiffView", () => {
  it("shows before and after of text with a word marker as well as the styling", () => {
    render(<DiffView changes={[text]} unchangedCount={0} />);
    expect(screen.getByRole("heading", { name: "Description" })).toBeInTheDocument();
    expect(screen.getByText("Before (removed)")).toBeInTheDocument();
    expect(screen.getByText("After (added)")).toBeInTheDocument();
    expect(screen.getByText("Old words")).toHaveClass("line-through");
    expect(screen.getByText("New words")).not.toHaveClass("line-through");
  });

  it("stacks on a phone and goes side by side from tablet up", () => {
    const { container } = render(<DiffView changes={[text]} unchangedCount={0} />);
    expect(container.querySelector(".md\\:grid-cols-2")).not.toBeNull();
  });

  it("shows numbers and lists as text, and an empty value as Empty", () => {
    render(<DiffView changes={[{ field: "gst", label: "GST rate", kind: "number", before: 5, after: 18 }, { field: "sizes", label: "Sizes", kind: "list", before: ["M"], after: ["M", "L"] }, { field: "care", label: "Care phone", kind: "text", before: "", after: "98765" }]} unchangedCount={0} />);
    expect(screen.getByText("18")).toBeInTheDocument();
    expect(screen.getByText("M, L")).toBeInTheDocument();
    expect(screen.getByText("Empty")).toBeInTheDocument();
  });

  it("labels added, removed and moved pictures in words", () => {
    const change: DiffChange = { field: "images", label: "Images", kind: "image", before: [img("a", "Front"), img("b", "Side"), img("c", "Back")], after: [img("c", "Back"), img("a", "Front"), img("d", "New")] };
    render(<DiffView changes={[change]} unchangedCount={0} />);
    expect(screen.getByText("Added")).toBeInTheDocument();
    expect(screen.getByText("Removed")).toBeInTheDocument();
    expect(screen.getAllByText("Moved").length).toBe(2);
    expect(screen.getByText("New")).toBeInTheDocument();
  });

  it("shortens text over 300 characters until Show all is pressed", async () => {
    const user = userEvent.setup();
    const long = "word ".repeat(100).trim();
    render(<DiffView changes={[{ ...text, before: "", after: long }]} unchangedCount={0} />);
    expect(screen.queryByText(long)).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Show all" }));
    expect(screen.getByText(long)).toBeInTheDocument();
  });

  it("says there are no differences and counts the unchanged fields", () => {
    render(<DiffView changes={[]} unchangedCount={12} />);
    expect(screen.getByText("No differences.")).toBeInTheDocument();
    expect(screen.getByText("12 fields unchanged")).toBeInTheDocument();
  });
});
