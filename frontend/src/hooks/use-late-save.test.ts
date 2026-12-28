import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { useLateSave } from "./use-late-save";

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

describe("useLateSave", () => {
  it("shows every move at once and saves the last one only", () => {
    const save = vi.fn();
    const { result } = renderHook(() => useLateSave<number>(50, save));
    act(() => result.current[1](55));
    act(() => result.current[1](60));
    expect(result.current[0]).toBe(60);
    act(() => void vi.advanceTimersByTime(400));
    expect(save).toHaveBeenCalledTimes(1);
    expect(save.mock.calls[0][0]).toBe(60);
  });

  it("goes back to the saved value when the last save is answered, not an earlier one", () => {
    const done: (() => void)[] = [];
    const { result } = renderHook(() => useLateSave<number>(50, (_v, d) => void done.push(d)));
    act(() => result.current[1](60, 0));
    act(() => void vi.advanceTimersByTime(0));
    act(() => result.current[1](70, 0));
    act(() => void vi.advanceTimersByTime(0));
    act(() => done[0]());
    expect(result.current[0]).toBe(70);
    act(() => done[1]());
    expect(result.current[0]).toBe(50);
  });

  it("saves what is still waiting when the person leaves", () => {
    const save = vi.fn();
    const { result, unmount } = renderHook(() => useLateSave<number>(50, save));
    act(() => result.current[1](65));
    unmount();
    expect(save).toHaveBeenCalledTimes(1);
    expect(save.mock.calls[0][0]).toBe(65);
  });
});
