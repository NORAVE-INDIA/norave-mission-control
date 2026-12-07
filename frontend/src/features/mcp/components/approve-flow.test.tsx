import { renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";

import { useApprovalKey } from "./approve-flow";

afterEach(() => {
  sessionStorage.clear();
  window.history.replaceState(null, "", "/");
});

describe("useApprovalKey", () => {
  it("reads the key after #, keeps it for this tab and takes it out of the address", () => {
    window.history.replaceState(null, "", "/approve#key-one");
    const { result } = renderHook(() => useApprovalKey());
    expect(result.current).toBe("key-one");
    expect(sessionStorage.getItem("norave-approval")).toBe("key-one");
    expect(window.location.href).not.toContain("key-one");
    expect(window.location.pathname).toBe("/approve");
  });

  it("finds the kept key again after sign in, and a new link wins over it", () => {
    sessionStorage.setItem("norave-approval", "key-one");
    window.history.replaceState(null, "", "/approve");
    expect(renderHook(() => useApprovalKey()).result.current).toBe("key-one");
    window.history.replaceState(null, "", "/approve#key-two");
    expect(renderHook(() => useApprovalKey()).result.current).toBe("key-two");
    expect(sessionStorage.getItem("norave-approval")).toBe("key-two");
  });

  it("is empty when the page was opened without the app's link", () => {
    window.history.replaceState(null, "", "/approve");
    expect(renderHook(() => useApprovalKey()).result.current).toBe("");
  });
});
