import { act, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { RevealedValue } from "./revealed-value";

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

describe("RevealedValue", () => {
  it("shows the value with a countdown that ticks down", () => {
    render(<RevealedValue revealed={{ value: "sk_live_123", notes: null }} onHide={() => undefined} />);
    expect(screen.getByTestId("revealed-value")).toHaveTextContent("sk_live_123");
    expect(screen.getByTestId("reveal-countdown")).toHaveTextContent("Hides in 30 seconds");
    act(() => void vi.advanceTimersByTime(10_000));
    expect(screen.getByTestId("reveal-countdown")).toHaveTextContent("Hides in 20 seconds");
    expect(screen.getByRole("button", { name: /copy/i })).toBeInTheDocument();
  });

  it("hides itself after 30 seconds, once", () => {
    const onHide = vi.fn();
    render(<RevealedValue revealed={{ value: "secret" }} onHide={onHide} />);
    act(() => void vi.advanceTimersByTime(29_000));
    expect(onHide).not.toHaveBeenCalled();
    act(() => void vi.advanceTimersByTime(2_000));
    expect(onHide).toHaveBeenCalledTimes(1);
    act(() => void vi.advanceTimersByTime(60_000));
    expect(onHide).toHaveBeenCalledTimes(1);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("clears its timer when it goes away early", () => {
    const onHide = vi.fn();
    const { unmount } = render(<RevealedValue revealed={{ value: "secret" }} onHide={onHide} />);
    expect(vi.getTimerCount()).toBeGreaterThan(0);
    unmount();
    expect(vi.getTimerCount()).toBe(0);
    act(() => void vi.advanceTimersByTime(60_000));
    expect(onHide).not.toHaveBeenCalled();
  });

  it("shows notes only when there are some", () => {
    const { rerender } = render(<RevealedValue revealed={{ value: "v", notes: "from the dashboard" }} onHide={() => undefined} />);
    expect(screen.getByText("from the dashboard")).toBeInTheDocument();
    rerender(<RevealedValue revealed={{ value: "v", notes: "  " }} onHide={() => undefined} />);
    expect(screen.queryByText("Notes")).not.toBeInTheDocument();
  });
});
