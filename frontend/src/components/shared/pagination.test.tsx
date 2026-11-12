import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { Pagination, pageCount } from "./pagination";

describe("pageCount", () => {
  it("is at least one page", () => {
    expect(pageCount(0, 20)).toBe(1);
    expect(pageCount(20, 20)).toBe(1);
    expect(pageCount(21, 20)).toBe(2);
  });
});

describe("Pagination", () => {
  it("says which entries are showing", () => {
    render(<Pagination page={2} size={20} total={45} onPageChange={() => undefined} onSizeChange={() => undefined} />);
    expect(screen.getByText("Showing 21 to 40 of 45")).toBeInTheDocument();
    expect(screen.getByText("2 of 3")).toBeInTheDocument();
  });
  it("handles an empty list", () => {
    render(<Pagination page={1} size={20} total={0} onPageChange={() => undefined} onSizeChange={() => undefined} />);
    expect(screen.getByText("Nothing to show")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Previous page" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Next page" })).toBeDisabled();
  });
  it("stops at the first and last page", () => {
    const { rerender } = render(<Pagination page={1} size={10} total={25} onPageChange={() => undefined} onSizeChange={() => undefined} />);
    expect(screen.getByRole("button", { name: "Previous page" })).toBeDisabled();
    rerender(<Pagination page={3} size={10} total={25} onPageChange={() => undefined} onSizeChange={() => undefined} />);
    expect(screen.getByRole("button", { name: "Next page" })).toBeDisabled();
  });
  it("goes to the next and previous page", async () => {
    const onPageChange = vi.fn();
    render(<Pagination page={2} size={10} total={50} onPageChange={onPageChange} onSizeChange={() => undefined} />);
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Next page" }));
    await user.click(screen.getByRole("button", { name: "Previous page" }));
    expect(onPageChange).toHaveBeenNthCalledWith(1, 3);
    expect(onPageChange).toHaveBeenNthCalledWith(2, 1);
  });
});
