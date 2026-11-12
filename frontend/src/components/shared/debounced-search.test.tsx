import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { DebouncedSearch } from "./debounced-search";

afterEach(() => vi.useRealTimers());

describe("DebouncedSearch", () => {
  it("searches once, 300 ms after typing stops", () => {
    vi.useFakeTimers();
    const onCommit = vi.fn();
    render(<DebouncedSearch value="" onCommit={onCommit} label="Search images" />);
    const box = screen.getByLabelText("Search images");
    fireEvent.change(box, { target: { value: "fe" } });
    act(() => void vi.advanceTimersByTime(200));
    fireEvent.change(box, { target: { value: "felt" } });
    act(() => void vi.advanceTimersByTime(299));
    expect(onCommit).not.toHaveBeenCalled();
    act(() => void vi.advanceTimersByTime(1));
    expect(onCommit).toHaveBeenCalledOnce();
    expect(onCommit).toHaveBeenCalledWith("felt");
  });

  it("clears at once and follows the address", () => {
    const onCommit = vi.fn();
    const { rerender } = render(<DebouncedSearch value="hat" onCommit={onCommit} label="Search images" />);
    expect(screen.getByLabelText("Search images")).toHaveValue("hat");
    fireEvent.click(screen.getByRole("button", { name: "Clear search" }));
    expect(onCommit).toHaveBeenCalledWith("");
    rerender(<DebouncedSearch value="belt" onCommit={onCommit} label="Search images" />);
    expect(screen.getByLabelText("Search images")).toHaveValue("belt");
  });

  it("keeps characters typed while the address catches up", () => {
    vi.useFakeTimers();
    const onCommit = vi.fn();
    const { rerender } = render(<DebouncedSearch value="" onCommit={onCommit} label="Search images" />);
    const box = screen.getByLabelText("Search images");
    fireEvent.change(box, { target: { value: "fe" } });
    act(() => void vi.advanceTimersByTime(300));
    expect(onCommit).toHaveBeenLastCalledWith("fe");
    // The person keeps typing while the address is still updating.
    fireEvent.change(box, { target: { value: "felt" } });
    rerender(<DebouncedSearch value="fe" onCommit={onCommit} label="Search images" />);
    expect(box).toHaveValue("felt");
    act(() => void vi.advanceTimersByTime(300));
    expect(onCommit).toHaveBeenLastCalledWith("felt");
    rerender(<DebouncedSearch value="felt" onCommit={onCommit} label="Search images" />);
    expect(box).toHaveValue("felt");
  });

  it("never trims what is shown, so a trailing space stays", () => {
    vi.useFakeTimers();
    const onCommit = vi.fn();
    const { rerender } = render(<DebouncedSearch value="" onCommit={onCommit} label="Search images" />);
    const box = screen.getByLabelText("Search images");
    fireEvent.change(box, { target: { value: "felt " } });
    act(() => void vi.advanceTimersByTime(300));
    expect(onCommit).toHaveBeenCalledWith("felt");
    rerender(<DebouncedSearch value="felt" onCommit={onCommit} label="Search images" />);
    expect(box).toHaveValue("felt ");
  });

  it("does not restart the timer when the parent passes a new onCommit", () => {
    vi.useFakeTimers();
    const first = vi.fn();
    const second = vi.fn();
    const { rerender } = render(<DebouncedSearch value="" onCommit={first} label="Search images" />);
    fireEvent.change(screen.getByLabelText("Search images"), { target: { value: "hat" } });
    act(() => void vi.advanceTimersByTime(200));
    rerender(<DebouncedSearch value="" onCommit={second} label="Search images" />);
    act(() => void vi.advanceTimersByTime(100));
    expect(first).not.toHaveBeenCalled();
    expect(second).toHaveBeenCalledWith("hat");
  });
});
