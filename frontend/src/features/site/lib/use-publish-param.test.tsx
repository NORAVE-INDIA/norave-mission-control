import { renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { usePublishParam } from "./use-publish-param";

const replace = vi.fn();
let search = "";
vi.mock("next/navigation", () => ({ useRouter: () => ({ replace }), usePathname: () => "/pages/home", useSearchParams: () => new URLSearchParams(search) }));

beforeEach(() => {
  replace.mockClear();
  search = "";
});

describe("usePublishParam", () => {
  it("opens the dialog once and removes the parameter", () => {
    search = "publish=1";
    const open = vi.fn();
    const { rerender } = renderHook(() => usePublishParam(true, open));
    rerender();
    expect(open).toHaveBeenCalledTimes(1);
    expect(replace).toHaveBeenCalledWith("/pages/home");
  });
  it("keeps the other parameters", () => {
    search = "publish=1&tab=x";
    renderHook(() => usePublishParam(true, vi.fn()));
    expect(replace).toHaveBeenCalledWith("/pages/home?tab=x");
  });
  it("does nothing without the parameter", () => {
    const open = vi.fn();
    renderHook(() => usePublishParam(true, open));
    expect(open).not.toHaveBeenCalled();
    expect(replace).not.toHaveBeenCalled();
  });
  it("only accepts publish=1", () => {
    search = "publish=0";
    const open = vi.fn();
    renderHook(() => usePublishParam(true, open));
    expect(open).not.toHaveBeenCalled();
  });
  it("clears the parameter but stays closed when publishing is not possible", () => {
    search = "publish=1";
    const open = vi.fn();
    renderHook(() => usePublishParam(false, open));
    expect(open).not.toHaveBeenCalled();
    expect(replace).toHaveBeenCalledWith("/pages/home");
  });
  it("opens again for a second publish link on the same mounted editor", () => {
    search = "publish=1";
    const open = vi.fn();
    const { rerender } = renderHook(() => usePublishParam(true, open));
    search = "";
    rerender();
    search = "publish=1";
    rerender();
    expect(open).toHaveBeenCalledTimes(2);
  });
});
