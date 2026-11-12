import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { SearchPreview } from "@/components/shared/search-preview";

describe("SearchPreview", () => {
  it("shows the title, address and description as typed, on a computer and a phone", () => {
    render(<SearchPreview seoTitle="Felt hat" seoDescription="A wide brim hat." name="Name" description="Desc" slug="felt-hat" section="products" />);
    expect(screen.getAllByText("Felt hat")).toHaveLength(2);
    expect(screen.getAllByText("A wide brim hat.")).toHaveLength(2);
    expect(screen.getAllByText(/› products › felt-hat/)).toHaveLength(2);
    expect(screen.queryByText(/is used/)).not.toBeInTheDocument();
  });
  it("falls back to the name and the start of the description, and says so", () => {
    render(<SearchPreview seoTitle="" seoDescription="" name="Classic felt hat" description={"Soft felt. ".repeat(40)} slug="classic" section="collections" />);
    expect(screen.getAllByText("Classic felt hat")).toHaveLength(2);
    expect(screen.getByText("Nothing is filled in, so the name and the start of the description are used.")).toBeInTheDocument();
    expect(screen.getAllByText(/› collections › classic/)).toHaveLength(2);
  });
  it("cuts a long title and description with dots", () => {
    render(<SearchPreview seoTitle={"Word ".repeat(30)} seoDescription={"Sentence. ".repeat(40)} name="N" description="D" slug="s" section="products" />);
    for (const el of screen.getAllByText(/\.\.\.$/)) expect(el.textContent!.length).toBeLessThanOrEqual(155);
  });
});
